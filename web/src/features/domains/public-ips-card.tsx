import { useState, type FormEvent } from 'react'
import { Button } from '@/components/ui/button'
import { Card, Status, type Message } from '@/components/ui/card'
import { TextField } from '@/components/ui/field'
import { request } from './api'

// behind NAT the server doesn't see its public addresses: the DNS check needs them from here
export function PublicIpsCard({ saved, onSaved }: { saved: string[]; onSaved: () => void }) {
  const [value, setValue] = useState(saved.join(', '))
  const [message, setMessage] = useState<Message>(null)
  const [busy, setBusy] = useState(false)

  const save = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setMessage(null)
    try {
      await request('PUT', '/api/settings/public-ips', { ips: value.split(/[\s,]+/).filter(Boolean) })
      setMessage({ ok: true, text: 'Addresses saved.' })
      onSaved()
    } catch (e) {
      setMessage({ ok: false, text: (e as Error).message })
    }
    setBusy(false)
  }

  return (
    <Card title="Public IP addresses" description="Needed only if the server is behind NAT and doesn't see its public address. The DNS check compares each domain with these and with the addresses of the server.">
      <form onSubmit={save} noValidate className="flex max-w-md flex-col items-start gap-3">
        <div className="w-full">
          <TextField label="Public IP addresses" hint="IPv4 or IPv6, separated by spaces or commas. Leave empty if not needed." value={value}
            autoCapitalize="none" onChange={e => setValue(e.target.value)} />
        </div>
        <Button type="submit" size="md" variant="primary" disabled={busy}>Save addresses</Button>
      </form>
      <Status message={message} />
    </Card>
  )
}
