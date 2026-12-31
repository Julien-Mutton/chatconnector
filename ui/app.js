const main = document.querySelector('main')
const toast = document.getElementById('toast')
if ('androidApp' in window) {
  document.documentElement.classList.add('native')
  // The phone's back button. Returns whether there was something to go back from.
  window.goBack = () => {
    const box = document.querySelector('dialog[open]')
    if (box) { box.close(); return true }
    const back = document.querySelector('main .back')
    if (back) { back.click(); return true }
    if (page() === 'home') return false
    location.hash = 'home'
    return true
  }
}
let state, drawn, toastTimer, keptStep
// Which small screen of a longer task is open: the address service, the way to link WhatsApp, the guide of an AI app.
let view = {}

// Portuguese, from the same file as language.go: exact texts, and phrases with {} for the parts that change.
let words, phrases
function tr(text) {
  if (!words || typeof text !== 'string') return text
  const [, before, core, after] = text.match(/^(\s*)([^]*?)(\s*)$/)
  if (words[core]) return before + words[core] + after
  const fits = phrases.find(p => p.english.test(core))
  if (!fits) return text
  const parts = core.match(fits.english).slice(1)
  return before + fits.to.replace(/\{t?\}/g, slot => slot === '{t}' ? tr(parts.shift()) : parts.shift()) + after
}
async function usePortuguese() {
  words = await (await fetch('pt.json')).json()
  phrases = Object.keys(words).filter(k => k.includes('{}')).sort((a, b) => b.length - a.length)
    .map(k => ({ english: new RegExp('^' + k.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replaceAll('{}', '([^]+?)') + '$'), to: words[k] }))
  document.documentElement.lang = 'pt-BR'
}

// h('p.muted', 'text') builds an element. Text is never parsed as HTML.
function h(spec, ...parts) {
  const [tag, ...classes] = spec.split('.')
  const el = document.createElement(tag)
  if (classes.length) el.className = classes.join(' ')
  for (const part of parts.flat(Infinity)) {
    if (part == null || part === false) continue
    if (part instanceof Node || typeof part !== 'object') el.append(['code', 'b', 'i'].includes(tag) ? part : tr(part)) // b and i: names in other apps, which stay as they are
    else for (const [k, v] of Object.entries(part)) k.startsWith('on') ? el.addEventListener(k.slice(2), v) : v != null && v !== false && el.setAttribute(k, v === true ? '' : ['aria-label', 'alt'].includes(k) ? tr(v) : v)
  }
  return el
}

function say(text) {
  toast.textContent = tr(text)
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { toast.textContent = '' }, 4000)
}

async function api(path, body) {
  const res = await fetch('/api/' + path, body && { method: 'POST', body: JSON.stringify(body) })
  if (res.status === 403) throw new Error(tr('This window lost its access. Close it and open ChatConnector again.'))
  const out = await res.json()
  if (!res.ok) throw new Error(tr(out.error))
  return body ? out.result : out
}

// Runs an action while its button shows that it is busy.
async function act(button, path, body, done) {
  const label = button.textContent
  button.disabled = true
  button.textContent = tr('Working…')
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
    e.target.textContent = tr('Copied')
    setTimeout(() => { e.target.textContent = tr('Copy') }, 2000)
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
  bell: 'M6 17V11a6 6 0 0 1 12 0v6zM4 17h16M10 21h4',
  lock: 'M5 11h14v9H5zM8 11V8a4 4 0 0 1 8 0v3',
  info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M12 11v5M12 8v.01',
  next: 'M9 5l7 7-7 7',
  back: 'M15 5l-7 7 7 7',
}

