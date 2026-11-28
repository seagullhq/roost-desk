// Precomprime dist/ in parallelo: .br (brotli q11, modalità testo) e .gz (gzip q9). Zero deps.
import { brotliCompress, gzip, constants } from 'node:zlib'
import { promisify } from 'node:util'
import { promises as fs } from 'node:fs'
import path from 'node:path'

const brotli = promisify(brotliCompress)
const gz = promisify(gzip)
const dist = path.resolve('dist')
const exts = new Set(['.html', '.js', '.css', '.svg', '.json', '.txt', '.xml', '.webmanifest'])
const MIN_SIZE = 256 // file piccoli: la compressione non conviene

const size = n => (n >= 1024 ? `${(n / 1024).toFixed(1)} KB` : `${n} B`)

// .br / .gz hanno estensione diversa, quindi non vengono ricompressi
const files = (await fs.readdir(dist, { recursive: true })).filter(f => exts.has(path.extname(f)))

const totals = { raw: 0, br: 0, gz: 0 }
await Promise.all(files.map(async rel => {
  const file = path.join(dist, rel)
  const buf = await fs.readFile(file)
  if (buf.length < MIN_SIZE) return

  const [b, g] = await Promise.all([
    brotli(buf, {
      params: {
        [constants.BROTLI_PARAM_QUALITY]: 11,
        [constants.BROTLI_PARAM_MODE]: constants.BROTLI_MODE_TEXT,
        [constants.BROTLI_PARAM_SIZE_HINT]: buf.length,
      },
    }),
    gz(buf, { level: 9 }),
  ])
  await Promise.all([fs.writeFile(file + '.br', b), fs.writeFile(file + '.gz', g)])

  totals.raw += buf.length
  totals.br += b.length
  totals.gz += g.length
  console.log(`${rel}: ${size(buf.length)} -> br ${size(b.length)}, gz ${size(g.length)}`)
}))
console.log(`total raw ${size(totals.raw)} | br ${size(totals.br)} | gz ${size(totals.gz)}`)
