// le scorciatoie a singolo tasto (es. Ctrl+B) non devono rubare la lettera ai campi di testo
export function isEditable(target: EventTarget | null) {
  return target instanceof HTMLElement && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
}
