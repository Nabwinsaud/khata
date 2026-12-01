import { defineConfig } from '@playwright/test';

const addr = process.env.KHATA_ADDR ?? '127.0.0.1:8099';

export default defineConfig({
  testDir: '.',
  testMatch: '*.spec.ts',
  workers: 1,
  retries: 0,
  use: {
    baseURL: process.env.BASE_URL ?? `http://${addr}`,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  webServer: process.env.BASE_URL
    ? undefined
    : {
        command: 'go run ./cmd/khata',
        cwd: '..',
        env: { KHATA_ADDR: addr },
        url: `http://${addr}/healthz`,
        reuseExistingServer: false,
      },
});
