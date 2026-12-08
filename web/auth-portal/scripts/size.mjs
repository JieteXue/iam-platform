// Print gzip sizes of built chunks so bundle changes are visible in a diff.
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { gzipSync } from 'node:zlib'
import { join } from 'node:path'

const dir = 'dist/assets'
let total = 0
const rows = readdirSync(dir)
  .filter((f) => f.endsWith('.js') || f.endsWith('.css'))
  .map((f) => {
    const path = join(dir, f)
    const raw = statSync(path).size
    const gz = gzipSync(readFileSync(path)).length
    total += gz
    return { f, raw, gz }
  })
  .sort((a, b) => b.gz - a.gz)

for (const r of rows) {
  console.log(`${(r.gz / 1024).toFixed(1).padStart(8)} kB gz  ${(r.raw / 1024).toFixed(1).padStart(8)} kB  ${r.f}`)
}
console.log(`${(total / 1024).toFixed(1).padStart(8)} kB gz  total`)
