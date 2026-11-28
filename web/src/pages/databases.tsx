import { ResourceList } from '../components/resources/resource-list'

export default function Databases() {
  return <ResourceList include={r => r.kind !== 'app'} />
}
