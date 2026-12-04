// sets the theme before the first paint; the CSP forbids inline scripts, so it is a file
try {
  var t = localStorage.getItem('roost-theme')
  if (t === 'dark' || ((t !== 'light') && matchMedia('(prefers-color-scheme: dark)').matches)) document.documentElement.classList.add('dark')
} catch (e) {}
