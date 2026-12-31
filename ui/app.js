const main = document.querySelector('main')
const toast = document.getElementById('toast')
if ('androidApp' in window) {
  document.documentElement.classList.add('native')
  // The phone's back button. Returns whether there was something to go back from.
  window.goBack = () => {
    const box = document.querySelector('dialog[open]')
    if (box) { box.close(); return true }
    if (page() === 'home') return false
    location.hash = 'home'
    return true
  }
}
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
  if (res.status === 403) throw new Error('This window lost its access. Close it and open ChatConnector again.')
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
  home: 'M4 11l8-7 8 7v9h-5v-6H9v6H4z',
  connect: 'M9 3v5M15 3v5M6 8h12v3a6 6 0 0 1-12 0zM12 17v4',
  settings: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 5v4M9 15v4',
  log: 'M5 4h14v16H5zM9 9h6M9 13h6',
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

const here = () => state.mobile ? 'phone' : 'computer'

function line() {
  const { whatsapp: wa, tunnel, apps } = state
  const node = (pic, name, kind, text) => h('li' + (kind && '.' + kind), icon(pic), h('strong', name), h('span', text))
  return h('ol.line.card',
    node('phone', 'WhatsApp', wa.online ? 'ok' : wa.linked ? 'broken' : '', wa.online ? 'Connected' : wa.linked ? 'Reconnecting' : 'Not linked'),
    node(state.mobile ? 'phone' : 'computer', 'This ' + here(), state.password ? 'ok' : '', state.password ? 'Running' : 'Needs a password'),
    node('globe', 'Public address', tunnel.state === 'online' ? 'ok' : tunnel.state === 'error' ? 'broken' : '',
      { online: 'Online', error: 'Problem', login: 'Needs sign-in', enable: 'Needs your OK', starting: 'Starting…' }[tunnel.state] || 'Not set up'),
    node('chat', 'AI apps', apps.length ? 'ok' : '', apps.length ? `${apps.length} connected` : 'None yet'))
}

// A form for choosing a password. extra is shown next to the save button.
function passwordForm(saveLabel, extra, saved) {
  const error = h('p.error', { id: 'pw-error', role: 'alert' })
  const input = h('input', { id: 'pw-new', type: 'password', autocomplete: 'new-password', required: true, minlength: 12, 'aria-describedby': 'pw-hint pw-error', spellcheck: 'false' })
  const eye = h('button', 'Show', { type: 'button', 'aria-label': 'Show or hide the password', onclick: () => reveal(input.type === 'password') })
  const reveal = on => { input.type = on ? 'text' : 'password'; eye.textContent = on ? 'Hide' : 'Show' }
  return h('form', { onsubmit: async e => {
    e.preventDefault()
    const failed = await act(e.submitter, 'password', { new: input.value }, 'Password saved')
    error.textContent = failed === true ? '' : failed
    input.setAttribute('aria-invalid', failed !== true)
    if (failed === true) saved?.()
  } },
    h('label', 'New password', { for: 'pw-new' }), h('div.reveal', input, eye),
    h('p.muted', { id: 'pw-hint' }, 'At least 12 characters. ', h('a', 'Create a strong one for me', { href: '#', onclick: e => {
      e.preventDefault()
      const letters = 'abcdefghijkmnpqrstuvwxyz23456789'
      input.value = [...crypto.getRandomValues(new Uint8Array(20))].map(n => letters[n % 32]).join('').match(/.{5}/g).join('-')
      reveal(true)
      navigator.clipboard.writeText(input.value).then(() => say('Copied. Save it in your password manager.'), () => say('Save it in your password manager.'))
    } })),
    error, h('div.actions', extra, h('button.primary', saveLabel)))
}

/* ---------- Dialogs ---------- */

function dialog(title, build) {
  const box = h('dialog', { 'aria-labelledby': 'dialog-title', onclose: () => box.remove() })
  const cancel = h('button', 'Cancel', { type: 'button', onclick: () => box.close() })
  box.append(...[h('h2', title, { id: 'dialog-title' }), build(() => box.close(), cancel)].flat().filter(Boolean))
  document.body.append(box)
  box.showModal()
}

