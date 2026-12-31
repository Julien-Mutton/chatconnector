// Points the main button at the file for the visitor's system. Android's name also contains "Linux".
const agent = navigator.userAgent
const system = /android/i.test(agent) ? 'android' : /windows/i.test(agent) ? 'windows' : /iphone|ipad/i.test(agent) ? '' : /mac os/i.test(agent) ? 'mac' : /ubuntu/i.test(agent) ? 'ubuntu' : /linux/i.test(agent) ? 'linux' : ''
const row = system && document.querySelector(`[data-system=${system}]`)
if (row) {
  const main = document.getElementById('main-download')
  main.href = row.querySelector('.button').href
  main.textContent = main.dataset.for + row.querySelector('h3').textContent.split(' ')[0]
  row.parentNode.prepend(row)
}
