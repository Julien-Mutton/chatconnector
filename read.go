package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	pageText        = 40_000 // characters per reply; Claude accepts about 150,000
	pagePictures    = 4      // Claude shows no more in one reply
	pictureSide     = 1568
	maxPixels       = 50_000_000
	maxUnpacked     = 32 << 20
	readingTime     = 90 * time.Second
	wasmMemoryPages = 4096 // 256 MB
)

// content is one part of a file as an AI app gets it. next is the page to continue with, 0 at the end.
type content struct {
	text     string
	pictures [][]byte // JPEG
	next     int
}

var reading sync.Mutex // one file at a time: a phone has little memory

// readFile turns a file from a stranger into text or pictures. Everything that parses it is memory-safe Go or runs in a sandbox.
func readFile(ctx context.Context, name string, data []byte, page int, asPictures bool, cache string) (c content, err error) {
	reading.Lock()
	defer reading.Unlock()
	defer recovered(&err)
	switch kind := http.DetectContentType(data); {
	case strings.HasPrefix(kind, "image/"):
		img, err := decodePicture(data)
		if err != nil {
			return c, err
		}
		picture, err := jpegOf(img)
		return content{pictures: [][]byte{picture}}, err
	case kind == "application/pdf":
		return readPDF(ctx, data, page, asPictures, cache)
	case kind == "application/zip":
		text, err := officeText(data)
		if err != nil {
			return c, err
		}
		return textPage(text, page)
	case utf8.Valid(data) && !bytes.ContainsRune(data, 0):
		return textPage(string(data), page)
	}
	return c, fmt.Errorf("%q is a kind of file that cannot be read here. Pictures, PDF, Word, Excel, PowerPoint and text files can", name)
}

func recovered(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("the file is damaged: %v", r)
	}
}

func textPage(text string, page int) (c content, err error) {
	letters := []rune(text)
	from := (page - 1) * pageText
	if from > 0 && from >= len(letters) {
		return c, errors.New("the file has no such page")
	}
	to := min(from+pageText, len(letters))
	if to < len(letters) {
		c.next = page + 1
	}
	c.text = string(letters[from:to])
	return c, nil
}

func decodePicture(data []byte) (image.Image, error) {
	size, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the picture cannot be read: %w", err)
	}
	if size.Width*size.Height > maxPixels {
		return nil, errors.New("the picture is too large")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func jpegOf(img image.Image) ([]byte, error) {
	from := img.Bounds()
	scale := min(1, float64(pictureSide)/float64(max(from.Dx(), from.Dy())))
	to := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(from.Dx())*scale)), max(1, int(float64(from.Dy())*scale))))
	draw.Draw(to, to.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(to, to.Bounds(), img, from, draw.Over, nil)
	var out bytes.Buffer
	err := jpeg.Encode(&out, to, &jpeg.Options{Quality: 80})
	return out.Bytes(), err
}

func readPDF(ctx context.Context, data []byte, page int, asPictures bool, cache string) (c content, err error) {
	ctx, cancel := context.WithTimeout(ctx, readingTime)
	defer cancel()
	compiled, err := wazero.NewCompilationCacheWithDir(cache) // otherwise every start takes seconds
	if err != nil {
		return c, err
	}
	defer compiled.Close(context.WithoutCancel(ctx))
	pool, err := webassembly.Init(webassembly.Config{
		Context: ctx, MaxIdle: 1, MaxTotal: 1, Stdout: io.Discard, Stderr: io.Discard,
		FSConfig: wazero.NewFSConfig(), // the default would show it every file of this device
		RuntimeConfig: wazero.NewRuntimeConfig().WithCompilationCache(compiled).WithMemoryLimitPages(wasmMemoryPages).WithCloseOnContextDone(true).
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling),
	})
	if err != nil {
		return c, err
	}
	defer pool.Close()
	pdf, err := pool.GetInstance(readingTime)
	if err != nil {
		return c, err
	}
	doc, err := pdf.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return c, fmt.Errorf("the PDF cannot be opened, it may need a password: %w", err)
	}
	count, err := pdf.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return c, err
	}
	if page > count.PageCount {
		return c, fmt.Errorf("the PDF has %d pages", count.PageCount)
	}
	var text strings.Builder
	slow := time.Now().Add(readingTime / 3)
	i := page - 1
	for ; i < count.PageCount && text.Len() < pageText && len(c.pictures) < pagePictures && time.Now().Before(slow); i++ {
		at := requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}}
		found, err := pdf.GetPageText(&requests.GetPageText{Page: at})
		if err != nil {
			return c, err
		}
		words := strings.TrimSpace(found.Text)
		fmt.Fprintf(&text, "[page %d of %d]\n%s\n", i+1, count.PageCount, words)
		if !asPictures && len(words) > 20 { // less is a scan
			continue
		}
		drawn, err := pdf.RenderPageInPixels(&requests.RenderPageInPixels{Page: at, Width: pictureSide, Height: pictureSide})
		if err != nil {
			return c, err
		}
		picture, err := jpegOf(drawn.Result.RenderedImage)
		drawn.Cleanup()
		if err != nil {
			return c, err
		}
		c.pictures = append(c.pictures, picture)
	}
	if i < count.PageCount {
		c.next = i + 1
	}
	c.text = text.String()
	return c, nil
}