// Runs next after the owner has proved who they are. The server checks that again.
function confirmFirst(next) {
  if (state.confirmed || !state.password) return next()
  dialog('Confirm it is you', (close, cancel) => {
    const done = () => { clearInterval(waiting); close(); next() }
    const waiting = setInterval(() => { if (!error.isConnected) clearInterval(waiting); else if (state.confirmed) done() }, 500)
    const error = h('p.error', { role: 'alert' })
    const password = h('input', { id: 'cf-password', type: 'password', autocomplete: 'current-password', required: true })
    const code = h('input', { id: 'cf-code', inputmode: 'numeric', autocomplete: 'one-time-code', required: true })
    const check = field => async e => {
      e.preventDefault()
      const result = await act(e.submitter, 'confirm', field(), 'Confirmed')
      if (result !== true) error.textContent = result
    }
    const codeForm = h('form', { hidden: true, onsubmit: check(() => ({ code: code.value })) },
      h('label', 'Code from your WhatsApp chat with yourself', { for: 'cf-code' }), h('div.reveal', code, h('button.primary', 'Confirm')))
    return [
      error,
      h('form', { onsubmit: check(() => ({ password: password.value })) },
        h('label', 'Current password', { for: 'cf-password' }), h('div.reveal', password, h('button.primary', 'Confirm'))),
      codeForm,
      h('p.group-title', 'Forgot it?'),
      h('div.row',
        state.passkeys.length > 0 && state.tunnel.state === 'online' && does('Use a passkey', async () => {
          try { open(await api('confirm-link', {}), '_blank') } catch (err) { error.textContent = err.message }
        }),
        state.can_code && does('Send a code to my WhatsApp', async e => {
          const result = await act(e.target, 'send-code', {}, 'Code sent')
          if (result !== true) { error.textContent = result; return }
          error.textContent = ''
          codeForm.hidden = false
          code.focus()
        })),
      !state.can_code && h('p.muted', 'Link the WhatsApp number you set ChatConnector up with, and it can send you a code.'),
      h('div.actions', cancel)]
  })
}

const askPassword = () => confirmFirst(() => dialog('Set a new password', (close, cancel) => [
  h('p.muted', 'Every AI app and browser is logged out and has to log in again with the new password.'),
  passwordForm('Save password', cancel, close)]))

const ask = (title, text, label, path, done, body = {}) => dialog(title, (close, cancel) => [h('p', text), h('div.actions', cancel,
  h('button.danger.primary', label, { type: 'button', onclick: async e => { if (await act(e.currentTarget, path, body, done) === true) close() } }))])

const askAlerts = () => dialog('Alerts on your phone', (close, cancel) => {
  const random = [...crypto.getRandomValues(new Uint8Array(8))].map(n => n.toString(16).padStart(2, '0')).join('')
  const input = h('input', { id: 'alerts', type: 'url', value: state.settings.alerts || 'https://ntfy.sh/chatconnector-' + random })
  return [h('p', 'Get a push message when WhatsApp disconnects or the address stops working.'),
    h('ol', h('li', 'Install the free ', link('ntfy app', 'https://ntfy.sh'), ' on your phone.'), h('li', 'Subscribe there to this address. It was made up just for you, so keep it private.'), h('li', 'Press Turn on.')),
    h('form', { onsubmit: async e => { e.preventDefault(); if (await act(e.submitter, 'alerts', { url: input.value.trim() }, 'Alerts are on') === true) close() } },
      h('label', 'Address', { for: 'alerts' }), input, h('div.actions', cancel, h('button.primary', 'Turn on')))]
})

// Switching the address service needs proof once there is a WhatsApp to protect.
const ownerOnly = next => state.whatsapp.linked ? confirmFirst(next) : next()

const newAddress = () => state.tunnel.url && h('p.notice.warn', 'Your address changes. Connect your AI apps again with the new one, and add your passkeys again.')

