const main = document.querySelector('main')
const toast = document.getElementById('toast')
let state, drawn, toastTimer, keptStep

// h('p.muted', 'text') builds an element. Text is never parsed as HTML.
function h(spec, ...parts) {
  const [tag, ...classes] = spec.split('.')
  const el = document.createElement(tag)
  if (classes.length) el.className = classes.join(' ')
  for (const part of parts.flat()) {
    if (part == null || part === false) continue
    if (part instanceof Node || typeof part !== 'object') el.append(part)
    else for (const [k, v] of Object.entries(part)) k.startsWith('on') ? el.addEventListener(k.slice(2), v) : v != null && v !== false && el.setAttribute(k, v === true ? '' : v)
  }
  return el
}

function say(text) {
  toast.textContent = text
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { toast.textContent = '' }, 4000)
}

async function api(path, body) {
  const res = await fetch('/api/' + path, body && { method: 'POST', body: JSON.stringify(body) })
  if (res.status === 403) throw new Error('This window lost its access. Close it and open whatsMCP again.')
  const out = await res.json()
  if (!res.ok) throw new Error(out.error)
  return body ? out.result : out
}

// Runs an action while its button shows that it is busy.
async function act(button, path, body, done) {
  const label = button.textContent
  button.disabled = true
  button.textContent = 'Working…'
  try {
    const result = await api(path, body)
    if (typeof done === 'string') say(done)
    else if (done) done(result)
    await refresh()
    return true
  } catch (err) {
    say(err.message)
    return err.message
  } finally {
    button.disabled = false
    button.textContent = label
  }
}

const button = (label, path, body, done, kind = '') =>
  h('button' + kind, label, { type: 'button', onclick: e => act(e.currentTarget, path, body, done) })
const link = (label, href, kind = '') => h('a' + kind, label, { href, target: '_blank', rel: 'noreferrer' })

function copy(text) {
  return h('div.copy', h('code', text), h('button', 'Copy', { type: 'button', 'aria-label': 'Copy ' + text, onclick: async e => {
    await navigator.clipboard.writeText(text)
    e.target.textContent = 'Copied'
    setTimeout(() => { e.target.textContent = 'Copy' }, 2000)
  } }))
}

/* ---------- Home ---------- */

const icons = {
  phone: 'M7 2h10v20H7zM11 18h2',
  computer: 'M3 4h18v12H3zM8 20h8M12 16v4',
  globe: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M3 12h18M12 3c5 5 5 13 0 18M12 3c-5 5-5 13 0 18',
  chat: 'M4 4h16v12H10l-6 5z',
}

function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('aria-hidden', 'true')
  path.setAttribute('d', icons[name])
  svg.append(path)
  return svg
}

function line() {
  const { whatsapp: wa, tunnel, apps } = state
  const node = (pic, name, kind, text) => h('li' + (kind && '.' + kind), icon(pic), h('strong', name), h('span', text))
  return h('ol.line',
    node('phone', 'WhatsApp', wa.online ? 'ok' : wa.linked ? 'broken' : '', wa.online ? 'Connected' : wa.linked ? 'Reconnecting' : 'Not linked'),
    node('computer', 'This computer', state.password ? 'ok' : '', state.password ? `${wa.messages.toLocaleString()} messages saved` : 'Needs a password'),
    node('globe', 'Public address', tunnel.state === 'online' ? 'ok' : tunnel.state === 'error' ? 'broken' : '',
      { online: 'Online', error: 'Problem', login: 'Needs sign-in', enable: 'Needs your OK', starting: 'Starting…' }[tunnel.state] || 'Not set up'),
    node('chat', 'AI apps', apps.length ? 'ok' : '', apps.length ? `${apps.length} connected` : 'None yet'))
}

