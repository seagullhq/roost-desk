import { createContext, useContext } from 'react'
import type { DomainStatus } from '@/features/domains/api'

// domains (lowercase) served with a valid certificate; empty when unknown
export const CertifiedContext = createContext<ReadonlySet<string>>(new Set())

export const certifiedDomains = (status: DomainStatus[] | null): ReadonlySet<string> =>
  new Set((Array.isArray(status) ? status : []).filter(s => s.state === 'active' || s.state === 'expiring').map(s => s.domain.toLowerCase()))

// HTTPS only with a certificate: otherwise HTTP, which the web server redirects when it can
export function useDomainHref() {
  const certified = useContext(CertifiedContext)
  return (domain: string) => `${certified.has(domain.toLowerCase()) ? 'https' : 'http'}://${domain}`
}
