// The browser smoke test: the embedded app against the real server. Both tests
// share one server and its data, and `registers time` creates the catalog once,
// so keep them in this file, in this order.
import { expect, test, type Page } from '@playwright/test'

const password = 'correct-horse-example-1'

async function logIn(page: Page, pw = password) {
  await page.goto('/o/example/entries')
  await expect(page).toHaveURL(/\/login/)
  await page.locator('#login-username').fill('alice')
  await page.locator('#login-password').fill(pw)
  await page.locator('button[type=submit]').click()
}

test('login', async ({ page }) => {
  await logIn(page, 'wrong-password-example')
  await expect(page.getByTestId('login-alert')).toContainText('The username or password is incorrect.')
  await page.locator('#login-password').fill(password)
  await page.locator('button[type=submit]').click()
  await expect(page).not.toHaveURL(/\/login/)
  await page.goto('/o/example/entries')
  await expect(page.getByTestId('quick-entry')).toBeVisible()
})

test('registers time', async ({ page }) => {
  await logIn(page)
  await expect(page).not.toHaveURL(/\/login/)
  await page.evaluate(async () => {
    const orgs = await (await fetch('/api/v1/organizations')).json()
    const base = '/api/v1/organizations/' + orgs.items.find((o: { slug: string }) => o.slug === 'example').id
    const post = async (path: string, body: unknown) => {
      const res = await fetch(base + path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
      if (!res.ok) throw new Error(path + ' ' + res.status)
      return res.json()
    }
    const acme = await post('/customers', { name: 'Acme Bakery' })
    await post('/projects', { name: 'Webshop rebuild', customer_id: acme.id, time_billable_default: true, mileage_billable_default: true })
    await post('/work-types', { name: 'Development' })
  })
  await page.goto('/o/example/entries')
  const panel = page.getByTestId('quick-entry')
  await panel.getByTestId('mode-time').check()
  const pick = async (testid: string, text: string) => {
    const select = panel.getByTestId(testid)
    const value = await select.locator('option', { hasText: text }).first().getAttribute('value')
    await select.selectOption(value!)
  }
  await pick('entry-project', 'Webshop rebuild')
  await pick('entry-work-type', 'Development')
  await panel.getByTestId('timing-duration').check()
  await panel.getByTestId('entry-duration').fill('2:30')
  await panel.getByTestId('entry-description').fill('Checkout flow')
  await panel.getByTestId('entry-save').click()
  await expect(page.getByTestId('toast')).toContainText('Entry saved')
  const row = page.getByTestId('entries-table').locator('tbody tr', { hasText: 'Checkout flow' })
  await expect(row.getByTestId('quantity')).toHaveText('2:30')
})