function passwordForm(first) {
  const error = h('p.error', { id: 'pw-error', role: 'alert' })
  const fresh = h('input', { id: 'pw-new', type: first ? 'text' : 'password', autocomplete: 'new-password', required: true, minlength: 12, 'aria-describedby': 'pw-error pw-hint', spellcheck: 'false' })
  const current = h('input', { id: 'pw-current', type: 'password', autocomplete: 'current-password', required: true })
  return h('form', { onsubmit: async e => {
    e.preventDefault()
    const failed = await act(e.submitter, 'password', { current: current.value, new: fresh.value }, 'Password saved')
    error.textContent = failed === true ? '' : failed
    fresh.setAttribute('aria-invalid', failed !== true)
    if (failed === true) { fresh.value = current.value = '' }
  } },
    !first && [h('label', 'Current password', { for: 'pw-current' }), current],
    h('label', first ? 'Password' : 'New password', { for: 'pw-new' }), fresh,
    h('p.muted', { id: 'pw-hint' }, first
      ? 'At least 12 characters. Save it in your password manager: you type it when you connect an AI app and when you approve a message.'
      : 'At least 12 characters. Changing it logs out every AI app and browser.'),
    error,
    h('div.row', h('button.primary', first ? 'Save password' : 'Change password'),
      h('button', 'Suggest a strong one', { type: 'button', onclick: () => {
        const letters = 'abcdefghijkmnpqrstuvwxyz23456789'
        const pick = [...crypto.getRandomValues(new Uint8Array(20))].map(n => letters[n % 32]).join('')
        fresh.type = 'text'
        fresh.value = pick.match(/.{5}/g).join('-')
        navigator.clipboard.writeText(fresh.value).then(() => say('Copied. Paste it into your password manager.'), () => say('Copy it into your password manager.'))
      } })))
}

const setup = {
  password: () => h('section.panel', h('h2', 'Choose a password'), h('p', 'It protects your messages once this computer can be reached by your AI apps.'), passwordForm(true)),
  address: () => {
    const t = state.tunnel
    const body = {
      login: [h('p', 'Your AI apps need an address that reaches this computer. Tailscale provides one for free, and it stays the same after restarts. Sign in, or create an account, with Google, Microsoft, GitHub or Apple.'),
        t.login_url ? link('Sign in to Tailscale', t.login_url, '.button.primary') : h('p.muted', 'Preparing the sign-in link…')],
      enable: [h('p', 'You are signed in. Tailscale asks you once to allow a public address (it calls this Funnel). Open the page, confirm, and come back here.'),
        t.error && h('p.error', t.error), t.enable_url && link('Allow the public address', t.enable_url, '.button.primary')],
      error: [h('p.error', t.error), h('p.muted', 'whatsMCP keeps trying. If this stays, restart it under Settings and look at the Log.')],
    }[t.state] || [h('p.muted', 'Starting. This takes a few seconds…')]
    return h('section.panel', h('h2', 'Get your public address'), body, t.state !== 'error' && h('p.muted', 'This page continues by itself.'))
  },
  whatsapp: () => {
    const image = h('img.qr', { alt: 'QR code to scan with WhatsApp' })
    const error = h('p.error', { role: 'alert' }, state.whatsapp.error)
    const load = async first => {
      if (!first && !image.isConnected) return
      try {
        image.src = (await api('qr')).image
        error.textContent = ''
      } catch (err) { error.textContent = err.message }
      setTimeout(load, 5000)
    }
    load(true)
    const code = h('p.code', { role: 'status' })
    const phone = h('input', { id: 'phone', type: 'tel', autocomplete: 'tel', placeholder: '+351 912 345 678', required: true })
    return h('section.panel', h('h2', 'Link WhatsApp'), h('div.split', image, h('div',
      h('ol', h('li', 'Open WhatsApp on your phone.'), h('li', 'Tap ', h('strong', 'Linked devices'), ' (in the menu, or under Settings).'), h('li', 'Tap ', h('strong', 'Link a device'), ' and point the camera here.')),
      error,
      h('p.muted', 'This is not an official WhatsApp connection. WhatsApp does not allow it in its terms and could ban the number.'),
      h('details', h('summary', 'I cannot scan'),
        h('form', { onsubmit: e => { e.preventDefault(); act(e.submitter, 'pair', { phone: phone.value }, result => { code.textContent = result }) } },
          h('label', 'Your WhatsApp number, with country code', { for: 'phone' }), phone, h('p', h('button', 'Get a code to type'))),
        code, h('p.muted', 'On the phone choose “Link with phone number instead” and type the code. It lasts about two minutes.')))))
  },
  connect: () => h('section.panel', h('h2', 'Connect your first AI app'), h('p', 'WhatsApp and your address are ready. The guide shows every click, with the text to paste.'), h('a.button.primary', 'Open the guide', { href: '#connect' })),
  done: () => h('section.panel', h('h2', 'Everything works'), h('p', 'Ask your AI app something like:'),
    h('ul', h('li', '“List my latest WhatsApp chats”'), h('li', '“Summarize my chat with Ana since Monday”'), h('li', '“Draft a reply to Ana saying I will be there at ten”')),
    h('p.muted', 'Drafts are never sent until you approve them.')),
}

