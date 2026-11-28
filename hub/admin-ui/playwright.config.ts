import { defineConfig } from '@playwright/test'

// The one e2e (e2e/admin.spec.ts) builds and starts the real hub itself, so there is no webServer here.
export default defineConfig({
  testDir: 'e2e',
  timeout: 120_000,
  fullyParallel: false,
  workers: 1,
  reporter: 'list',
  use: { browserName: 'chromium', headless: true },
})