const askNgrok = () => ownerOnly(() => dialog('Use ngrok for the address', (close, cancel) => {
  const error = h('p.error', { id: 'ng-error', role: 'alert' })
  const token = h('input', { id: 'ng-token', type: 'password', autocomplete: 'off', spellcheck: 'false', required: true, 'aria-describedby': 'ng-error' })
  return [
    h('details', { open: true }, h('summary', 'Before you choose ngrok'), h('ul',
      h('li', 'ngrok’s servers decrypt what passes through, so ngrok could read it. With Tailscale only this ' + here() + ' can.'),
      h('li', 'In a browser, ngrok shows its own warning first. Press ', h('strong', 'Visit'), ' to go on to your page.'),
      h('li', 'The free plan allows 20,000 requests and 1 GB a month.'))),
    newAddress(),
    h('ol.steps',
      guideStep('Create a free account', [h('p', 'No card is needed.'), link('Open ngrok', 'https://dashboard.ngrok.com/signup', '.button')]),
      guideStep('Copy your authtoken', [h('p', 'It is a long line of letters and numbers.'), link('Show my authtoken', 'https://dashboard.ngrok.com/get-started/your-authtoken', '.button')], shot('Your Authtoken', '••••••••••••', '*Copy')),
      guideStep('Paste it here', h('form', { onsubmit: async e => {
        e.preventDefault()
        const result = await act(e.submitter, 'use-ngrok', { token: token.value }, 'ngrok accepted it. Restarting…')
        if (result === true) close(); else error.textContent = result
      } }, h('label', 'Authtoken', { for: 'ng-token' }), token, error, h('div.actions', cancel, h('button.primary', 'Connect')))))]
}))

const askTailscale = () => ownerOnly(() => dialog('Use Tailscale for the address', (close, cancel) => [
  h('p', 'After a restart, the home page shows how to sign in. Your ngrok authtoken is deleted from this ' + here() + '.'), newAddress(),
  h('div.actions', cancel, h('button.primary', 'Use Tailscale', { type: 'button', onclick: async e => { if (await act(e.currentTarget, 'use-tailscale', {}, 'Restarting…') === true) close() } }))]))

const switchService = () => state.tunnel.provider === 'ngrok' ? does('Use Tailscale instead', askTailscale) : does('Use ngrok instead', askNgrok)

/* ---------- Home steps ---------- */

const setup = {
  password: () => h('section.card.pad', h('h2', 'Choose a password'), h('p.muted', 'You type it when you connect an AI app and when you approve a message.'), passwordForm('Continue')),
  address: () => {
    const t = state.tunnel
    const body = {
      login: [h('p.muted', 'Step 1 of 2'), h('p', 'Your AI apps need an address that reaches this ' + here() + '. Tailscale provides one for free, and it stays the same after restarts. Sign in, or create an account, with Google, Microsoft, GitHub or Apple.'),
        t.login_url ? link('Sign in to Tailscale', t.login_url, '.button.primary') : h('p.muted', 'Preparing the sign-in link…')],
      enable: [h('p.muted', 'Step 2 of 2'), h('p', 'You are signed in. Now allow the public address once. Tailscale calls it Funnel.'),
        t.error && h('p.error', t.error), t.enable_url && link('Allow the public address', t.enable_url, '.button.primary')],
      error: [h('p.error', t.error), h('p.muted', 'ChatConnector keeps trying. If this stays, restart it or look at the Log.'), h('div.row', button('Restart ChatConnector', 'restart', {}, 'Restarting…', '.primary'), t.provider === 'ngrok' && does('Enter another authtoken', askNgrok))],
    }[t.state] || [h('p.muted', 'Starting. This takes a few seconds…')]
    return h('section.card.pad', h('h2', 'Get your public address'), body, ['login', 'enable'].includes(t.state) && h('p.muted', state.mobile ? 'When you finish there, this app opens again automatically. If it does not, close the Tailscale page.' : 'This page continues by itself.'),
      h('div.other', h('p.muted', t.provider === 'ngrok' ? 'Your address comes from ngrok.' : 'You do not want Tailscale, or it does not work?'), switchService()))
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
    return h('section.card.pad', h('h2', 'Link WhatsApp'), h('div.split', image, h('div',
      h('ol', h('li', 'Open WhatsApp on your phone.'), h('li', 'Tap ', h('strong', 'Linked devices'), ' (in the menu, or under Settings).'), h('li', 'Tap ', h('strong', 'Link a device'), ' and point the camera here.')),
      error,
      h('p.muted', 'This is not an official WhatsApp connection. WhatsApp does not allow it in its terms and could ban the number.'),
      h('details', { open: state.mobile }, h('summary', state.mobile ? 'WhatsApp is on this same phone' : 'I cannot scan'),
        h('form', { onsubmit: e => { e.preventDefault(); act(e.submitter, 'pair', { phone: phone.value }, result => { code.textContent = result }) } },
          h('label', 'Your WhatsApp number, with country code', { for: 'phone' }), phone, h('p', h('button', 'Get a code to type'))),
        code, h('p.muted', 'On the phone choose “Link with phone number instead” and type the code. It lasts about two minutes.')))))
  },
  connect: () => h('section.card.pad', h('h2', 'Connect your first AI app'), h('p', 'WhatsApp and your address are ready. The guide shows every click, with the text to paste.'), h('a.button.primary', 'Open the guide', { href: '#connect' })),
  done: () => h('section.card.pad', h('h2', 'Everything works'), h('p', 'Ask your AI app something like:'),
    h('ul', h('li', '“List my latest WhatsApp chats”'), h('li', '“Summarize my chat with Ana since Monday”'), h('li', '“Draft a reply to Ana saying I will be there at ten”')),
    h('p.muted', state.settings.approval ? 'Drafts are never sent until you approve them.' : 'Approval is off: your AI apps send messages without asking you.')),
}

