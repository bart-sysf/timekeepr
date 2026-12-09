// Runs Vite and the Go server together for `pnpm dev`. See the M0 spec, R17.
import { spawn } from 'node:child_process'
import path from 'node:path'
import { exitCode, parseArgs } from './dev-args.mjs'

const web = path.resolve(import.meta.dirname, '..')
const root = path.resolve(import.meta.dirname, '../..')
const { host, port, apiPort } = parseArgs(process.argv.slice(2))
const binary = path.join(root, '.data', 'timekeepr-dev')

const children = new Set()
const codes = []
let stopping = false

function stopAll() {
  stopping = true
  for (const child of children) child.kill('SIGTERM')
}

function start(command, args, options) {
  const child = spawn(command, args, { stdio: 'inherit', ...options })
  children.add(child)
  child.on('error', (error) => {
    console.error(`dev: ${command}: ${error.message}`)
    codes.push(1)
    children.delete(child)
    stopAll()
    finish()
  })
  child.on('exit', (code, signal) => {
    children.delete(child)
    codes.push(signal && stopping ? null : (code ?? 1))
    stopAll()
    finish()
  })
  return child
}

function finish() {
  if (children.size === 0) process.exit(exitCode(codes))
}

process.on('SIGINT', stopAll)
process.on('SIGTERM', stopAll)

// Vite first: the first Go build compiles SQLite and can take a while.
start(path.join(web, 'node_modules/.bin/vite'), ['--host', host, '--port', String(port), '--strictPort'], {
  cwd: web,
  env: { ...process.env, TIMEKEEPR_API_URL: `http://127.0.0.1:${apiPort}` },
})

// Run the built binary, never `go run`: go run does not pass SIGTERM on to the
// program it starts, so the server would outlive the runner and keep the lock.
const build = spawn('go', ['build', '-o', binary, './cmd/timekeepr'], { cwd: root, stdio: 'inherit' })
children.add(build)
build.on('error', (error) => {
  console.error(`dev: go build: ${error.message}`)
  codes.push(1)
  children.delete(build)
  stopAll()
  finish()
})
build.on('exit', (code, signal) => {
  children.delete(build)
  if (stopping) {
    if (signal) codes.push(null)
    finish()
    return
  }
  if (code !== 0) {
    codes.push(code ?? 1)
    stopAll()
    finish()
    return
  }
  start(binary, ['serve'], {
    cwd: root,
    env: {
      ...process.env,
      TIMEKEEPR_LISTEN: `127.0.0.1:${apiPort}`,
      TIMEKEEPR_DATA_DIR: path.join(root, '.data'),
      TIMEKEEPR_LOG_FORMAT: 'text',
      TIMEKEEPR_LOG_LEVEL: 'debug',
      TIMEKEEPR_DEV: 'true',
    },
  })
})
