import { focusRing } from '@/components/ui/focus'

export function DnsGuide({ domain, hostname, direct }: { domain: string; hostname: string; direct: boolean }) {
  const commands = [`dig +short TXT ${domain}`, `dig +short TXT roost._domainkey.${domain}`, `dig +short TXT _dmarc.${domain}`,
    ...(direct ? [`dig +short A ${hostname}`, 'dig +short -x SERVER_IP'] : [])]
  return (
    <div className="flex flex-col gap-3 text-xs text-slate-600">
      <Topic title="How to add a record">
        <ol className="list-decimal space-y-1 pl-4">
          <li>Open the DNS zone of <code>{domain}</code> where the domain is managed: the registrar, or the service its name servers point to.</li>
          <li>Create a record of type TXT. In the name field enter the short name shown on this page; <code>@</code> means the domain itself. Some providers want the full name instead.</li>
          <li>Paste the value and save. Leave the TTL on automatic, or 3600.</li>
          <li>Wait, then press "Check now". It usually takes minutes, at most a day or two.</li>
        </ol>
      </Topic>
      {direct ? (
        <Topic title="Also needed for direct delivery">
          <dl className="space-y-2">
            <div>
              <dt className="font-medium text-slate-900">A record</dt>
              <dd><code>{hostname}</code> must point to the public IP address of the server. If the server sends over IPv6, add an AAAA record and <code>ip6:</code> in SPF. With Cloudflare, set the record to "DNS only".</dd>
            </div>
            <div>
              <dt className="font-medium text-slate-900">Reverse DNS (PTR)</dt>
              <dd>The public IP address must resolve to <code>{hostname}</code>. You set it at the provider of the server, not in the zone of the domain.</dd>
            </div>
          </dl>
        </Topic>
      ) : (
        <Topic title="Records of the relay provider">
          <p>Verify <code>{domain}</code> in the account of the provider and add the records it shows, often its own DKIM and an SPF <code>include:</code>. Merge that include into your single SPF record. A DKIM record of the provider has another name, so it stays beside the one listed here.</p>
        </Topic>
      )}
      <Topic title="Common mistakes">
        <ul className="list-disc space-y-1 pl-4">
          <li>The domain written twice, as <code>_dmarc.{domain}.{domain}</code>: enter only the short name.</li>
          <li>Two SPF records: receivers treat it as an error.</li>
          <li>A DKIM value cut or with added characters.</li>
          <li>Changing the MX records: not needed to send. Keep the ones you have, they receive your mail.</li>
        </ul>
      </Topic>
      <Topic title="Verify by hand">
        <p>"Check now" verifies that one SPF and one DMARC record exist and that DKIM matches the key. It does not verify that SPF allows this server. To read the published values:</p>
        <ul className="mt-2 flex flex-col gap-1">
          {commands.map(c => <li key={c}><code className="block rounded bg-slate-50 p-2 break-all select-all">{c}</code></li>)}
        </ul>
      </Topic>
    </div>
  )
}

function Topic({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <details className="border-t border-slate-100 pt-3">
      <summary className={`cursor-pointer rounded text-sm font-medium text-slate-900 ${focusRing}`}>{title}</summary>
      <div className="mt-2">{children}</div>
    </details>
  )
}
