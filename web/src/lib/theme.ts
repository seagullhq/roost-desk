// light, dark, or what the system uses; the choice stays in this browser
export const themes = ['system', 'light', 'dark'] as const
export type Theme = (typeof themes)[number]

const key = 'roost-theme'
const systemDark = () => window.matchMedia?.('(prefers-color-scheme: dark)')

export function readTheme(): Theme {
  try {
    const saved = localStorage.getItem(key)
    return themes.find(t => t === saved) ?? 'system'
  } catch {
    // storage can be blocked by the browser
    return 'system'
  }
}

function apply(theme: Theme) {
  const dark = theme === 'dark' || (theme === 'system' && !!systemDark()?.matches)
  document.documentElement.classList.toggle('dark', dark)
}

export function saveTheme(theme: Theme) {
  try {
    localStorage.setItem(key, theme)
  } catch {
    // kept until the page is closed
  }
  apply(theme)
}

export function initTheme() {
  apply(readTheme())
  systemDark()?.addEventListener('change', () => apply(readTheme()))
}