function step() {
  if (!state.password) return 'password'
  if (state.tunnel.state !== 'online') return 'address'
  if (!state.whatsapp.linked) return 'whatsapp'
  return state.apps.length ? 'done' : 'connect'
}

function home() {
  const now = step()
  return [
    h('h1', now === 'done' ? 'Your WhatsApp is connected' : 'Set up whatsMCP'),
    line(),
    state.problems.map(p => h('p.notice.warn', p)),
    state.update.available && h('p.notice.warn', `Version ${state.update.latest} is ready. `, h('a', 'Update in Settings', { href: '#settings' })),
    state.drafts.length > 0 && h('section', h('h2', 'Waiting for your approval'),
      h('ul.list', state.drafts.map(d => h('li', 'Message to ' + (d.name || 'an unnamed chat'), link('Review message', d.url, '.button.primary'))))),
    keptStep || h('div', { id: 'step' }, setup[now]()),
  ]
}

/* ---------- Connect ---------- */

// A drawing of the screen in question. The part to use starts with "*".
function shot(title, ...rows) {
  return h('figure.shot', h('div', { role: 'img', 'aria-label': `${title}: use ${rows.filter(r => r[0] === '*').map(r => r.slice(1)).join(', ')}` },
    h('b', title), rows.map(r => r[0] === '*' ? h('i.here', r.slice(1)) : h('i', r))),
    h('figcaption', 'Simplified drawing. Yellow is what you use.'))
}

const guideStep = (title, text, picture) => h('li', h('div', h('h3', title), text), picture || h('span'))

const loginStep = () => guideStep('Log in to your own server', [
  h('p', 'A page of your whatsMCP opens. Check that the address starts with:'), copy(state.tunnel.url),
  h('p', 'Then enter your whatsMCP password and press ', h('strong', 'Allow'), '.')],
  shot('whatsMCP', 'Password', '*Your whatsMCP password', '*Allow'))
const tryStep = where => guideStep('Try it', [h('p', where), copy('List my latest WhatsApp chats')])

