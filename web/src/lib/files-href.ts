export const filesHref = (path: string) => (path ? `/files?path=${encodeURIComponent(path)}` : '/files')
export const editorHref = (path: string) => `/files/edit?path=${encodeURIComponent(path)}`
