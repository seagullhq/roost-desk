// single-key shortcuts (e.g. Ctrl+B) must not steal the letter from text fields
export function isEditable(target: EventTarget | null) {
  return target instanceof HTMLElement && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
}
