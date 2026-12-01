import type { Resource } from '@/types/resource'

// services whose volumes can hold files to work on: database templates have only
// their data, images and static folders have no volume of the panel
export const hasFiles = (r: Resource) => r.kind === 'app' && r.sourceType !== 'static' && r.sourceType !== 'image'
export const serviceFilesHref = (r: Resource) => `/files?service=${encodeURIComponent(r.id)}`
