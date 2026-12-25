import { defineConfig, devices } from '@playwright/test'

const external = process.env.E2E_BASE_URL
export default defineConfig({
  testDir: './e2e',
  use: { baseURL: external || 'http://127.0.0.1:5173', ...devices['Desktop Chrome'] },
  webServer: external
    ? []
    : [
        {
          command: 'go run ./cmd/limitlab',
          cwd: '..',
          env: { HTTP_ADDR: '127.0.0.1:8080', DEMO_MODE: 'true' },
          url: 'http://127.0.0.1:8080/health',
          reuseExistingServer: !process.env.CI,
          timeout: 60000,
        },
        {
          command: 'npm run dev',
          url: 'http://127.0.0.1:5173',
          reuseExistingServer: !process.env.CI,
          timeout: 60000,
        },
      ],
})