// The apps' own logos, from Simple Icons: colour and shape.
const logos = {
  Claude: ['#d97757', 'm4.7144 15.9555 4.7174-2.6471.079-.2307-.079-.1275h-.2307l-.7893-.0486-2.6956-.0729-2.3375-.0971-2.2646-.1214-.5707-.1215-.5343-.7042.0546-.3522.4797-.3218.686.0608 1.5179.1032 2.2767.1578 1.6514.0972 2.4468.255h.3886l.0546-.1579-.1336-.0971-.1032-.0972L6.973 9.8356l-2.55-1.6879-1.3356-.9714-.7225-.4918-.3643-.4614-.1578-1.0078.6557-.7225.8803.0607.2246.0607.8925.686 1.9064 1.4754 2.4893 1.8336.3643.3035.1457-.1032.0182-.0728-.164-.2733-1.3539-2.4467-1.445-2.4893-.6435-1.032-.17-.6194c-.0607-.255-.1032-.4674-.1032-.7285L6.287.1335 6.6997 0l.9957.1336.419.3642.6192 1.4147 1.0018 2.2282 1.5543 3.0296.4553.8985.2429.8318.091.255h.1579v-.1457l.1275-1.706.2368-2.0947.2307-2.6957.0789-.7589.3764-.9107.7468-.4918.5828.2793.4797.686-.0668.4433-.2853 1.8517-.5586 2.9021-.3643 1.9429h.2125l.2429-.2429.9835-1.3053 1.6514-2.0643.7286-.8196.85-.9046.5464-.4311h1.0321l.759 1.1293-.34 1.1657-1.0625 1.3478-.8804 1.1414-1.2628 1.7-.7893 1.36.0729.1093.1882-.0183 2.8535-.607 1.5421-.2794 1.8396-.3157.8318.3886.091.3946-.3278.8075-1.967.4857-2.3072.4614-3.4364.8136-.0425.0304.0486.0607 1.5482.1457.6618.0364h1.621l3.0175.2247.7892.522.4736.6376-.079.4857-1.2142.6193-1.6393-.3886-3.825-.9107-1.3113-.3279h-.1822v.1093l1.0929 1.0686 2.0035 1.8092 2.5075 2.3314.1275.5768-.3218.4554-.34-.0486-2.2039-1.6575-.85-.7468-1.9246-1.621h-.1275v.17l.4432.6496 2.3436 3.5214.1214 1.0807-.17.3521-.6071.2125-.6679-.1214-1.3721-1.9246L14.38 17.959l-1.1414-1.9428-.1397.079-.674 7.2552-.3156.3703-.7286.2793-.6071-.4614-.3218-.7468.3218-1.4753.3886-1.9246.3157-1.53.2853-1.9004.17-.6314-.0121-.0425-.1397.0182-1.4328 1.9672-2.1796 2.9446-1.7243 1.8456-.4128.164-.7164-.3704.0667-.6618.4008-.5889 2.386-3.0357 1.4389-1.882.929-1.0868-.0062-.1579h-.0546l-6.3385 4.1164-1.1293.1457-.4857-.4554.0608-.7467.2307-.2429 1.9064-1.3114Z'],
  ChatGPT: ['var(--ink)', 'M22.2819 9.8211a5.9847 5.9847 0 0 0-.5157-4.9108 6.0462 6.0462 0 0 0-6.5098-2.9A6.0651 6.0651 0 0 0 4.9807 4.1818a5.9847 5.9847 0 0 0-3.9977 2.9 6.0462 6.0462 0 0 0 .7427 7.0966 5.98 5.98 0 0 0 .511 4.9107 6.051 6.051 0 0 0 6.5146 2.9001A5.9847 5.9847 0 0 0 13.2599 24a6.0557 6.0557 0 0 0 5.7718-4.2058 5.9894 5.9894 0 0 0 3.9977-2.9001 6.0557 6.0557 0 0 0-.7475-7.0729zm-9.022 12.6081a4.4755 4.4755 0 0 1-2.8764-1.0408l.1419-.0804 4.7783-2.7582a.7948.7948 0 0 0 .3927-.6813v-6.7369l2.02 1.1686a.071.071 0 0 1 .038.052v5.5826a4.504 4.504 0 0 1-4.4945 4.4944zm-9.6607-4.1254a4.4708 4.4708 0 0 1-.5346-3.0137l.142.0852 4.783 2.7582a.7712.7712 0 0 0 .7806 0l5.8428-3.3685v2.3324a.0804.0804 0 0 1-.0332.0615L9.74 19.9502a4.4992 4.4992 0 0 1-6.1408-1.6464zM2.3408 7.8956a4.485 4.485 0 0 1 2.3655-1.9728V11.6a.7664.7664 0 0 0 .3879.6765l5.8144 3.3543-2.0201 1.1685a.0757.0757 0 0 1-.071 0l-4.8303-2.7865A4.504 4.504 0 0 1 2.3408 7.872zm16.5963 3.8558L13.1038 8.364 15.1192 7.2a.0757.0757 0 0 1 .071 0l4.8303 2.7913a4.4944 4.4944 0 0 1-.6765 8.1042v-5.6772a.79.79 0 0 0-.407-.667zm2.0107-3.0231l-.142-.0852-4.7735-2.7818a.7759.7759 0 0 0-.7854 0L9.409 9.2297V6.8974a.0662.0662 0 0 1 .0284-.0615l4.8303-2.7866a4.4992 4.4992 0 0 1 6.6802 4.66zM8.3065 12.863l-2.02-1.1638a.0804.0804 0 0 1-.038-.0567V6.0742a4.4992 4.4992 0 0 1 7.3757-3.4537l-.142.0805L8.704 5.459a.7948.7948 0 0 0-.3927.6813zm1.0976-2.3654l2.602-1.4998 2.6069 1.4998v2.9994l-2.5974 1.4997-2.6067-1.4997Z'],
  Gemini: ['#8e75b2', 'M11.04 19.32Q12 21.51 12 24q0-2.49.93-4.68.96-2.19 2.58-3.81t3.81-2.55Q21.51 12 24 12q-2.49 0-4.68-.93a12.3 12.3 0 0 1-3.81-2.58 12.3 12.3 0 0 1-2.58-3.81Q12 2.49 12 0q0 2.49-.96 4.68-.93 2.19-2.55 3.81a12.3 12.3 0 0 1-3.81 2.58Q2.49 12 0 12q2.49 0 4.68.96 2.19.93 3.81 2.55t2.55 3.81'],
}
logos['Claude Code'] = logos.Claude
logos['Gemini CLI'] = logos.Gemini

