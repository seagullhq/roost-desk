import { ResourceList } from '@/features/services/resource-list'

export default function Databases() {
  return <ResourceList include={r => r.kind !== 'app'} />
}