const guides = {
  Claude: url => ['Works on every plan, on the web, desktop and phone. You do this once, on the web or desktop.',
    guideStep('Open Claude’s connectors', [h('p', link('Open claude.ai/customize/connectors', 'https://claude.ai/customize/connectors'))], shot('Connectors', '*Add')),
    guideStep('Add a custom connector', [h('p', 'Press ', h('strong', 'Add'), ', then ', h('strong', 'Add custom connector'), '.')], shot('Add', 'Browse connectors', '*Add custom connector')),
    guideStep('Paste your address', [h('p', 'Address:'), copy(url), h('p', 'If it asks for a name:'), copy('WhatsApp')], shot('Add custom connector', '*' + url, 'Continue')),
    guideStep('Keep the rest as it is', [h('p', 'Leave the sign-in choice marked “Detected”. Leave client ID and secret empty. Press ', h('strong', 'Add'), ', then ', h('strong', 'Connect'), '.')], shot('Add custom connector', 'OAuth · Detected', 'Client ID (empty)', '*Add', '*Connect')),
    loginStep(), tryStep('In a new Claude chat, ask:')],
  ChatGPT: url => ['Your ChatGPT plan must allow custom MCP servers. OpenAI’s help page names Business, Enterprise and Edu. Do this on the website, not in the phone app.',
    guideStep('Open ChatGPT’s plugins', [h('p', link('Open chatgpt.com/plugins', 'https://chatgpt.com/plugins')), h('p', 'Press the plus button, then ', h('strong', 'Add custom MCP server'), '. If it is missing, your plan or workspace does not allow it.')], shot('Plugins', '*+', '*Add custom MCP server')),
    guideStep('Fill in the form', [h('p', 'Name:'), copy('WhatsApp'), h('p', 'Description:'), copy('Read my WhatsApp and prepare messages for my approval'), h('p', 'MCP server URL:'), copy(url)], shot('Add custom MCP server', '*WhatsApp', '*Read my WhatsApp…', '*' + url)),
    guideStep('Choose OAuth', [h('p', 'Under authentication choose ', h('strong', 'OAuth'), ' and leave client ID and secret empty. Accept the warning, then press ', h('strong', 'Create as a plugin'), '.')], shot('Authentication', '*OAuth', '*I understand and want to continue', '*Create as a plugin')),
    loginStep(), tryStep('Start a new chat, type @, choose WhatsApp, and ask:')],
  Gemini: url => ['This is for Gemini CLI, Google’s Gemini for the terminal. Google does not document a way to add a custom server to the normal Gemini app.',
    guideStep('Add the server', [h('p', 'Paste this into a terminal:'), copy(`gemini mcp add --transport http whatsapp ${url}`)]),
    guideStep('Log in', [h('p', 'Start ', h('code', 'gemini'), ' and type:'), copy('/mcp auth whatsapp')]),
    loginStep(), tryStep('In Gemini CLI, ask:')],
  'Claude Code': url => ['',
    guideStep('Add the server', [h('p', 'Paste this into a terminal:'), copy(`claude mcp add --transport http --scope user whatsapp ${url}`)]),
    guideStep('Log in', [h('p', 'Start ', h('code', 'claude'), ', type this, choose whatsapp and then Authenticate:'), copy('/mcp')]),
    loginStep(), tryStep('Ask:')],
  'Another app': url => ['Any app that accepts a remote MCP server with OAuth can connect.',
    guideStep('Add the server in your app', [h('p', 'Look for “MCP server”, “custom connector” or “remote server”, and paste:'), copy(url), h('p', 'If it asks for a type, choose Streamable HTTP. For sign-in choose OAuth. Leave client ID and secret empty.')], shot('Your app', '*' + url, '*Streamable HTTP', '*OAuth')),
    guideStep('Allow the app here', [h('p', 'The first attempt is refused, because whatsMCP does not know the app yet. It then appears at the top of this page. Press Allow and connect again.')], shot('Connect', 'myapp.example wants to connect', '*Allow')),
    loginStep(), tryStep('Ask:')],
}
let tab = 'Claude'

function connect() {
  const url = state.tunnel.url && state.tunnel.url + '/mcp'
  const [note, ...steps] = url ? guides[tab](url) : []
  const names = Object.keys(guides)
  const choose = name => { tab = name; draw(true); document.getElementById('tab-' + names.indexOf(name)).focus() }
  return [
    h('h1', 'Connect an AI app'),
    state.blocked.length > 0 && h('section.panel', h('h2', 'An app was refused'), h('p', 'Allow it only if you tried to connect it yourself, just now. An app you allow can still not get in without your password.'),
      h('ul.list', state.blocked.map(uri => h('li', h('code', uri), h('span.row', button('Allow', 'allow-callback', { uri }, 'Allowed. Connect again from the app.'), button('Dismiss', 'disallow-callback', { uri })))))),
    url ? [
      h('p', 'Your address, the same for every app:'), copy(url),
      h('div.tabs', { role: 'tablist', 'aria-label': 'AI app', onkeydown: e => {
        const move = { ArrowRight: 1, ArrowLeft: -1 }[e.key]
        if (move) choose(names[(names.indexOf(tab) + move + names.length) % names.length])
      } }, names.map((name, i) => h('button', name, { id: 'tab-' + i, type: 'button', role: 'tab', 'aria-selected': String(name === tab), tabindex: name === tab ? 0 : -1, 'aria-controls': 'guide', onclick: () => choose(name) }))),
      h('div', { id: 'guide', role: 'tabpanel', 'aria-labelledby': 'tab-' + names.indexOf(tab) }, note && h('p.muted', note), h('ol.steps', steps)),
    ] : h('section.panel', h('p', 'Your public address comes first.'), h('a.button.primary', 'Continue the setup', { href: '#home' })),
    h('h2', 'Connected apps'),
    state.apps.length ? h('ul.list', state.apps.map(a => h('li', a.host === 'localhost' || a.host === '127.0.0.1' ? 'An app on a computer' : a.host || 'Unknown app', button('Disconnect', 'disconnect-app', { client: a.client }, 'Disconnected', '.danger')))) : h('p.muted', 'None yet.'),
  ]
}

