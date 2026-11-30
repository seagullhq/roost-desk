import type { ReactNode } from 'react'
import { Link } from 'wouter'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { focusRing } from '@/components/ui/focus'

const link = `rounded font-medium text-indigo-700 underline ${focusRing}`

export function PostfixSteps({ installed, saved }: { installed: boolean; saved: boolean }) {
  const steps: { title: string; text: ReactNode; done?: boolean }[] = [
    { title: 'Install Postfix', done: installed, text: <>From <Link href="/settings/software" className={link}>Server Settings, Software</Link>. OpenDKIM, which signs the messages, is installed with it.</> },
    { title: 'Save the settings', done: saved, text: 'Enter domain and sender, then choose relay or direct delivery. The panel configures Postfix and creates the DKIM key.' },
    { title: 'Create the DNS records', text: 'SPF, DKIM and DMARC are listed in the DNS part of the form. The DKIM value appears after saving. Then press "Check now".' },
    { title: 'Send a test message', text: 'If it does not arrive, look at the spam folder and then at the queue.' },
  ]
  return (
    <Card title="How to set up Postfix" description="Postfix runs on this server. Here it only sends: it receives no mail.">
      <ol className="flex flex-col gap-3">
        {steps.map((s, i) => (
          <li key={s.title} className="flex gap-3">
            <span aria-hidden="true" className="flex size-6 shrink-0 items-center justify-center rounded-full bg-slate-100 text-xs font-semibold text-slate-700">{i + 1}</span>
            <div className="min-w-0">
              <p className="flex flex-wrap items-center gap-2 text-sm font-medium text-slate-900">{s.title}{s.done && <Badge tone="success">Done</Badge>}</p>
              <p className="text-xs text-slate-600">{s.text}</p>
            </div>
          </li>
        ))}
      </ol>
      <Topic title="Relay or direct delivery?">
        <dl className="grid gap-3 sm:grid-cols-2">
          <div>
            <dt className="font-medium text-slate-900">Through a relay</dt>
            <dd>Postfix hands the messages to a mail provider, which delivers them. It needs an account there. It works also where port 25 is blocked, and messages reach the inbox more easily.</dd>
          </div>
          <div>
            <dt className="font-medium text-slate-900">Direct</dt>
            <dd>Postfix delivers to the recipients itself. It needs no account, but outgoing port 25 must be open, the public IP address needs a reverse DNS name equal to the server name, and it must not be on block lists. Home connections rarely qualify.</dd>
          </div>
        </dl>
      </Topic>
      <Topic title="What saving changes on the server">
        <p>It sets values in <code>/etc/postfix/main.cf</code> and rewrites <code>/etc/opendkim.conf</code>; the first original is kept as <code>/etc/opendkim.conf.roost-desk-backup</code>. Both services are restarted. Postfix accepts mail only from this server, and from the services if you allow it.</p>
      </Topic>
    </Card>
  )
}

const problems = [
  ['Connection timed out', 'The port is blocked or the host is wrong. With direct delivery ask your provider to open port 25, or use a relay.'],
  ['authentication failed', 'Wrong relay user or password. Some providers want an API key or an app password.'],
  ['Sender address rejected', 'The relay does not accept the sender: verify the domain in the account of the provider.'],
  ['Rejected as spam, or found in the spam folder', 'Check the DNS records. With direct delivery check also the reverse DNS name and the block lists.'],
  ['4.7.1 Service unavailable', 'Signing failed, usually because OpenDKIM is not running. Check its state.'],
]

const commands = [
  ['journalctl -u "postfix*" -u opendkim -n 100', 'Last lines of the log'],
  ['postqueue -p', 'Show the queue'],
  ['postqueue -f', 'Try again now to deliver the queue'],
  ['systemctl status postfix opendkim', 'State of the services'],
]

export function PostfixTroubleshooting() {
  return (
    <Card title="When a message does not arrive" description="Find the reason in the queue or in the log, then compare it.">
      <dl className="divide-y divide-slate-100 text-xs">
        {problems.map(([problem, fix]) => (
          <div key={problem} className="grid gap-1 py-2 md:grid-cols-[14rem_1fr] md:gap-4">
            <dt className="font-medium break-words text-slate-900">{problem}</dt>
            <dd className="text-slate-600">{fix}</dd>
          </div>
        ))}
      </dl>
      <Topic title="Commands for the terminal">
        <p>Run them on the server, for example from the <Link href="/terminal" className={link}>Terminal</Link> page.</p>
        <ul className="mt-2 flex flex-col gap-2">
          {commands.map(([command, what]) => (
            <li key={command}><code className="block rounded bg-slate-50 p-2 break-all select-all">{command}</code>{what}</li>
          ))}
        </ul>
      </Topic>
    </Card>
  )
}

function Topic({ title, children }: { title: string; children: ReactNode }) {
  return (
    <details className="border-t border-slate-100 pt-3 text-xs text-slate-600">
      <summary className={`cursor-pointer rounded text-sm font-medium text-slate-900 ${focusRing}`}>{title}</summary>
      <div className="mt-2">{children}</div>
    </details>
  )
}
