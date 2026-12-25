import { test, expect } from '@playwright/test'
import { mkdirSync } from 'node:fs'

test('live traffic reaches the Go API and produces rate limits', async ({ page }) => {
  let protectedRequests = 0
  page.on('request', (request) => {
    if (new URL(request.url()).pathname.endsWith('/resource')) protectedRequests++
  })
  await page.goto('/')
  await expect(page.getByText('LIVE SYSTEM')).toBeVisible()
  await page.getByLabel('REQUESTS / SEC').fill('100')
  await page.getByLabel('BURST SIZE').fill('10')
  await page.getByLabel('DURATION (SEC)').fill('2')
  await page.getByRole('button', { name: 'Start simulation' }).click()
  await expect(page.locator('.metric.green .metricvalue')).not.toHaveText('0', { timeout: 15000 })
  await expect(page.locator('.metric.orange .metricvalue')).not.toHaveText('0', { timeout: 15000 })
  await expect(page.getByRole('button', { name: 'Start simulation' })).toBeEnabled({
    timeout: 15000,
  })
  expect(protectedRequests).toBeGreaterThan(0)
  expect(protectedRequests).toBeLessThanOrEqual(350)
  if (process.env.CAPTURE_SCREENSHOT === 'true') {
    mkdirSync('../docs', { recursive: true })
    await page.evaluate(() => window.scrollTo(0, 0))
    await page.screenshot({
      path: process.env.E2E_BASE_URL
        ? '../docs/dashboard-distributed.png'
        : '../docs/dashboard.png',
    })
    await page.locator('.algorithmPanel').scrollIntoViewIfNeeded()
    await page.screenshot({
      path: process.env.E2E_BASE_URL
        ? '../docs/playground-distributed.png'
        : '../docs/playground.png',
    })
  }
})
