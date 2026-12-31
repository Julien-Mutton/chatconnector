// Command licenses writes ui/licenses.txt: the license of every library that is part of the
// app on any system. Their authors require these texts to be passed on with it.
// Run it in the project folder: go run ./packaging/licenses
package main

import (
	"fmt"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Every system in release.yml and android.yml.
var systems = []string{"linux/amd64", "linux/arm64", "windows/amd64", "darwin/amd64", "darwin/arm64", "android/arm64"}

var licenseFile = regexp.MustCompile(`(?i)^(un)?(licen[sc]e|copying|notice|patents|copyright)([-_.].*)?$`)

func main() {
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		log.Fatal(err)
	}
	users := map[string][]string{} // license text -> libraries that use it
	addTexts(users, "Go", strings.TrimSpace(string(goroot)), strings.TrimSpace(string(goroot)))

	seen := map[string]bool{}
	for _, system := range systems {
		goos, arch, _ := strings.Cut(system, "/")
		cmd := exec.Command("go", "list", "-tags", "sqlite_fts5", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}|{{.Dir}}|{{$.Dir}}{{end}}{{end}}", ".")
		cgo := "0"
		if goos == "android" {
			cgo = "1"
		}
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED="+cgo)
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			log.Fatal(system, ": ", err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			if line == "" || seen[line] { // packages of Go itself give an empty line
				continue
			}
			seen[line] = true
			part := strings.Split(line, "|")
			addTexts(users, part[0], part[1], part[2])
		}
	}

	// Not Go libraries: the PDF reader inside go-pdfium, and the speech program with its model.
	for name, file := range map[string]string{"PDFium and the libraries in it": "PDFium.txt", "whisper.cpp and the Whisper speech model by OpenAI": "whisper.cpp.txt"} {
		body, err := os.ReadFile(filepath.Join("packaging/licenses/other", file))
		if err != nil {
			log.Fatal(err)
		}
		users[strings.TrimSpace(string(body))] = []string{name}
	}

	names := func(text string) string { return strings.Join(users[text], "\n") }
	texts := slices.SortedFunc(maps.Keys(users), func(a, b string) int { return strings.Compare(names(a)+a, names(b)+b) })
	var file strings.Builder
	file.WriteString("ChatConnector is free software under the GNU General Public License, version 3, without any warranty.\nIts source code is at https://github.com/Julien-Mutton/chatconnector\n\nIt contains the libraries below. Each one is followed by its license.\n")
	for _, text := range texts {
		fmt.Fprintf(&file, "\n%s\n%s\n\n%s\n", strings.Repeat("=", 80), names(text), text)
	}
	if err := os.WriteFile("ui/licenses.txt", []byte(file.String()), 0o644); err != nil {
		log.Fatal(err)
	}
}

// addTexts collects the license files from a package's folder up to its library's folder:
// some libraries contain code from others, with a license of its own.
func addTexts(users map[string][]string, library, root, dir string) {
	found := false
	for ; ; dir = filepath.Dir(dir) {
		files, err := os.ReadDir(dir)
		if err != nil {
			log.Fatal(err)
		}
		for _, f := range files {
			if f.IsDir() || !licenseFile.MatchString(f.Name()) || strings.HasSuffix(f.Name(), ".go") {
				continue
			}
			body, err := os.ReadFile(filepath.Join(dir, f.Name()))
			if err != nil {
				log.Fatal(err)
			}
			text := strings.TrimSpace(strings.ReplaceAll(string(body), "\r\n", "\n"))
			found = found || dir == root
			if !slices.Contains(users[text], library) {
				users[text] = append(users[text], library)
				slices.Sort(users[text])
			}
		}
		if dir == root {
			break
		}
	}
	if !found {
		log.Fatal(library, " has no license file: without one it may not be used")
	}
}
