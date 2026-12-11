import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: 'e2e',
  testMatch: '**/*.e2e.ts',
  workers: 1,
  retries: 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  use: { baseURL: 'http://127.0.0.1:6180', trace: 'retain-on-failure' },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    command: 'node e2e/server.mjs',
    url: 'http://127.0.0.1:6180/readyz',
    reuseExistingServer: false,
    timeout: 60_000,
    // Without this Playwright kills the process group, and the data directory stays behind.
    gracefulShutdown: { signal: 'SIGTERM', timeout: 10_000 },
  },
})