// Once messages arrived, a missing part is a fault to repair and no longer a first setup.
const wasSetUp = () => state.whatsapp.messages > 0

function step() {
  if (!state.password) return 'password'
  if (wasSetUp() && !state.whatsapp.linked) return 'whatsapp'
  if (state.tunnel.state !== 'online') return 'address'
  if (!state.whatsapp.linked) return 'whatsapp'
  return state.apps.length ? 'done' : 'connect'
}

const linkAgain = () => ask('Link WhatsApp again?', 'You get a new QR code to scan. Saved messages stay on this ' + here() + '. On your phone, under Linked devices, remove the old ChatConnector entry if it is still there.', 'Link again', 'unlink', 'Restarting. The QR code appears in a few seconds…')

const reconnectCard = () => h('section.card.pad', h('h2', 'WhatsApp is disconnected'),
  h('p', 'ChatConnector keeps trying by itself. If your internet works and this stays, reconnect. If that does not help, link again.'),
  state.whatsapp.error && h('p.error', state.whatsapp.error),
  h('div.row', button('Reconnect now', 'reconnect', {}, 'Connected again', '.primary'), does('Link again', linkAgain)))

function home() {
  const offline = state.whatsapp.linked && !state.whatsapp.online
  const repair = wasSetUp() && ['address', 'whatsapp'].includes(step())
  const now = step()
  return [
    h('h1', offline || repair ? 'Something needs your attention' : now === 'done' ? 'Your WhatsApp is connected' : 'Let’s set things up'),
    h('p.muted', now === 'done' ? `${state.whatsapp.messages.toLocaleString()} messages from ${state.whatsapp.chats} chats, kept on this ${here()}.` : repair ? 'Your messages and settings are safe. Follow the step below.' : 'Four steps. You only do this once.'),
    line(),
    offline && reconnectCard(),
    state.problems.filter(p => !(offline && p.startsWith('WhatsApp is disconnected'))).map(p => h('p.notice.warn', p)),
    state.update.available && h('p.notice.warn', `Version ${state.update.latest} is ready. `, h('a', 'Update in Settings', { href: '#settings' })),
    state.drafts.length > 0 && [h('p.group-title', 'Waiting for your approval'),
      h('section.card', state.drafts.map(d => item('Message to ' + (d.name || 'an unnamed chat'), 'Not sent yet', link('Review', d.url, '.button.primary'))))],
    !(offline && now === 'done') && (keptStep || h('div', { id: 'step' }, setup[now]())),
  ]
}

/* ---------- Connect ---------- */

// A drawing of the screen in question. The part to use starts with "*".
function shot(title, ...rows) {
  return h('figure.shot', h('div', { role: 'img', 'aria-label': `${title}: use ${rows.filter(r => r[0] === '*').map(r => r.slice(1)).join(', ')}` },
    h('b', title), rows.map(r => r[0] === '*' ? h('i.here', r.slice(1)) : h('i', r))),
    h('figcaption', { hidden: true }, title))
}

