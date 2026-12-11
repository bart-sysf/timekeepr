// Seeds a throwaway TimeKeepr instance through the CLI and serves it for Playwright.
import { spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'

const bin = path.resolve(import.meta.dirname, '../../bin/timekeepr')
if (!existsSync(bin)) {
  console.error('e2e: bin/timekeepr is missing; run make build first')
  process.exit(1)
}
const dataDir = mkdtempSync(path.join(tmpdir(), 'timekeepr-e2e-'))
const cleanup = () => rmSync(dataDir, { recursive: true, force: true })
// The server refuses unknown TIMEKEEPR_* variables, so none are inherited.
const inherited = Object.fromEntries(Object.entries(process.env).filter(([name]) => !name.startsWith('TIMEKEEPR_')))
const env = { ...inherited, TIMEKEEPR_DATA_DIR: dataDir }
const password = 'correct-horse-example-1\n'
const cli = (args, input) => {
  const r = spawnSync(bin, args, { env, input, encoding: 'utf8' })
  if (r.status !== 0) {
    console.error(`e2e: ${args.join(' ')}: ${r.stderr}`)
    cleanup()
    process.exit(1)
  }
}
cli(['admin', 'init', '--username', 'owner', '--display-name', 'Olivia Owner', '--password-stdin'], password)
cli(['user', 'create', '--username', 'alice', '--display-name', 'Alice Example', '--password-stdin'], password)
cli(['org', 'create', '--name', 'Example Company', '--slug', 'example', '--timezone', 'Europe/Amsterdam'])
cli(['org', 'add-user', 'example', 'alice'])
const server = spawn(bin, ['serve'], {
  env: { ...env, TIMEKEEPR_LISTEN: '127.0.0.1:6180', TIMEKEEPR_EXTERNAL_ORIGIN: 'http://127.0.0.1:6180', TIMEKEEPR_LOG_FORMAT: 'text' },
  stdio: 'inherit',
})
const stop = () => server.kill('SIGTERM')
process.on('SIGTERM', stop)
process.on('SIGINT', stop)
server.on('exit', (code) => {
  cleanup()
  process.exit(code ?? 0)
})
