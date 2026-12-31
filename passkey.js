// Runs on the public login pages. The server checks every answer; nothing here decides anything.
const bytes = text => Uint8Array.from(atob(text.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0))
const text = buffer => btoa(String.fromCharCode(...new Uint8Array(buffer))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
const button = document.getElementById('passkey-button')
const error = document.getElementById('passkey-error')

async function ask(path, body) {
  const res = await fetch(path, { method: 'POST', body: new URLSearchParams(body) })
  const out = await res.json()
  if (!res.ok) throw new Error(out.error)
  return out
}

function answer(credential, fields) {
  const response = {}
  for (const name of fields) if (credential.response[name]) response[name] = text(credential.response[name])
  return JSON.stringify({ id: credential.id, rawId: text(credential.rawId), type: credential.type, response })
}

async function login(form) {
  const { publicKey } = await ask('/passkey/login', {})
  publicKey.challenge = bytes(publicKey.challenge)
  const used = await navigator.credentials.get({ publicKey })
  form.elements.passkey.value = answer(used, ['clientDataJSON', 'authenticatorData', 'signature', 'userHandle'])
  form.submit()
}

async function create(form) {
  if (!form.reportValidity()) return
  const { publicKey } = await ask('/passkeys/begin', { password: form.elements.password.value })
  publicKey.challenge = bytes(publicKey.challenge)
  publicKey.user.id = bytes(publicKey.user.id)
  for (const known of publicKey.excludeCredentials || []) known.id = bytes(known.id)
  const made = await navigator.credentials.create({ publicKey })
  const device = navigator.userAgentData?.platform || /iPhone|iPad|Android|Mac|Windows|Linux/.exec(navigator.userAgent)?.[0] || 'Device'
  await ask('/passkeys/finish', { name: device, passkey: answer(made, ['clientDataJSON', 'attestationObject']) })
  form.replaceChildren(Object.assign(document.createElement('p'), { textContent: 'Done. Next time, choose “Use a passkey” instead of typing the password. You can close this page.' }))
}

if (!window.PublicKeyCredential) {
  button.disabled = true
  error.textContent = 'This browser does not support passkeys.'
  error.hidden = false
}
const run = async () => {
  button.disabled = true
  error.hidden = true
  try {
    await (button.dataset.does === 'create' ? create : login)(button.form)
  } catch (err) {
    error.textContent = { NotAllowedError: 'Cancelled, or no passkey for this site on this device.', InvalidStateError: 'This device already has a passkey.' }[err.name] || err.message
    error.hidden = false
  }
  button.disabled = false
}
button.addEventListener('click', run)
if (button.dataset.does === 'create') button.form.addEventListener('submit', e => { e.preventDefault(); run() })