const guideStep = (title, text, picture) => h('li', h('div', h('h3', title), text), picture || h('span'))

const loginStep = () => guideStep('Log in to your own server', [
  h('p', 'A page of your ChatConnector opens. Check that the address starts with:'), copy(state.tunnel.url),
  h('p', 'Then enter your ChatConnector password and press ', h('strong', 'Allow'), '.'), does('Forgot password?', askPassword)],
  shot('ChatConnector', 'Password', '*Your ChatConnector password', '*Allow'))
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
    guideStep('Allow the app here', [h('p', 'The first attempt is refused, because ChatConnector does not know the app yet. It then appears at the top of this page. Press Allow and connect again.')], shot('Connect', 'myapp.example wants to connect', '*Allow')),
    loginStep(), tryStep('Ask:')],
}
let tab = 'Claude'
const copyless = text => h('p', h('code', text))
const appName = host => ({ 'claude.ai': 'Claude', 'claude.com': 'Claude', 'chatgpt.com': 'ChatGPT', localhost: 'An app on a computer', '127.0.0.1': 'An app on a computer' })[host] || host || 'Unknown app'

function connect() {
  const url = state.tunnel.url && state.tunnel.url + '/mcp'
  const [note, ...steps] = url ? guides[tab](url) : []
  const names = Object.keys(guides)
  const choose = name => { tab = name; draw(true); document.getElementById('tab-' + names.indexOf(name)).focus() }
  return [
    h('h1', 'Connect an AI app'),
    h('p.muted', 'Choose your app and follow the steps. In the drawings, yellow is what you press or fill in.'),
    state.blocked.length > 0 && h('section.card.pad', h('h2', 'An app was refused'), h('p', 'Allow it only if you tried to connect it yourself, just now. An app you allow can still not get in without your password.'),
      state.blocked.map(uri => h('div', copyless(uri), h('div.row', button('Allow', 'allow-callback', { uri }, 'Allowed. Connect again from the app.', '.primary'), button('Dismiss', 'disallow-callback', { uri }))))),
    url ? [
      h('div.tabs', { role: 'tablist', 'aria-label': 'AI app', onkeydown: e => {
        const move = { ArrowRight: 1, ArrowLeft: -1 }[e.key]
        if (move) choose(names[(names.indexOf(tab) + move + names.length) % names.length])
      } }, names.map((name, i) => h('button', name, { id: 'tab-' + i, type: 'button', role: 'tab', 'aria-selected': String(name === tab), tabindex: name === tab ? 0 : -1, 'aria-controls': 'guide', onclick: () => choose(name) }))),
      h('div.card.pad', { id: 'guide', role: 'tabpanel', 'aria-labelledby': 'tab-' + names.indexOf(tab) }, note && h('p.muted', note), h('ol.steps', steps)),
    ] : h('section.card.pad', h('p', 'Your public address comes first.'), h('a.button.primary', 'Continue the setup', { href: '#home' })),
    h('p.group-title', 'Connected apps'),
    h('section.card', state.apps.length ? state.apps.map(a => item(appName(a.host), state.settings.approval ? 'Can read messages and prepare drafts' : 'Can read and send messages', button('Disconnect', 'disconnect-app', { client: a.client }, 'Disconnected', '.danger'))) : item('None yet', 'Apps appear here after they log in')),
  ]
}

/* ---------- Settings ---------- */

// One line in a card: what it is on the left, one thing to do on the right.
const item = (title, text, ...control) => h('div.item', h('div', h('strong', title), text && h('span', text)), control.length > 0 && h('div.row', control))
const group = (title, ...items) => [h('p.group-title', title), h('section.card', items)]
const does = (label, onclick, kind = '') => h('button' + kind, label, { type: 'button', onclick })

