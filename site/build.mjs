// node site/build.mjs <output folder>   Writes the pages in English and Portuguese.
import { cpSync, mkdirSync, writeFileSync } from 'node:fs'
import { en, pt } from './text.mjs'

const here = new URL('.', import.meta.url).pathname, out = process.argv[2]
const site = 'https://julien-mutton.github.io/chatconnector/', repo = 'https://github.com/Julien-Mutton/chatconnector', files = repo + '/releases/latest/download/'
const downloads = { windows: 'ChatConnector-windows.exe', mac: 'ChatConnector-macos.zip', android: 'ChatConnector-android.apk', ubuntu: 'ChatConnector-ubuntu.deb', linux: 'ChatConnector-linux-amd64' }
const esc = s => s.replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c])
const each = (list, f) => list.map(f).join('\n')

const shape = v => Array.isArray(v) ? v.map(shape) : typeof v === 'object' ? Object.fromEntries(Object.keys(v).sort().map(k => [k, shape(v[k])])) : ''
if (JSON.stringify(shape(en)) !== JSON.stringify(shape(pt))) throw new Error('text.mjs: the two languages do not have the same parts')

const data = t => JSON.stringify({ '@context': 'https://schema.org', '@graph': [
  { '@type': 'SoftwareApplication', name: 'ChatConnector', alternateName: 'WhatsApp MCP server', description: t.description, url: site + t.path, inLanguage: t.lang, image: `${site}img/og-${t.shots}.png`, screenshot: `${site}img/home-${t.shots}.webp`, applicationCategory: 'UtilitiesApplication', operatingSystem: 'Windows, macOS, Linux, Android', downloadUrl: repo + '/releases/latest', license: 'https://www.gnu.org/licenses/gpl-3.0.html', offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' } },
  { '@type': 'FAQPage', inLanguage: t.lang, mainEntity: t.faq.map(([q, a]) => ({ '@type': 'Question', name: q, acceptedAnswer: { '@type': 'Answer', text: a } })) },
] }).replace(/</g, '\\u003c')

// What every page shares. x: its title, description, h1, folder, structured data and content; at: its place in both languages.
const layout = (t, x, at) => {
  const up = '../'.repeat(x.folder.split('/').length - 1), home = x.folder === t.path ? '' : up + (t.path || './')
  return `<!doctype html>
<html lang="${t.lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(x.title)}</title>
<meta name="description" content="${esc(x.description)}">
<link rel="canonical" href="${site + x.folder}">
<link rel="alternate" hreflang="en" href="${site + at.en}">
<link rel="alternate" hreflang="pt-BR" href="${site + at.pt}">
<link rel="alternate" hreflang="x-default" href="${site + at.en}">
<meta property="og:type" content="website">
<meta property="og:site_name" content="ChatConnector">
<meta property="og:title" content="${esc(x.title)}">
<meta property="og:description" content="${esc(x.description)}">
<meta property="og:url" content="${site + x.folder}">
<meta property="og:locale" content="${t.locale}">
<meta property="og:image" content="${site}img/og-${t.shots}.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="${esc(x.h1)}">
<meta name="twitter:card" content="summary_large_image">
<meta name="theme-color" content="#073a25">
<link rel="icon" href="${up}img/icon.svg">
<link rel="preload" href="${up}font/bricolage.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="${up}style.css">
<script type="application/ld+json">${x.data}</script>
<script src="${up}site.js" defer></script>
</head>
<body>
<a class="skip" href="#content">${t.skip}</a>
<div class="top">
<header class="wide">
  <a class="brand" href="${home || './'}"><img src="${up}img/icon.svg" width="34" height="34" alt="">ChatConnector</a>
  <nav>
    <a href="${home}#how">${t.nav.how}</a><a href="${home}#setup">${t.nav.setup}</a><a href="${home}#download">${t.nav.download}</a><a href="${home}#questions">${t.nav.questions}</a>
  </nav>
  <a class="language" href="${up + (t === en ? at.pt : at.en) || './'}" lang="${t.otherLang}" hreflang="${t.otherLang}">${t.otherName}</a>
</header>
${x.content}
<footer><div class="wide"><p>${t.footer}</p><p><a href="${repo}">${t.source}</a> <a href="${repo}/issues">${t.report}</a></p></div></footer>
</body>
</html>
`
}

const guideLinks = (t, up, but) => `<ul class="guides">${each(t.guides.filter(g => g !== but), g => `<li><a href="${up + g.path}">${g.h1}</a></li>`)}</ul>`

const front = t => {
  const up = t.path ? '../' : '', d = t.demo
  const img = (name, w, h, alt, more = 'loading="lazy"') => `<img src="${up}img/${name}.webp" width="${w}" height="${h}" alt="${esc(alt)}" ${more}>`
  return `<section class="hero wide">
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
  <h3 class="guides">${t.guidesTitle}</h3>
  ${guideLinks(t, '')}
</section>
<section class="tint" id="download"><div class="wide">
  <h2>${t.downloadTitle}</h2>
  <p>${t.downloadLead}</p>
  <ul class="systems">${each(Object.entries(t.systems), ([id, [name, text]]) => `<li data-system="${id}"><div><h3>${name}</h3><p>${text}</p>${id === 'linux' ? `<p><a href="${files}ChatConnector-linux-arm64">${t.arm}</a></p>` : ''}</div><a class="button" href="${files + downloads[id]}" aria-label="${esc(t.downloadFor + name)}">${t.get}</a></li>`)}</ul>
  <p><a href="${repo}/releases">${t.allFiles}</a></p>
</div></section>
<section class="wide facts">
  <h2>${t.factsTitle}</h2>
  <dl class="risks">${each(t.facts, ([q, a]) => `<div><dt>${q}</dt><dd>${a}</dd></div>`)}</dl>
</section>
<section class="wide" id="risks">
  <h2>${t.riskTitle}</h2>
  <dl class="risks">${each(t.risks, ([q, a]) => `<div><dt>${q}</dt><dd>${a}</dd></div>`)}</dl>
</section>
<section class="wide" id="questions">
  <h2>${t.faqTitle}</h2>
  ${each(t.faq, ([q, a]) => `<details><summary>${q}</summary><p>${a}</p></details>`)}
</section>
</main>`
}

const guide = (t, g) => `<section class="hero wide">
  <div>
    <h1>${g.h1}</h1>
    <p class="lead">${g.lead}</p>
    <a class="button big" href="../#download">${t.downloadAny}</a>
    <p class="small">${t.free}</p>
  </div>
</section>
</div>
<main id="content">
<section class="wide guide">
  <h2>${t.guideNeed}</h2>
  <p>${g.need}</p>
  <h2>${t.guideSteps}</h2>
  <ol>${each(g.steps, ([name, text]) => `<li><h3>${name}</h3><p>${text}</p></li>`)}</ol>
  <h2>${g.extraTitle}</h2>
  <p>${g.extra}</p>
  <p>${t.guideRisk} <a href="../#risks">${t.readRisk}</a></p>
  <h2>${t.guidesTitle}</h2>
  ${guideLinks(t, '../', g)}
</section>
</main>`

const crumbs = (t, g) => JSON.stringify({ '@context': 'https://schema.org', '@type': 'BreadcrumbList', itemListElement: [
  { '@type': 'ListItem', position: 1, name: 'ChatConnector', item: site + t.path }, { '@type': 'ListItem', position: 2, name: g.h1, item: site + t.path + g.path }] })

// Each page in both languages.
const pages = [{ en: '', pt: pt.path }, ...en.guides.map((g, i) => ({ en: g.path, pt: pt.path + pt.guides[i].path }))]

for (const [lang, t] of Object.entries({ en, pt })) pages.forEach((at, i) => {
  const g = t.guides[i - 1], x = g ? { ...g, folder: at[lang], data: crumbs(t, g), content: guide(t, g) } : { ...t, folder: at[lang], data: data(t), content: front(t) }
  mkdirSync(`${out}/${x.folder}`, { recursive: true })
  writeFileSync(`${out}/${x.folder}index.html`, layout(t, x, at))
})
for (const f of ['style.css', 'site.js', 'img', 'font']) cpSync(here + f, `${out}/${f}`, { recursive: true })
const links = at => `<xhtml:link rel="alternate" hreflang="en" href="${site + at.en}"/><xhtml:link rel="alternate" hreflang="pt-BR" href="${site + at.pt}"/>`
writeFileSync(out + '/sitemap.xml', `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
${each(pages.flatMap(at => [[at.en, at], [at.pt, at]]), ([path, at]) => `<url><loc>${site + path}</loc>${links(at)}</url>`)}
</urlset>
`)