// officeText reads Word, Excel and PowerPoint files, which are ZIP files with XML inside.
func officeText(data []byte) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	parts := map[string]*zip.File{}
	for _, f := range archive.File {
		parts[f.Name] = f
	}
	var out strings.Builder
	switch {
	case parts["word/document.xml"] != nil:
		err = eachXML(parts["word/document.xml"], paragraphs(&out))
	case parts["ppt/presentation.xml"] != nil:
		for i := 1; err == nil && parts[fmt.Sprintf("ppt/slides/slide%d.xml", i)] != nil; i++ {
			fmt.Fprintf(&out, "[slide %d]\n", i)
			err = eachXML(parts[fmt.Sprintf("ppt/slides/slide%d.xml", i)], paragraphs(&out))
		}
	case parts["xl/workbook.xml"] != nil:
		var shared []string
		if f := parts["xl/sharedStrings.xml"]; f != nil {
			err = eachXML(f, func(name, text string, _ []xml.Attr, end bool) {
				if name == "si" && !end {
					shared = append(shared, "")
				} else if name == "t" && end && len(shared) > 0 {
					shared[len(shared)-1] += text
				}
			})
		}
		for i := 1; err == nil && parts[fmt.Sprintf("xl/worksheets/sheet%d.xml", i)] != nil; i++ {
			fmt.Fprintf(&out, "[sheet %d]\n", i)
			err = eachXML(parts[fmt.Sprintf("xl/worksheets/sheet%d.xml", i)], cells(&out, shared))
		}
	default:
		return "", errors.New("this ZIP file cannot be read here. Pictures, PDF, Word, Excel, PowerPoint and text files can")
	}
	return out.String(), err
}

func paragraphs(out *strings.Builder) func(string, string, []xml.Attr, bool) {
	return func(name, text string, _ []xml.Attr, end bool) {
		switch {
		case name == "t" && end:
			out.WriteString(text)
		case name == "p" && end:
			out.WriteByte('\n')
		case (name == "tab" || name == "tc") && end:
			out.WriteByte('\t')
		}
	}
}

func cells(out *strings.Builder, shared []string) func(string, string, []xml.Attr, bool) {
	place, kind, value := "", "", ""
	return func(name, text string, attrs []xml.Attr, end bool) {
		switch {
		case name == "c" && !end:
			place, kind, value = "", "", ""
			for _, a := range attrs {
				switch a.Name.Local {
				case "r":
					place = a.Value
				case "t":
					kind = a.Value
				}
			}
		case (name == "v" || name == "t") && end:
			value += text
		case name == "c" && value != "":
			if i, err := strconv.Atoi(value); kind == "s" && err == nil && i >= 0 && i < len(shared) {
				value = shared[i]
			}
			fmt.Fprintf(out, "%s: %s\t", place, value)
		case name == "row" && end:
			out.WriteByte('\n')
		}
	}
}

// eachXML calls do at the start and at the end of every element; text is what the element contained directly.
func eachXML(f *zip.File, do func(name, text string, attrs []xml.Attr, end bool)) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	limit := &io.LimitedReader{R: r, N: maxUnpacked}
	in, text := xml.NewDecoder(limit), ""
	for {
		token, err := in.Token()
		if limit.N <= 0 {
			return errors.New("the document is too large")
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := token.(type) {
		case xml.StartElement:
			text = ""
			do(t.Name.Local, "", t.Attr, false)
		case xml.CharData:
			text += string(t)
		case xml.EndElement:
			do(t.Name.Local, text, nil, true)
			text = ""
		}
	}
}

func (s *messageStore) cacheDir() string { return filepath.Join(s.dir, "cache") }