function settings() {
  const { settings: s, update, tunnel, whatsapp } = state
  const url = tunnel.url && tunnel.url + '/mcp'
  return [
    h('h1', 'Settings'),
    group('General',
      item('Start with the ' + here(), s.autostart_note || 'So your AI apps can always reach it', h('input.switch', { type: 'checkbox', role: 'switch', 'aria-label': 'Start with the ' + here(), checked: s.autostart, onchange: async e => {
        const on = e.target.checked
        try { await api('autostart', { on: String(on) }); say(on ? 'ChatConnector will start by itself' : 'Turned off') } catch (err) { say(err.message) }
        refresh()
      } })),
      item('Notifications on this ' + here(), 'When WhatsApp disconnects or something needs you', button('Test', 'test-notification', {}, 'Sent'), h('input.switch', { type: 'checkbox', role: 'switch', 'aria-label': 'Notifications on this ' + here(), checked: s.notifications, onchange: async e => {
        try { await api('notifications', { on: String(e.target.checked) }) } catch (err) { say(err.message) }
        refresh()
      } })),
      item(state.mobile ? 'Alerts on another phone' : 'Alerts on your phone', s.alerts ? 'On' : 'Off', s.alerts && button('Turn off', 'alerts', { url: '' }, 'Alerts are off'), does(s.alerts ? 'Show address' : 'Set up', askAlerts))),
    group('Sending',
      item('Approve every message', s.approval ? 'Nothing is sent until you approve it' : 'Off: AI apps send without asking you', h('input.switch', { type: 'checkbox', role: 'switch', 'aria-label': 'Approve every message', checked: s.approval, onchange: async e => {
        if (e.target.checked) {
          try { await api('approval', { on: 'true' }); say('You approve every message again') } catch (err) { say(err.message) }
          return refresh()
        }
        e.target.checked = true // stays on until confirmed
        confirmFirst(() => ask('Send without asking you?', 'Your AI apps will send WhatsApp messages at once, in your name. A message someone sends you could trick the AI into sending something you did not want. Messages with a link or number copied from a different chat still wait for you.', 'Turn approval off', 'approval', 'Approval is off', { on: 'false' }))
      } }))),
    group('Access',
      state.password ? item('Password', 'Changing it needs the old one, a passkey or a code from your WhatsApp', does('Change password', askPassword)) : item('Password', 'Not set yet', h('a.button', 'Set it up', { href: '#home' })),
      item('Passkeys', state.passkeys.length ? 'Log in with fingerprint, face or device PIN' : 'Log in with your fingerprint, face or device PIN instead of the password', tunnel.url && link('Add a passkey', tunnel.url + '/passkeys', '.button')),
      state.passkeys.map(k => item(k.name, 'Passkey added ' + new Date(k.added).toLocaleDateString(undefined, { dateStyle: 'long' }),
        does('Remove', () => confirmFirst(() => ask('Remove this passkey?', 'That device can then only log in with the password.', 'Remove', 'remove-passkey', 'Removed', { id: k.id })), '.danger'))),
      item('Public address', url || 'Not set up yet', url && does('Copy', async () => { await navigator.clipboard.writeText(url); say('Address copied') })),
      item('Address service', tunnel.provider === 'ngrok' ? 'ngrok' : 'Tailscale', switchService()),
      tunnel.expires && item('Tailscale sign-in', 'Valid until ' + new Date(tunnel.expires).toLocaleDateString(undefined, { dateStyle: 'long' }) + '. You are warned two weeks before',
        tunnel.login_url ? link('Open sign-in page', tunnel.login_url, '.button.primary') : button('Renew', 'renew', {}, 'Preparing the sign-in page…')),
      (s.callbacks || []).map(uri => item('Extra app you allowed', uri, button('Remove', 'disallow-callback', { uri }, 'Removed', '.danger')))),
    group('WhatsApp',
      whatsapp.linked ? item('Linked phone', whatsapp.online ? 'Connected' : 'Disconnected', !whatsapp.online && button('Reconnect now', 'reconnect', {}, 'Connected again', '.primary'), does('Unlink', () => ask('Unlink WhatsApp?', 'New messages stop arriving until you scan a new QR code. Saved messages stay on this ' + here() + '.', 'Unlink', 'unlink', 'Unlinked. Restarting…'), '.danger'))
        : item('Linked phone', 'None', h('a.button', 'Link it', { href: '#home' }))),
    group('App',
      item('Version ' + state.version, update.error || (update.available ? `Version ${update.latest} is ready` : update.latest ? 'Up to date' : state.version === 'dev' ? 'Test build, without updates' : 'Not checked yet'),
        state.version !== 'dev' && (update.available && state.mobile ? link('Download', update.download, '.button.primary') : update.available ? button('Update now', 'install-update', {}, 'Updated. Restarting…', '.primary') : button('Check for updates', 'check-update', {}, 'Checked'))),
      item('Restart', 'Takes a few seconds', button('Restart', 'restart', {}, 'Restarting…')),
      item('License', 'Free software under the GNU GPL 3, without warranty. It includes libraries by other people', link('Show licenses', 'licenses.txt', '.button'), link('Source code', 'https://github.com/Julien-Mutton/chatconnector', '.button')),
      item('Quit', 'Closing the window keeps it running. Quitting turns it off', does('Quit', () => ask('Quit ChatConnector?', 'Your AI apps lose access until you open it again.', 'Quit', 'quit', 'ChatConnector is off'), '.danger'))),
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
    h('h1', 'Log'), h('p.muted', 'It can contain phone numbers, so read it before you share it.'),
    h('section.card',
      h('div.item', h('label.check', h('input.switch', { type: 'checkbox', role: 'switch', checked: errorsOnly, onchange: e => { errorsOnly = e.target.checked; show() } }), 'Only problems'),
        h('div.row', does('Reload', load), does('Copy', async () => { await navigator.clipboard.writeText(out.innerText); say('Copied') }))),
      out),
  ]
}

