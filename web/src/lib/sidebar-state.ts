const KEY = 'roost-desk.sidebar.collapsed'

// localStorage may be blocked (private mode, policy): in that case the state is not saved
// no saved preference: rail below 1280px (content stays readable), full otherwise
export function readCollapsed(): boolean {
  try {
    const saved = localStorage.getItem(KEY)
    if (saved === null) return window.innerWidth < 1280
    return saved === '1'
  } catch {
    return window.innerWidth < 1280
  }
}

export function writeCollapsed(value: boolean) {
  try {
    localStorage.setItem(KEY, value ? '1' : '0')
  } catch {
    // ignored: state stays in memory only
  }
}