function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('aria-hidden', 'true')
  const [color, shape] = logos[name] || []
  path.setAttribute('d', shape || icons[name])
  if (color) { path.setAttribute('fill', color); path.setAttribute('stroke', 'none') }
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
  const reveal = on => { input.type = on ? 'text' : 'password'; eye.textContent = tr(on ? 'Hide' : 'Show') }
  return h('form', { onsubmit: async e => {
    e.preventDefault()
    const failed = await act(e.submitter, 'password', { new: input.value }, 'Password saved')
    error.textContent = failed === true ? '' : failed
    input.setAttribute('aria-invalid', failed !== true)
    if (failed === true) saved?.()
  } },
    h('label', 'New password', { for: 'pw-new' }), h('div.reveal', input, eye),
    h('p.muted', { id: 'pw-hint' }, 'At least 12 characters.'), h('button', 'Create a strong one for me', { type: 'button', onclick: () => {
      const letters = 'abcdefghijkmnpqrstuvwxyz23456789'
      input.value = [...crypto.getRandomValues(new Uint8Array(20))].map(n => letters[n % 32]).join('').match(/.{5}/g).join('-')
      reveal(true)
      navigator.clipboard.writeText(input.value).then(() => say('Copied. Save it in your password manager.'), () => say('Save it in your password manager.'))
    } }),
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

const askTailscale = () => ownerOnly(() => dialog('Use Tailscale?', (close, cancel) => [
  h('p', 'After a restart, you sign in to Tailscale. Your ngrok authtoken is deleted from this ' + here() + '.'), newAddress(),
  h('div.actions', cancel, h('button.primary', 'Use Tailscale', { type: 'button', onclick: async e => {
    if (await act(e.currentTarget, 'use-tailscale', {}, 'Restarting…') !== true) return
    close()
    location.hash = 'home'
    show({ service: 'tailscale' })
  } }))]))

const askReport = () => dialog('Report a problem', (close, cancel) => {
  const what = h('textarea', { id: 'report-what', rows: 3, maxlength: 1000, required: true }), details = h('textarea', { id: 'report-details', rows: 7, maxlength: 2500, spellcheck: 'false' })
  api('report').then(r => { details.value = r.text }, err => say(err.message))
  return h('form', { onsubmit: e => {
    e.preventDefault()
    const body = what.value.trim() + '\n\n```\n' + details.value.trim() + '\n```'
    open('https://github.com/Julien-Mutton/chatconnector/issues/new?' + new URLSearchParams({ title: what.value.trim().split('\n')[0].slice(0, 80), body }), '_blank')
    close()
  } },
    h('label', 'What went wrong?', { for: 'report-what' }), what,
    h('label', 'Technical details', { for: 'report-details' }), details,
    h('p.muted', 'Phone numbers, addresses and accounts that the app recognized were removed. Check the text and delete what else you do not want to share.'),
    h('p.muted', 'Next, GitHub opens with this text. You need a free account there. Everybody can read it once you press Create.'),
    h('div.actions', cancel, h('button.primary', 'Continue on GitHub')))
})

/* ---------- Setup: one small thing per screen ---------- */

function show(change) {
  Object.assign(view, change)
  draw(true)
  arrive()
}

const screen = (title, text, ...rest) => h('section.screen', h('h1', title), text && h('p.lead', text), rest)
const backTo = change => h('button.back', icon('back'), { type: 'button', 'aria-label': 'Back', onclick: () => show(change) })
const more = (label, change) => h('button.quiet', label, { type: 'button', onclick: () => show(change) })

const services = {
  tailscale: ['Tailscale', 'Free and private. You sign in with Google, Microsoft, GitHub or Apple.'],
  ngrok: ['ngrok', 'Also free. You copy a key from its website. ngrok could read what passes through.'],
}

function chooseService() {
  const now = state.tunnel.provider === 'ngrok' ? 'ngrok' : 'tailscale'
  return screen('Choose an address service', 'Your AI apps need a web address to reach this ' + here() + '. Both services give you one.',
    h('form', { onsubmit: e => {
      e.preventDefault()
      const picked = new FormData(e.target).get('service')
      if (picked === 'ngrok') ownerOnly(() => show({ service: 'ngrok', token: false }))
      else if (now === 'ngrok') askTailscale()
      else show({ service: 'tailscale' })
    } },
    Object.entries(services).map(([id, [name, text]]) => h('label.option', h('input', { type: 'radio', name: 'service', value: id, checked: id === now }),
      h('span', h('strong', name, id === 'tailscale' && h('em', 'Recommended')), text))),
    h('div.actions', h('button.primary', 'Continue'))))
}

function ngrokScreens() {
  if (!view.token) return [backTo({ service: 'choose' }), screen('Create a free ngrok account', 'It opens in your browser. No card is needed. Come back here when you are done.',
    newAddress(),
    h('details', h('summary', 'What is different with ngrok?'), h('ul',
      h('li', 'ngrok decrypts what passes through. With Tailscale, only this ' + here() + ' can.'),
      h('li', 'It shows its own warning page first. Press Visit there.'),
      h('li', 'The free plan allows 20,000 requests and 1 GB a month.'))),
    h('div.actions', link('Open ngrok', 'https://dashboard.ngrok.com/signup', '.button.primary'), h('button', 'I have an account', { type: 'button', onclick: () => show({ token: true }) })))]
  const error = h('p.error', { id: 'ng-error', role: 'alert' })
  const token = h('input', { id: 'ng-token', type: 'password', autocomplete: 'off', spellcheck: 'false', required: true, 'aria-describedby': 'ng-error' })
  return [backTo({ token: false }), screen('Paste your ngrok key', 'ngrok calls it “authtoken”. Open the page, press Copy there, and paste it here.',
    h('p', link('Show my authtoken', 'https://dashboard.ngrok.com/get-started/your-authtoken', '.button')),
    h('form', { onsubmit: async e => {
      e.preventDefault()
      const result = await act(e.submitter, 'use-ngrok', { token: token.value }, 'ngrok accepted it. Restarting…')
      if (result !== true) { error.textContent = result; return }
      location.hash = 'home'
      show({ service: 'started', token: false })
    } }, h('label', 'Authtoken', { for: 'ng-token' }), token, error, h('div.actions', h('button.primary', 'Connect'))))]
}

function addressStep() {
  const t = state.tunnel
  if (view.service === 'ngrok') return ngrokScreens()
  if (view.service === 'choose' || (t.state === 'login' && !view.service && !wasSetUp())) return chooseService()
  const returns = () => h('p.muted', state.mobile ? 'This app opens again when you finish. If it does not, close the browser page.' : 'This page continues by itself.')
  return {
    login: [backTo({ service: 'choose' }), screen('Sign in to Tailscale', 'It opens in your browser. A free account is enough.', returns(),
      h('div.actions', t.login_url ? link('Sign in to Tailscale', t.login_url, '.button.primary') : h('p.muted', { role: 'status' }, 'Preparing the sign-in page…')))],
    enable: screen('Allow the address', 'You are signed in. Now allow the public address once. Tailscale calls it Funnel.', t.error && h('p.error', t.error), returns(),
      h('div.actions', t.enable_url && link('Allow the address', t.enable_url, '.button.primary'), more('Choose another service', { service: 'choose' }))),
    error: screen('The address does not work', 'ChatConnector keeps trying by itself.', h('p.error', t.error),
      h('div.actions', button('Restart ChatConnector', 'restart', {}, 'Restarting…', '.primary'),
        t.provider === 'ngrok' && does('Enter another key', () => ownerOnly(() => show({ service: 'ngrok', token: true }))),
        more('Choose another service', { service: 'choose' }), h('a.button.quiet', 'Look at the log', { href: '#log' }))),
  }[t.state] || screen('Getting your address ready', 'This takes a few seconds…')
}

const unofficial = () => h('p.muted', 'This is not an official WhatsApp connection. WhatsApp does not allow it in its terms and could ban the number.')
const whatsApps = { 'com.whatsapp.w4b': 'Open WhatsApp Business', 'com.whatsapp': 'Open WhatsApp' }

function whatsappStep() {
  const way = view.link || (state.mobile ? 'number' : 'qr')
  const failed = h('p.error', { role: 'alert' })
  if (way === 'qr') {
    const image = h('img.qr', { alt: 'QR code to scan with WhatsApp' })
    const load = async first => {
      if (!first && !image.isConnected) return
      try {
        image.src = (await api('qr')).image
        failed.textContent = ''
      } catch (err) { failed.textContent = err.message }
      setTimeout(load, 5000)
    }
    load(true)
    return [state.mobile && backTo({ link: 'number' }), screen('Scan this with WhatsApp', state.mobile && 'Use the other phone, the one that has WhatsApp.', image, failed,
      h('ol', h('li', 'Open WhatsApp and go to ', h('strong', 'Linked devices'), '.'), h('li', 'Tap ', h('strong', 'Link a device'), ' and scan the code.')),
      unofficial(), more('I cannot scan it. Use a code instead', { link: 'number' }))]
  }
  const getCode = async (target, phone) => {
    const result = await act(target, 'pair', { phone }, code => show({ link: 'code', phone, code }))
    if (result !== true) failed.textContent = result
  }
  if (way === 'code') {
    const installed = (window.androidApp?.whatsApps?.() || '').split(' ').filter(Boolean)
    return [backTo({ link: 'number' }), screen('Type this code in WhatsApp', '', copy(view.code),
      h('ol', h('li', 'WhatsApp sends you a notification about linking a device. Tap it.'), h('li', 'Type the code there.')),
      h('details', h('summary', 'No notification?'), h('ol',
        h('li', 'Open WhatsApp and tap the menu ', h('strong', '⋮'), ' (Settings on an iPhone).'), h('li', 'Tap ', h('strong', 'Linked devices'), ', then ', h('strong', 'Link a device'), '.'),
        h('li', 'Tap ', h('strong', 'Link with phone number instead'), '.'), h('li', 'Type the code.'))),
      failed, h('p.muted', 'The code lasts about two minutes.'),
      h('div.actions', installed.map((name, i) => h('button' + (i ? '' : '.primary'), whatsApps[name], { type: 'button', onclick: () => window.androidApp.openWhatsApp(name) })),
        h('button.quiet', 'Get a new code', { type: 'button', onclick: e => getCode(e.currentTarget, view.phone) })))]
  }
  const phone = h('input', { id: 'phone', type: 'tel', autocomplete: 'tel', placeholder: '+55 11 91234 5678', required: true, value: view.phone })
  return [!state.mobile && backTo({ link: 'qr' }), screen('Link WhatsApp', 'Enter the number of the WhatsApp you want to connect. You get a code to type in WhatsApp.',
    h('form', { onsubmit: e => { e.preventDefault(); getCode(e.submitter, phone.value) } },
      h('label', 'Number with country code', { for: 'phone' }), phone, failed, unofficial(),
      h('div.actions', h('button.primary', 'Get my code'), state.mobile && more('WhatsApp is on another phone', { link: 'qr' }))))]
}

const appList = () => h('section.card', Object.entries(guides).filter(([, g]) => !(g.computer && state.mobile)).map(([name, g]) =>
  opens(name, g.about, logos[name] ? name : 'chat', '#connect', () => {
    Object.assign(view, { app: name, at: 0 })
    if (page() === 'connect') show({}) // the address stays the same, so nothing else would draw it
  })))

const otherLanguage = (kind = '.quiet') => language === 'pt-BR' ? button('English', 'language', { language: 'en' }, '', kind) : button('Português', 'language', { language: 'pt' }, '', kind)

const notNow = () => h('button.quiet', 'Not now', { type: 'button', onclick: () => { localStorage.later = 1; show({}) } })

const setup = {
  password: () => screen('Create a new password', 'Make one up now, just for ChatConnector. It is not your WhatsApp or Google password.',
    h('p', 'You will need it to connect AI apps and to approve messages, so save it somewhere safe.'), passwordForm('Create password', otherLanguage())),
  address: addressStep,
  whatsapp: whatsappStep,
  allow: () => window.androidApp
    ? screen('Let it run in the background', 'Your AI apps can only reach your messages while ChatConnector is running. Android asks you to allow it.',
      h('div.actions', does('Allow', () => window.androidApp.askToRun(), '.primary'), notNow()))
    : screen('Start with the computer', 'Your AI apps can only reach your messages while ChatConnector is running. It can start by itself, so they connect again after every restart.',
      h('div.actions', button('Start by itself', 'autostart', { on: 'true' }, 'ChatConnector will start by itself', '.primary'), notNow())),
  connect: () => screen('Connect your AI app', 'Which one do you use?', appList()),
  done: () => h('section.card.pad', h('h2', 'Ask your AI app'),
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
  if (state.apps.length) return 'done'
  const mayRun = window.androidApp ? window.androidApp.mayRun() : state.settings.autostart
  return mayRun || localStorage.later ? 'connect' : 'allow'
}

const firstSetup = () => step() === 'allow' || !wasSetUp() && !['connect', 'done'].includes(step())

function progress(now) {
  const all = ['password', 'address', 'whatsapp', 'allow', 'connect'], at = all.indexOf(now)
  return h('div.progress', { role: 'img', 'aria-label': `Step ${at + 1} of ${all.length}` }, all.map((_, i) => h('i' + (i <= at ? '.on' : ''))))
}

const linkAgain = () => ask('Link WhatsApp again?', 'You get a new QR code to scan. Saved messages stay on this ' + here() + '. On your phone, under Linked devices, remove the old ChatConnector entry if it is still there.', 'Link again', 'unlink', 'Restarting. The QR code appears in a few seconds…')

const reconnectCard = () => h('section.card.pad', h('h2', 'WhatsApp is disconnected'),
  h('p', 'ChatConnector keeps trying by itself. If your internet works and this stays, reconnect. If that does not help, link again.'),
  state.whatsapp.error && h('p.error', state.whatsapp.error),
  h('div.row', button('Reconnect now', 'reconnect', {}, 'Connected again', '.primary'), does('Link again', linkAgain)))

function home() {
  const now = step(), offline = state.whatsapp.linked && !state.whatsapp.online
  const repair = wasSetUp() && ['address', 'whatsapp'].includes(now)
  const problems = [
    offline && reconnectCard(),
    state.problems.filter(p => !(offline && p.startsWith('WhatsApp is disconnected'))).map(p => p.startsWith('This device cannot open')
      ? h('section.card.pad', h('h2', 'The address does not work'), h('p', p), h('div.row', button('Reconnect now', 'restart', {}, 'Restarting…', '.primary')))
      : h('p.notice.warn', p)),
  ]
  const current = keptStep || h('div', { id: 'step' }, setup[now]())
  if (now !== 'done') return [!repair && progress(now), !firstSetup() && problems, repair && h('p.notice', 'Your messages and settings are safe. Only this step is missing.'),
    now === 'whatsapp' && state.whatsapp.error && h('p.error', { role: 'alert' }, state.whatsapp.error), !(offline && now === 'connect') && current]
  return [
    h('h1', offline ? 'Something needs your attention' : 'Your WhatsApp is connected'),
    h('p.muted', `${state.whatsapp.messages.toLocaleString(language)} messages from ${state.whatsapp.chats} chats, kept on this ${here()}.`),
    line(), problems,
    state.update.available && h('p.notice.warn', `Version ${state.update.latest} is ready. `, h('a', 'Update in Settings', { href: '#settings/about' })),
    state.drafts.length > 0 && [h('p.group-title', 'Waiting for your approval'),
      h('section.card', state.drafts.map(d => item('Message to ' + (d.name || 'an unnamed chat'), 'Not sent yet', link('Review', d.url, '.button.primary'))))],
    !offline && current,
  ]
}

/* ---------- Connect ---------- */

// A drawing of the screen in question. The part to use starts with "*".
function shot(title, ...rows) {
  return h('figure.shot', h('div', { role: 'img', 'aria-label': `${title}: use ${rows.filter(r => r[0] === '*').map(r => r.slice(1)).join(', ')}` },
    h('b', title), rows.map(r => r[0] === '*' ? h('i.here', r.slice(1)) : h('i', r))),
    h('figcaption', { hidden: true }, title))
}

const guideStep = (...parts) => parts // title, text, picture

const loginStep = note => guideStep('Log in to your own server', [
  h('p', 'A page of your ChatConnector opens. Check that the address starts with:'), copy(state.tunnel.url),
  h('p', 'Then enter your ChatConnector password and press ', h('strong', 'Allow'), '.'), note && h('p.muted', note), does('Forgot password?', askPassword)],
  shot('ChatConnector', tr('Password'), '*' + tr('Your ChatConnector password'), '*' + tr('Allow')))
const tryStep = where => guideStep('Try it', [h('p', where), copy('List my latest WhatsApp chats')])

const guides = {
  Claude: { about: 'claude.ai and the Claude apps', steps: url => ['Works on every plan, on the web, desktop and phone. You do this once, on the web or desktop.',
    guideStep('Open Claude’s connectors', [h('p', link('Open claude.ai/customize/connectors', 'https://claude.ai/customize/connectors'))], shot('Connectors', '*Add')),
    guideStep('Add a custom connector', [h('p', 'Press ', h('b', 'Add'), ', then ', h('b', 'Add custom connector'), '.')], shot('Add', 'Browse connectors', '*Add custom connector')),
    guideStep('Paste your address', [h('p', 'Address:'), copy(url), h('p', 'If it asks for a name:'), copy('WhatsApp')], shot('Add custom connector', '*' + url, 'Continue')),
    guideStep('Keep the rest as it is', [h('p', 'Leave the sign-in choice marked “Detected”. Leave client ID and secret empty. Press ', h('b', 'Add'), ', then ', h('b', 'Connect'), '.')], shot('Add custom connector', 'OAuth · Detected', 'Client ID (empty)', '*Add', '*Connect')),
    loginStep(), tryStep('In a new Claude chat, ask:')] },
  ChatGPT: { about: 'Business, Enterprise and Edu plans', steps: url => ['Your ChatGPT plan must allow custom MCP servers. OpenAI’s help page names Business, Enterprise and Edu. Do this on the website, not in the phone app.',
    guideStep('Open ChatGPT’s plugins', [h('p', link('Open chatgpt.com/plugins', 'https://chatgpt.com/plugins')), h('p', 'Press the plus button, then ', h('b', 'Add custom MCP server'), '. If it is missing, your plan or workspace does not allow it.')], shot('Plugins', '*+', '*Add custom MCP server')),
    guideStep('Fill in the form', [h('p', 'Name:'), copy('WhatsApp'), h('p', 'Description:'), copy('Read my WhatsApp and prepare messages for my approval'), h('p', 'MCP server URL:'), copy(url)], shot('Add custom MCP server', '*WhatsApp', '*Read my WhatsApp…', '*' + url)),
    guideStep('Choose OAuth', [h('p', 'Under authentication choose ', h('b', 'OAuth'), ' and leave client ID and secret empty. Accept the warning, then press ', h('b', 'Create as a plugin'), '.')], shot('Authentication', '*OAuth', '*I understand and want to continue', '*Create as a plugin')),
    loginStep(), tryStep('Start a new chat, type @, choose WhatsApp, and ask:')] },
  Gemini: { about: 'The Gemini app and website', steps: url => ['For personal Google accounts in the US, from age 18, with Gemini in English and History on. You add it once, on a computer. Then it also works in the Gemini app on your phone.',
    guideStep('Open Gemini’s connected apps', [h('p', link('Open gemini.google.com/apps', 'https://gemini.google.com/apps')), h('p', 'If the page does not open, press ', h('b', 'Settings'), ' in Gemini, then ', h('b', 'Connected Apps'), '.')], shot('Gemini', '*Settings', '*Connected Apps')),
    guideStep('Add a custom app', [h('p', 'Look for ', h('b', 'Custom apps'), ' and press ', h('b', 'Add a custom app'), '. If it is missing, Google does not offer it for your account yet.')], shot('Connected Apps', 'Custom apps', '*Add a custom app')),
    guideStep('Paste your address', [h('p', 'Address:'), copy(url), h('p', 'Press ', h('b', 'Next'), '. Leave the advanced features empty.')], shot('Add a custom app', '*' + url, '*Next')),
    guideStep('Accept the warning', [h('p', 'If Gemini shows a warning about risks, tick the box and press ', h('b', 'Connect'), '. It may ask a second time after the login.')], shot('Gemini', '*I understand and accept', '*Connect')),
    loginStep('The page says that oauth-redirect.googleusercontent.com wants access. That is Gemini.'), tryStep('In a new Gemini chat, type @, choose ChatConnector, and ask:')] },
  'Gemini CLI': { about: 'In the terminal', computer: true, steps: url => ['',
    guideStep('Add the server', [h('p', 'Paste this into a terminal:'), copy(`gemini mcp add --transport http whatsapp ${url}`)]),
    guideStep('Log in', [h('p', 'Start ', h('code', 'gemini'), ' and type:'), copy('/mcp auth whatsapp')]),
    loginStep(), tryStep('In Gemini CLI, ask:')] },
  'Claude Code': { about: 'In the terminal', computer: true, steps: url => ['',
    guideStep('Add the server', [h('p', 'Paste this into a terminal:'), copy(`claude mcp add --transport http --scope user whatsapp ${url}`)]),
    guideStep('Log in', [h('p', 'Start ', h('code', 'claude'), ', type this, choose whatsapp and then Authenticate:'), copy('/mcp')]),
    loginStep(), tryStep('Ask:')] },
  'Another app': { about: 'Any app that accepts an MCP server', steps: url => ['Any app that accepts a remote MCP server with OAuth can connect.',
    guideStep('Add the server in your app', [h('p', 'Look for “MCP server”, “custom connector” or “remote server”, and paste:'), copy(url), h('p', 'If it asks for a type, choose Streamable HTTP. For sign-in choose OAuth. Leave client ID and secret empty.')], shot(tr('Your app'), '*' + url, '*Streamable HTTP', '*OAuth')),
    guideStep('Allow the app here', [h('p', 'The first attempt is refused, because ChatConnector does not know the app yet. It then appears at the top of this page. Press Allow and connect again.')], shot(tr('Connect'), tr('myapp.example wants to connect'), '*' + tr('Allow'))),
    loginStep(), tryStep('Ask:')] },
}
const copyless = text => h('p', h('code', text))
const appName = host => ({ 'claude.ai': 'Claude', 'claude.com': 'Claude', 'chatgpt.com': 'ChatGPT', 'oauth-redirect.googleusercontent.com': 'Gemini', localhost: 'An app on a computer', '127.0.0.1': 'An app on a computer' })[host] || host || 'Unknown app'

function guide(url) {
  const [note, ...steps] = guides[view.app].steps(url), [title, text, picture] = steps[view.at], last = view.at === steps.length - 1
  return [backTo(view.at ? { at: view.at - 1 } : { app: null }),
    h('p.muted', `${view.app}: step ${view.at + 1} of ${steps.length}`),
    screen(title, '', view.at === 0 && note && h('p.muted', note), text, picture,
      h('div.actions', last ? does('Done', () => { view.app = null; location.hash = 'home' }, '.primary') : h('button.primary', 'Next', { type: 'button', onclick: () => show({ at: view.at + 1 }) })))]
}

function connect() {
  const url = state.tunnel.url && state.tunnel.url + '/mcp'
  const refused = state.blocked.length > 0 && h('section.card.pad', h('h2', 'An app was refused'), h('p', 'Allow it only if you tried to connect it yourself, just now. It still needs your password.'),
    state.blocked.map(uri => h('div', copyless(uri), h('div.row', button('Allow', 'allow-callback', { uri }, 'Allowed. Connect again from the app.', '.primary'), button('Dismiss', 'disallow-callback', { uri })))))
  if (url && view.app) return [refused, ...guide(url)]
  return [
    h('h1', 'Connect an AI app'), refused,
    url ? [h('p.muted', 'Choose your app. The guide shows one step at a time.'), appList()]
      : h('section.card.pad', h('p', 'Finish the setup first.'), h('a.button.primary', 'Continue the setup', { href: '#home' })),
    state.apps.length > 0 && [h('p.group-title', 'Connected apps'),
      h('section.card', state.apps.map(a => item(appName(a.host), state.settings.approval ? 'Reads messages and prepares drafts' : 'Reads and sends messages', button('Disconnect', 'disconnect-app', { client: a.client }, 'Disconnected', '.danger'))))],
  ]
}

/* ---------- Settings ---------- */

// One line in a card: what it is on the left, one thing to do on the right.
const item = (title, text, ...control) => h('div.item', h('div', h('strong', title), text && h('span', text)), control.length > 0 && h('div.row', control))
const does = (label, onclick, kind = '') => h('button' + kind, label, { type: 'button', onclick })
// A line that opens another page.
const opens = (title, text, pic, href, onclick) => h('a.item.opens', { href, onclick }, icon(pic), h('div', h('strong', title), text && h('span', text)), icon('next'))
const toggle = (title, text, on, onchange) => h('label.item', h('div', h('strong', title), text && h('span', text)), h('input.switch', { type: 'checkbox', role: 'switch', 'aria-label': title, checked: on, onchange }))
const setSwitch = (path, said) => async e => {
  const on = e.target.checked
  try { await api(path, { on: String(on) }); if (said) say(on ? said : 'Turned off') } catch (err) { say(err.message) }
  refresh()
}
const day = date => new Date(date).toLocaleDateString(language, { dateStyle: 'long' })

const size = bytes => bytes < 1e9 ? Math.ceil(bytes / 1e6) + ' MB' : (bytes / 1e9).toLocaleString(language, { maximumFractionDigits: 1 }) + ' GB'

function voiceNote() {
  const v = state.voice
  if (!v.on) return 'Off: ChatGPT and Gemini get the sound. Claude and other apps need this, a download of 190 MB, once'
  return v.error || (v.ready ? 'Turned into text on this ' + here() + ', for Claude and other apps that cannot listen' : `Downloading: ${v.percent}%`)
}

// Each part of the settings: its name, icon, a short summary, and its lines.
const sections = {
  messages: ['Messages and login', 'lock', () => state.settings.approval ? 'You approve every message' : 'AI apps send without asking', () => [
    toggle('Approve every message', state.settings.approval ? 'Nothing is sent until you approve it' : 'Off: AI apps send without asking you', state.settings.approval, e => {
      if (e.target.checked) return setSwitch('approval', 'You approve every message again')(e)
      e.target.checked = true // stays on until confirmed
      confirmFirst(() => ask('Send without asking you?', 'Your AI apps will send WhatsApp messages at once, in your name. A message someone sends you could trick the AI into sending something you did not want. Messages with a link or number copied from a different chat still wait for you.', 'Turn approval off', 'approval', 'Approval is off', { on: 'false' }))
    }),
    toggle('Turn voice messages into text', voiceNote(), state.voice.on, setSwitch('voice')),
    state.whatsapp.messages > 0 && item('Saved messages', `${state.whatsapp.messages.toLocaleString(language)} messages and ${state.whatsapp.files.toLocaleString(language)} files (${size(state.whatsapp.file_bytes)})`,
      does('Delete', () => confirmFirst(() => ask('Delete all saved messages?', 'All messages and files saved on this ' + here() + ' are deleted. Your WhatsApp on the phone keeps everything. Your address, password and connected AI apps stay. AI apps can write to a person again after you have written to them yourself.', 'Delete all', 'delete-messages', 'Saved messages deleted')), '.danger')),
    state.password ? item('Password', '', does('Change', askPassword)) : item('Password', 'Not set yet', h('a.button', 'Set it up', { href: '#home' })),
    item('Passkeys', 'Log in with fingerprint, face or device PIN', state.tunnel.url && link('Add', state.tunnel.url + '/passkeys', '.button')),
    state.passkeys.map(k => item(k.name, 'Passkey added ' + day(k.added),
      does('Remove', () => confirmFirst(() => ask('Remove this passkey?', 'That device can then only log in with the password.', 'Remove', 'remove-passkey', 'Removed', { id: k.id })), '.danger')))]],
  address: ['Address', 'globe', () => state.tunnel.provider === 'ngrok' ? 'ngrok' : 'Tailscale', () => {
    const t = state.tunnel, url = t.url && t.url + '/mcp'
    return [
      item('Your address', url || 'Not set up yet', url && does('Copy', async () => { await navigator.clipboard.writeText(url); say('Address copied') })),
      item('Service', t.provider === 'ngrok' ? 'ngrok' : 'Tailscale', h('a.button', 'Change', { href: '#service', onclick: () => { view.service = 'choose' } })),
      t.expires && item('Tailscale sign-in', `Valid until ${day(t.expires)}. You are warned two weeks before`,
        t.login_url ? link('Open sign-in page', t.login_url, '.button.primary') : button('Renew', 'renew', {}, 'Preparing the sign-in page…')),
      (state.settings.callbacks || []).map(uri => item('Extra app you allowed', uri, button('Remove', 'disallow-callback', { uri }, 'Removed', '.danger')))]
  }],
  whatsapp: ['WhatsApp', 'phone', () => state.whatsapp.online ? 'Connected' : state.whatsapp.linked ? 'Disconnected' : 'Not linked', () => state.whatsapp.linked
    ? item('Linked phone', state.whatsapp.online ? 'Connected' : 'Disconnected', !state.whatsapp.online && button('Reconnect now', 'reconnect', {}, 'Connected again', '.primary'), does('Unlink', () => ask('Unlink WhatsApp?', 'New messages stop arriving until you link it again. Saved messages stay on this ' + here() + '.', 'Unlink', 'unlink', 'Unlinked. Restarting…'), '.danger'))
    : item('Linked phone', 'None', h('a.button', 'Link it', { href: '#home' }))],
  running: ['Start and notifications', 'bell', () => state.settings.notifications ? 'Notifications are on' : 'Notifications are off', () => {
    const s = state.settings
    return [
      toggle('Start with the ' + here(), s.autostart_note || 'So your AI apps can always reach it', s.autostart, setSwitch('autostart', 'ChatConnector will start by itself')),
      window.androidApp?.mayRun?.() === false && item('Run in the background', 'Android may stop it now', does('Allow', () => window.androidApp.askToRun(), '.primary')),
      toggle('Notifications', 'When WhatsApp disconnects or something needs you', s.notifications, setSwitch('notifications')),
      s.notifications && item('Test notification', '', button('Send', 'test-notification', {}, 'Sent')),
      (!state.mobile || s.alerts) && item('Alerts on your phone', s.alerts ? 'On' : 'Off', s.alerts && button('Turn off', 'alerts', { url: '' }, 'Alerts are off'), does(s.alerts ? 'Show address' : 'Set up', askAlerts))]
  }],
  about: ['About', 'info', () => state.update.available ? `Version ${state.update.latest} is ready` : 'Version ' + state.version, () => {
    const u = state.update
    return [
      item('Version ' + state.version, u.error || (u.available ? `Version ${u.latest} is ready` : u.latest ? 'Up to date' : state.version === 'dev' ? 'Test build, without updates' : 'Not checked yet'),
        state.version !== 'dev' && (u.available && state.mobile ? link('Download', u.download, '.button.primary') : u.available ? button('Update now', 'install-update', {}, 'Updated. Restarting…', '.primary') : button('Check', 'check-update', {}, 'Checked'))),
      item('Language', language === 'pt-BR' ? 'Português' : 'English', otherLanguage('')),
      state.mobile && opens('Log', 'For finding a problem', 'log', '#log'),
      item('Report a problem', 'So that it can be fixed', does('Report', askReport)),
      item('License', 'Free software under the GNU GPL 3, without warranty', link('Licenses', 'licenses.txt', '.button'), link('Source code', 'https://github.com/Julien-Mutton/chatconnector', '.button')),
      item('Restart', 'Takes a few seconds', button('Restart', 'restart', {}, 'Restarting…'))]
  }],
}

const backLink = href => h('a.back', icon('back'), { href, 'aria-label': 'Back' })

function settings() {
  const native = 'androidApp' in window, open = sections[location.hash.split('/')[1]]
  if (native && open) return [backLink('#settings'), h('h1', open[0]), h('section.card', open[3]())]
  const power = h('section.card', item('ChatConnector is on', 'It keeps running in the background until you turn it off',
    does('Turn off', () => ask('Turn off ChatConnector?', 'Your AI apps lose access until you open it again.', 'Turn off', 'quit', 'ChatConnector is off'), '.danger')))
  return [h('h1', 'Settings'), power, native ? h('section.card', Object.entries(sections).map(([id, [name, pic, now]]) => opens(name, now(), pic, '#settings/' + id)))
    : Object.values(sections).map(([name, , , lines]) => [h('p.group-title', name), h('section.card', lines())])]
}

const service = () => [view.service !== 'ngrok' && backLink('#settings/address'), view.service === 'ngrok' ? ngrokScreens() : chooseService()]

/* ---------- Log ---------- */

let errorsOnly = true

function log() {
  const out = h('pre.logs', { tabindex: 0, 'aria-label': 'Log' }, 'Loading…')
  let text = ''
  const show = () => {
    const lines = text.split('\n').filter(l => !errorsOnly || /level=(ERROR|WARN)/.test(l))
    out.replaceChildren(...lines.map(l => h('div.' + (l.match(/level=(\w+)/)?.[1] || 'INFO'), l)))
    if (!lines.length) out.textContent = tr('No problems so far.')
    out.scrollTop = out.scrollHeight
  }
  const load = async () => {
    try { text = (await api('log')).text; show() } catch (err) { out.textContent = err.message }
  }
  load()
  return [
    state.mobile && backLink('#settings/about'), h('h1', 'Log'), h('p.muted', 'It can contain phone numbers, so read it before you share it.'),
    h('section.card',
      h('div.item', h('label.check', h('input.switch', { type: 'checkbox', role: 'switch', checked: errorsOnly, onchange: e => { errorsOnly = e.target.checked; show() } }), 'Only problems'),
        h('div.row', does('Reload', load), does('Copy', async () => { await navigator.clipboard.writeText(out.innerText); say('Copied') }), does('Report a problem', askReport))),
      out),
  ]
}

/* ---------- Frame ---------- */

const pages = { home, connect, settings, log, service }
// The language of the phone or computer, until the owner chooses one.
const first = await api('state').catch(() => null)
const language = (first?.settings.language || navigator.language).startsWith('pt') ? 'pt-BR' : 'en'
if (language === 'pt-BR') await usePortuguese()
const offlineNote = document.getElementById('offline')
offlineNote.textContent = tr(offlineNote.textContent)

const badge = h('span.badge', { hidden: true })
document.querySelector('nav').append(...['home', 'connect', 'settings', !('androidApp' in window) && 'log'].filter(Boolean).map(name => h('a', icon(name), name[0].toUpperCase() + name.slice(1), name === 'connect' && badge, { href: '#' + name })))
const page = () => {
  const name = location.hash.slice(1).split('/')[0]
  return pages[name] ? name : 'home'
}

// What each page depends on. It is redrawn only when that changes, so typing is never interrupted.
const depends = {
  home: () => [step(), firstSetup(), state.whatsapp, state.tunnel, state.apps, state.problems, state.drafts, state.update, state.password, state.settings.approval, state.settings.autostart],
  connect: () => [state.tunnel.url, state.apps, state.blocked, state.settings.approval],
  settings: () => [state.settings, state.tunnel, state.update, state.whatsapp, state.voice, state.confirmed, state.password, state.passkeys],
  log: () => [],
  service: () => [],
}

function draw(force) {
  const name = page()
  const key = name + JSON.stringify(depends[name]())
  if (!force && key === drawn) return
  const samePage = drawn?.startsWith(name + '[')
  // Only the numbers around the current setup step changed: keep the step itself, with what was typed.
  keptStep = samePage && name === 'home' && !force && step() === main.dataset.step && (step() !== 'address' || view.service === 'ngrok') && document.getElementById('step')
  const focused = document.activeElement
  drawn = key
  main.replaceChildren(...pages[name]().flat(Infinity).filter(Boolean))
  if (keptStep && focused.isConnected) focused.focus()
  main.dataset.step = step()
  document.documentElement.classList.toggle('setup', name === 'home' && firstSetup())
  document.querySelectorAll('nav a').forEach(a => a.hash === '#' + (['log', 'service'].includes(name) && !document.querySelector(`nav a[href='#${name}']`) ? 'settings' : name) ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current'))
}

// The Android app fades every page in.
function arrive() {
  main.focus()
  scrollTo(0, 0)
  main.getAnimations().forEach(a => { a.cancel(); a.play() })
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
    if (!fresh.settings.language) await api('language', { language: language.slice(0, 2) })
    else if (fresh.settings.language !== language.slice(0, 2)) return location.reload()
    state = fresh
    followTailscale(state.tunnel.state)
    document.getElementById('offline').hidden = true
    badge.hidden = !state.blocked.length
    badge.textContent = state.blocked.length
    const now = step()
    const status = document.getElementById('status')
    const broken = state.problems.length > 0 || (wasSetUp() && now !== 'done' && now !== 'connect') || (state.whatsapp.linked && !state.whatsapp.online) || state.tunnel.state === 'error'
    status.className = 'dot ' + (broken ? 'broken' : now === 'done' || now === 'connect' ? 'ok' : '')
    status.textContent = tr(broken ? 'Needs attention' : now === 'done' || now === 'connect' ? 'Running' : 'Setup not finished')
    draw()
  } catch (err) {
    document.getElementById('offline').hidden = false
  }
}

addEventListener('hashchange', () => {
  if (!state) return
  draw(true)
  arrive()
})
await refresh()
if (location.hash === '#password' && state) { // opened from “Forgot password?” on the login page
  location.hash = 'settings/messages'
  askPassword()
}
setInterval(() => { if (!document.hidden || (window.androidApp && asked)) refresh() }, 2000)
document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh() })
