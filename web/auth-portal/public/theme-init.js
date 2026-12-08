// Appearance before first paint: system by default, remembered choice wins.
// Kept as a same-origin file so the page works under a `script-src 'self'` CSP.
;(function () {
  try {
    var mode = localStorage.getItem('iam.theme') || 'system'
    var dark = mode === 'dark' || (mode === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches)
    var root = document.documentElement
    root.dataset.theme = dark ? 'dark' : 'light'
    root.classList.toggle('dark', dark)
    root.style.colorScheme = dark ? 'dark' : 'light'
  } catch (e) {
    /* localStorage unavailable */
  }
})()
