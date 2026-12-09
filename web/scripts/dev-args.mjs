/** Parse `--host` and `--port`; the Go server listens on port + 1000. */
export function parseArgs(argv) {
  let host = '127.0.0.1'
  let port = 5175
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--host') host = argv[++i] ?? host
    else if (argv[i] === '--port') {
      const value = argv[++i]
      if (!/^\d+$/.test(value ?? '')) throw new Error(`--port needs a number, got ${value}`)
      port = Number(value)
    }
  }
  return { host, port, apiPort: port + 1000 }
}

/** The first non-zero exit code; null (killed by our own signal) counts as 0. */
export function exitCode(codes) {
  return codes.find((code) => code !== null && code !== 0) ?? 0
}
