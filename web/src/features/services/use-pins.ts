import { useEffect, useState } from 'react'

type Pinnable = { id: string | number; pinned?: number }

// Shows a pin at once, before the server confirms: the requested value covers
// the polled one until they agree, so an older answer can't make the icon flicker.
export function usePins<T extends Pinnable>(server: T[], data: unknown, save: (item: T, on: boolean) => Promise<unknown>, failed: (item: T, e: Error) => void) {
  const [wanted, setWanted] = useState<Record<string, boolean>>({})
  const drop = (id: T['id']) => setWanted(w => Object.fromEntries(Object.entries(w).filter(([k]) => k !== String(id))))

  useEffect(() => {
    for (const item of server) if (wanted[item.id] === Boolean(item.pinned)) drop(item.id)
  }, [data])

  // a new pin goes last, as on the server
  const items = server.map(item => (item.id in wanted
    ? { ...item, pinned: wanted[item.id] ? item.pinned || Number.MAX_SAFE_INTEGER : 0 }
    : item))

  const pin = (item: T, on: boolean) => {
    if (item.id in wanted) return // still saving
    setWanted(w => ({ ...w, [item.id]: on }))
    save(item, on).catch((e: Error) => {
      drop(item.id)
      failed(item, e)
    })
  }
  return { items, pin }
}
