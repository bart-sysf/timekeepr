// End-to-end check of the dev runner: it serves /readyz through Vite and, after
// SIGTERM, frees both ports and releases the instance lock. Needs Go.
import { spawn } from 'node:child_process'
import net from 'node:net'

const port = 5199
const apiPort = 6199

function fail(message) {
  console.error(`FAIL test:dev: ${message}`)
  process.exit(1)
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

function listening(p) {
  return new Promise((resolve) => {
    const socket = net.connect(p, '127.0.0.1')
    socket.on('connect', () => (socket.destroy(), resolve(true)))
    socket.on('error', () => resolve(false))
  })
}

async function ready() {
  try {
    const response = await fetch(`http://127.0.0.1:${port}/readyz`, { signal: AbortSignal.timeout(2000) })
    return response.status === 200
  } catch {
    return false
  }
}

async function round(label) {
  const runner = spawn('node', ['scripts/dev.mjs', '--port', String(port)], { stdio: 'inherit' })
  const exited = new Promise((resolve) => runner.on('exit', resolve))
  let up = false
  for (let i = 0; i < 180 && !up; i++) {
    up = await ready()
    if (!up) await sleep(1000)
  }
  if (!up) {
    runner.kill('SIGKILL')
    fail(`${label}: /readyz did not return 200 through Vite within 180 seconds`)
  }
  runner.kill('SIGTERM')
  await exited
  for (let i = 0; i < 20; i++) {
    if (!(await listening(port)) && !(await listening(apiPort))) return
    await sleep(500)
  }
  fail(`${label}: port ${port} or ${apiPort} is still in use 10 seconds after SIGTERM`)
}

await round('first run')
await round('second run (the lock was not released)')
console.log('PASS test:dev')