/* ---------- Settings ---------- */

function settings() {
  const { settings: s, update, tunnel, whatsapp } = state
  const alerts = h('input', { id: 'alerts', type: 'url', placeholder: 'https://ntfy.sh/…', value: s.alerts })
  return [
    h('h1', 'Settings'),
    h('h2', 'Start with the computer'),
    h('label.check', h('input', { type: 'checkbox', checked: s.autostart, onchange: async e => {
      const box = e.target
      try { await api('autostart', { on: String(box.checked) }); say(box.checked ? 'whatsMCP will start by itself' : 'Turned off') } catch (err) { say(err.message) }
      refresh()
    } }), 'Start whatsMCP automatically'),
    s.autostart_note && h('p.muted', s.autostart_note),

    h('h2', 'Password'), state.password ? passwordForm(false) : h('p', h('a', 'Choose one on the Home page', { href: '#home' })),
    h('details', h('summary', 'I forgot it'), h('p', 'Quit whatsMCP, delete the file settings.json in this folder and start again. Messages and WhatsApp stay; AI apps have to log in again.'), copy(s.folder)),

    h('h2', 'Public address'),
    tunnel.url ? copy(tunnel.url + '/mcp') : h('p.muted', 'Not set up yet.'),
    tunnel.expires && h('p.muted', 'The Tailscale sign-in lasts until ' + new Date(tunnel.expires).toLocaleDateString() + '. You get a warning two weeks earlier. The address stays the same when you renew.'),
    tunnel.state === 'online' && h('div.row', button('Renew sign-in', 'renew', {}, 'The link appears here in a moment'), tunnel.login_url && link('Open the sign-in page', tunnel.login_url, '.button.primary')),

    h('h2', 'WhatsApp'),
    whatsapp.linked ? [h('p', 'Linked. Unlink it to use another number. Saved messages stay on this computer.'),
      h('button.danger', 'Unlink WhatsApp', { type: 'button', onclick: e => confirm('Unlink WhatsApp? You will have to scan a new QR code.') && act(e.target, 'unlink', {}, 'Unlinked. Restarting…') })]
      : h('p', h('a', 'Link it on the Home page', { href: '#home' })),

    h('h2', 'Alerts on your phone'),
    h('p', 'Get a message when WhatsApp disconnects, the disk is full or the address stops working. Press “Create one” and save. Then install the free ', link('ntfy app', 'https://ntfy.sh'), ' on your phone and subscribe to the same address. Anyone who knows the address can read the alerts; they never contain messages.'),
    h('form', { onsubmit: e => { e.preventDefault(); act(e.submitter, 'alerts', { url: alerts.value.trim() }, 'Saved') } },
      h('label', 'ntfy address', { for: 'alerts' }), h('div.row', alerts,
        h('button', 'Create one', { type: 'button', onclick: () => { alerts.value = 'https://ntfy.sh/whatsmcp-' + [...crypto.getRandomValues(new Uint8Array(8))].map(n => n.toString(16).padStart(2, '0')).join('') } }),
        h('button.primary', 'Save'))),

    s.callbacks?.length > 0 && [h('h2', 'Extra apps you allowed'), h('ul.list', s.callbacks.map(uri => h('li', h('code', uri), button('Remove', 'disallow-callback', { uri }, 'Removed', '.danger'))))],

    h('h2', 'Version'),
    h('p', `You have ${state.version}. `, update.available ? `Version ${update.latest} is ready.` : update.latest ? 'This is the newest version.' : ''),
    update.error && h('p.error', update.error),
    state.version === 'dev' ? h('p.muted', 'This is a test build. Updates work in downloaded versions.') :
      update.available ? button('Update and restart', 'install-update', {}, 'Updated. Restarting…', '.primary') : button('Check for updates', 'check-update', {}, 'Checked'),

    h('h2', 'Restart or quit'),
    h('p', 'While whatsMCP is off, AI apps cannot reach your messages. Closing this window does not turn it off.'),
    h('div.row', button('Restart', 'restart', {}, 'Restarting…'), h('button.danger', 'Quit', { type: 'button', onclick: e => confirm('Quit whatsMCP? AI apps lose access until you open it again.') && act(e.target, 'quit', {}, 'whatsMCP is off') })),
  ]
}

