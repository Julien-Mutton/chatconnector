// node site/build.mjs <output folder>   Writes the English and the Portuguese page.
import { cpSync, mkdirSync, writeFileSync } from 'node:fs'
import { en, pt } from './text.mjs'

const here = new URL('.', import.meta.url).pathname, out = process.argv[2]
const site = 'https://julien-mutton.github.io/chatconnector/', repo = 'https://github.com/Julien-Mutton/chatconnector', files = repo + '/releases/latest/download/'
const downloads = { windows: 'ChatConnector-windows.exe', mac: 'ChatConnector-macos.zip', android: 'ChatConnector-android.apk', linux: 'ChatConnector-linux-amd64' }
const esc = s => s.replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c])
const each = (list, f) => list.map(f).join('\n')

const shape = v => Array.isArray(v) ? v.map(shape) : typeof v === 'object' ? Object.fromEntries(Object.keys(v).sort().map(k => [k, shape(v[k])])) : ''
if (JSON.stringify(shape(en)) !== JSON.stringify(shape(pt))) throw new Error('text.mjs: the two languages do not have the same parts')

const data = t => JSON.stringify({ '@context': 'https://schema.org', '@graph': [
  { '@type': 'SoftwareApplication', name: 'ChatConnector', alternateName: 'WhatsApp MCP connector', description: t.description, url: site + t.path, inLanguage: t.lang, image: `${site}img/og-${t.shots}.png`, screenshot: `${site}img/home-${t.shots}.webp`, applicationCategory: 'UtilitiesApplication', operatingSystem: 'Windows, macOS, Linux, Android', downloadUrl: repo + '/releases/latest', license: 'https://www.gnu.org/licenses/gpl-3.0.html', offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' } },
  { '@type': 'FAQPage', inLanguage: t.lang, mainEntity: t.faq.map(([q, a]) => ({ '@type': 'Question', name: q, acceptedAnswer: { '@type': 'Answer', text: a } })) },
] }).replace(/</g, '\\u003c')

const page = t => {
  const up = t.path ? '../' : '', d = t.demo
  const img = (name, w, h, alt, more = 'loading="lazy"') => `<img src="${up}img/${name}.webp" width="${w}" height="${h}" alt="${esc(alt)}" ${more}>`
  return `<!doctype html>
<html lang="${t.lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(t.title)}</title>
<meta name="description" content="${esc(t.description)}">
<link rel="canonical" href="${site + t.path}">
<link rel="alternate" hreflang="en" href="${site}">
<link rel="alternate" hreflang="pt-BR" href="${site}pt-br/">
<link rel="alternate" hreflang="x-default" href="${site}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="ChatConnector">
<meta property="og:title" content="${esc(t.title)}">
<meta property="og:description" content="${esc(t.description)}">
<meta property="og:url" content="${site + t.path}">
<meta property="og:locale" content="${t.locale}">
<meta property="og:image" content="${site}img/og-${t.shots}.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="${esc(t.h1)}">
<meta name="twitter:card" content="summary_large_image">
<meta name="theme-color" content="#073a25">
<link rel="icon" href="${up}img/icon.svg">
<link rel="preload" href="${up}font/bricolage.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="${up}style.css">
<script type="application/ld+json">${data(t)}</script>
<script src="${up}site.js" defer></script>
</head>
<body>
<a class="skip" href="#content">${t.skip}</a>
<div class="top">
<header class="wide">
  <a class="brand" href="./"><img src="${up}img/icon.svg" width="34" height="34" alt="">ChatConnector</a>
  <nav>
    <a href="#how">${t.nav.how}</a><a href="#setup">${t.nav.setup}</a><a href="#download">${t.nav.download}</a><a href="#questions">${t.nav.questions}</a>
  </nav>
  <a class="language" href="${up}${t.other || './'}" lang="${t.otherLang}" hreflang="${t.otherLang}">${t.otherName}</a>
</header>
<section class="hero wide">
  <div>
    <h1>${t.h1}</h1>
    <p class="lead">${t.lead}</p>
    <a class="button big" id="main-download" href="#download" data-for="${t.downloadFor}">${t.downloadAny}</a>
    <p class="small">${t.free}<br>${t.unofficial} <a href="#risks">${t.readRisk}</a></p>
  </div>
  <div class="demo" role="img" aria-label="${esc(d.label)}">
    <div class="panel chat"><b>Claude</b><p class="mine">${d.you}</p><p class="theirs">${d.ai}</p></div>
    <div class="gate"><span>${d.gate}</span></div>
    <div class="panel draft"><b>${d.to}</b><p>${d.draft}</p><i>${d.approve}</i></div>
    <div class="link"></div>
    <div class="panel chat sent"><b>WhatsApp</b><p class="mine">${d.draft}</p><small>${d.done}</small></div>
  </div>
</section>
</div>
<main id="content">
<section class="wide" id="how">
  <h2>${t.askTitle}</h2>
  <dl class="asks">${each(t.asks, ([q, a]) => `<div><dt>${q}</dt><dd>${a}</dd></div>`)}</dl>
  <figure class="window">${img('home-' + t.shots, 1600, 1105, t.homeAlt)}<figcaption>${t.homeCaption}</figcaption></figure>
</section>
<section class="tint"><div class="wide split">
  <div>
    <h2>${t.approveTitle}</h2>
    ${each(t.approveText, p => `<p>${p}</p>`)}
    <ul>${each(t.approvePoints, p => `<li>${p}</li>`)}</ul>
  </div>
  <div class="card">${img('approve-' + t.shots, 780, 700, t.approveAlt)}</div>
</div></section>
<section class="wide" id="setup">
  <h2>${t.setupTitle}</h2>
  <p>${t.setupLead}</p>
  <ol class="steps">${each(t.steps, ([name, text, alt], i) => `<li><h3>${name}</h3><p>${text}</p><div class="phone">${img(`step${i + 1}-${t.shots}`, 780, 1560, alt)}</div></li>`)}</ol>
</section>
<section class="tint" id="download"><div class="wide">
  <h2>${t.downloadTitle}</h2>
  <p>${t.downloadLead}</p>
  <ul class="systems">${each(Object.entries(t.systems), ([id, [name, text]]) => `<li data-system="${id}"><div><h3>${name}</h3><p>${text}</p>${id === 'linux' ? `<p><a href="${files}ChatConnector-linux-arm64">${t.arm}</a></p>` : ''}</div><a class="button" href="${files + downloads[id]}" aria-label="${esc(t.downloadFor + name)}">${t.get}</a></li>`)}</ul>
  <p><a href="${repo}/releases">${t.allFiles}</a></p>
</div></section>
<section class="wide" id="risks">
  <h2>${t.riskTitle}</h2>
  <dl class="risks">${each(t.risks, ([q, a]) => `<div><dt>${q}</dt><dd>${a}</dd></div>`)}</dl>
</section>
<section class="wide" id="questions">
  <h2>${t.faqTitle}</h2>
  ${each(t.faq, ([q, a]) => `<details><summary>${q}</summary><p>${a}</p></details>`)}
</section>
</main>
<footer><div class="wide"><p>${t.footer}</p><p><a href="${repo}">${t.source}</a> <a href="${repo}/issues">${t.report}</a></p></div></footer>
</body>
</html>
`
}

mkdirSync(out + '/pt-br', { recursive: true })
for (const t of [en, pt]) writeFileSync(`${out}/${t.path}index.html`, page(t))
for (const f of ['style.css', 'site.js', 'img', 'font']) cpSync(here + f, `${out}/${f}`, { recursive: true })
const links = `<xhtml:link rel="alternate" hreflang="en" href="${site}"/><xhtml:link rel="alternate" hreflang="pt-BR" href="${site}pt-br/"/>`
writeFileSync(out + '/sitemap.xml', `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
<url><loc>${site}</loc>${links}</url>
<url><loc>${site}pt-br/</loc>${links}</url>
</urlset>
`)
