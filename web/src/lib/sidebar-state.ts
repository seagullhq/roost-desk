const KEY = 'roost-desk.sidebar.collapsed'

// localStorage può essere bloccato (modalità privata, policy): in quel caso lo stato non si salva
// senza preferenza salvata: rail sotto 1280px (il contenuto resta leggibile), piena altrimenti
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
    // ignorato: lo stato resta solo in memoria
  }
}
