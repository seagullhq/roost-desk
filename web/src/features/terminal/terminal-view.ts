import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'

// shows the shell of a ticket in the element; returns the function that closes it
export function attach(element: HTMLElement, ticket: string, onClose: (reason: string) => void) {
  const term = new Terminal({ cursorBlink: true, fontSize: 13, scrollback: 5000 })
  const fit = new FitAddon()
  term.loadAddon(fit)
  term.open(element)
  fit.fit()

  const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
  const socket = new WebSocket(`${scheme}://${location.host}/api/terminal/${encodeURIComponent(ticket)}`)
  socket.binaryType = 'arraybuffer'
  const encoder = new TextEncoder()
  const send = (data: string | Uint8Array<ArrayBuffer>) => {
    if (socket.readyState === WebSocket.OPEN) socket.send(data)
  }
  // text: the size of the window; binary: the input
  const resize = () => send(JSON.stringify({ cols: term.cols, rows: term.rows }))

  term.onData(data => send(encoder.encode(data)))
  term.onResize(resize)
  socket.onopen = () => {
    resize()
    term.focus()
  }
  socket.onmessage = e => term.write(new Uint8Array(e.data as ArrayBuffer))
  socket.onclose = e => onClose(e.reason || 'the connection was lost')

  const observer = new ResizeObserver(() => fit.fit())
  observer.observe(element)

  return () => {
    observer.disconnect()
    socket.onclose = null
    socket.close()
    term.dispose()
  }
}