/* ---------- Log ---------- */

let errorsOnly = true

function log() {
  const out = h('pre.logs', { tabindex: 0, 'aria-label': 'Log' }, 'Loading…')
  let text = ''
  const show = () => {
    const lines = text.split('\n').filter(l => !errorsOnly || /level=(ERROR|WARN)/.test(l))
    out.replaceChildren(...lines.map(l => h('div.' + (l.match(/level=(\w+)/)?.[1] || 'INFO'), l)))
    if (!lines.length) out.textContent = 'No problems so far.'
    out.scrollTop = out.scrollHeight
  }
  const load = async () => {
    try { text = (await api('log')).text; show() } catch (err) { out.textContent = err.message }
  }
  load()
  return [
    h('h1', 'Log'), h('p', 'What happened on this computer. It can contain phone numbers, so read it before you share it.'),
    h('div.row', h('label.check', h('input', { type: 'checkbox', checked: errorsOnly, onchange: e => { errorsOnly = e.target.checked; show() } }), 'Only problems'),
      h('button', 'Reload', { type: 'button', onclick: load }),
      h('button', 'Copy', { type: 'button', onclick: async () => { await navigator.clipboard.writeText(out.innerText); say('Copied') } })),
    out,
  ]
}

/* ---------- Frame ---------- */

const pages = { home, connect, settings, log }
const page = () => pages[location.hash.slice(1)] ? location.hash.slice(1) : 'home'

// What each page depends on. It is redrawn only when that changes, so typing is never interrupted.
const depends = {
  home: () => [step(), state.whatsapp, state.tunnel, state.apps, state.problems, state.drafts, state.update, state.password],
  connect: () => [state.tunnel.url, state.apps, state.blocked],
  settings: () => [state.settings, state.tunnel, state.update, state.whatsapp.linked, state.password],
  log: () => [],
}

function draw(force) {
  const name = page()
  const key = name + JSON.stringify(depends[name]())
  if (!force && key === drawn) return
  const samePage = drawn?.startsWith(name + '[')
  // Only the numbers around the current setup step changed: keep the step itself, with what was typed.
  keptStep = samePage && name === 'home' && !force && step() === main.dataset.step && step() !== 'address' && document.getElementById('step')
  const focused = document.activeElement
  drawn = key
  main.replaceChildren(...pages[name]().flat(3).filter(Boolean))
  if (keptStep && focused.isConnected) focused.focus()
  main.dataset.step = step()
  document.querySelectorAll('nav a').forEach(a => a.hash === '#' + name ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current'))
}

async function refresh() {
  try {
    state = await api('state')
    document.getElementById('offline').hidden = true
    const badge = document.getElementById('blocked-badge')
    badge.hidden = !state.blocked.length
    badge.textContent = state.blocked.length
    draw()
  } catch (err) {
    document.getElementById('offline').hidden = false
  }
}

addEventListener('hashchange', () => { if (state) { draw(true); main.focus(); scrollTo(0, 0) } })
await refresh()
setInterval(refresh, 2000)
