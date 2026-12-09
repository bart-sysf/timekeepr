// Runs synchronously in <head>, before the stylesheet, so the first paint
// already uses the chosen theme. Plain script: no imports, no modern syntax.
(function () {
  var choice = 'system'
  try {
    var stored = window.localStorage.getItem('timekeepr.theme')
    if (stored === 'light' || stored === 'dark') choice = stored
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  } catch (e) {
    // Storage can be blocked; fall back to the system theme.
  }
  var dark = choice === 'dark'
  if (choice === 'system') {
    dark = !!(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches)
  }
  var theme = dark ? 'dark' : 'light'
  var root = document.documentElement
  root.setAttribute('data-theme', theme)
  root.style.colorScheme = theme
})()
