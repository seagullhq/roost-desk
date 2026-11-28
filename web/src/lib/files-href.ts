export const filesHref = (path: string) => (path ? `/files?path=${encodeURIComponent(path)}` : '/files')