/* ---------- Frame ---------- */

const pages = { home, connect, settings, log }
const badge = h('span.badge', { hidden: true })
document.querySelector('nav').append(...Object.keys(pages).map(name => h('a', icon(name), name[0].toUpperCase() + name.slice(1), name === 'connect' && badge, { href: '#' + name })))
const page = () => pages[location.hash.slice(1)] ? location.hash.slice(1) : 'home'

// What each page depends on. It is redrawn only when that changes, so typing is never interrupted.
const depends = {
  home: () => [step(), state.whatsapp, state.tunnel, state.apps, state.problems, state.drafts, state.update, state.password, state.settings.approval],
  connect: () => [state.tunnel.url, state.apps, state.blocked, state.settings.approval],
  settings: () => [state.settings, state.tunnel, state.update, state.whatsapp.linked, state.whatsapp.online, state.password, state.passkeys],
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

// Tailscale's pages open in the browser. When the owner finished one, say so and, on Android, return to the app.
let asked
function followTailscale(now) {
  if (asked && asked !== now && ['enable', 'online'].includes(now)) {
    say(now === 'online' ? 'Your public address is ready' : 'Signed in. One step left')
    window.androidApp?.back()
    asked = null
  }
  if (['login', 'enable'].includes(now)) asked = now
}

async function refresh() {
  try {
    const fresh = await api('state')
    if (state && state.version !== fresh.version) return location.reload() // an update brought a new window
    state = fresh
    followTailscale(state.tunnel.state)
    document.getElementById('offline').hidden = true
    badge.hidden = !state.blocked.length
    badge.textContent = state.blocked.length
    const now = step()
    const status = document.getElementById('status')
    const broken = state.problems.length > 0 || (wasSetUp() && now !== 'done' && now !== 'connect') || (state.whatsapp.linked && !state.whatsapp.online) || state.tunnel.state === 'error'
    status.className = 'dot ' + (broken ? 'broken' : now === 'done' || now === 'connect' ? 'ok' : '')
    status.textContent = broken ? 'Needs attention' : now === 'done' || now === 'connect' ? 'Running' : 'Setup not finished'
    draw()
  } catch (err) {
    document.getElementById('offline').hidden = false
  }
}

addEventListener('hashchange', () => {
  if (!state) return
  draw(true)
  main.focus()
  scrollTo(0, 0)
  main.getAnimations().forEach(a => { a.cancel(); a.play() }) // the Android app fades every page in
})
await refresh()
if (location.hash === '#password' && state) { // opened from “Forgot password?” on the login page
  location.hash = 'settings'
  askPassword()
}
setInterval(() => { if (!document.hidden || (window.androidApp && asked)) refresh() }, 2000)
document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh() })
