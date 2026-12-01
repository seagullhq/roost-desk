import { useState } from 'react'

// state of a dialog that changes the server: it stays open with the error on failure
export function useAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const reset = () => { setBusy(false); setError('') }
  const run = (request: Promise<unknown>, done: () => void) => {
    setBusy(true)
    setError('')
    request.then(
      () => { reset(); done() },
      (e: Error) => { setError(e.message); setBusy(false) },
    )
  }
  return { busy, error, run, reset }
}
