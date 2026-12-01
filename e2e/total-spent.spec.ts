import { test, expect, Page } from '@playwright/test';

async function createGroup(page: Page, name: string) {
  await page.goto('/');
  await page.getByLabel('Name').fill(name);
  await page.getByLabel('Members (comma separated)').fill('Asha, Bikash, Chandra');
  await page.getByRole('button', { name: 'Create' }).click();
  await page.getByRole('link', { name }).click();
  await expect(page.getByRole('heading', { level: 1, name })).toBeVisible();
}

async function addExpense(page: Page, description: string, amount: string) {
  await page.getByLabel('What').fill(description);
  await page.getByLabel('Amount (Rs)').fill(amount);
  await page.getByRole('button', { name: 'Add' }).click();
}

test('AC2/AC4: empty group shows zero total, then updates in place after adding expenses', async ({ page }) => {
  await createGroup(page, 'Baneshwor flat');
  await expect(page.getByText('Total spent: Rs 0.00')).toBeVisible();
  await expect(page.getByText('No expenses yet.')).toBeVisible();

  // Mark the document; a full reload/navigation would discard this.
  await page.evaluate(() => { (window as any).__noReload = true; });

  await addExpense(page, 'Rent', '500');
  await expect(page.getByText('Total spent: Rs 500.00')).toBeVisible();

  await addExpense(page, 'Groceries', '750.50');
  await expect(page.getByText('Total spent: Rs 1,250.50')).toBeVisible();

  expect(await page.evaluate(() => (window as any).__noReload)).toBe(true);
  await expect(page.locator('#ledger').getByText('Total spent: Rs 1,250.50')).toBeVisible();
});

test('AC5: invalid expense gets a 422 fragment with the unchanged total, page total stays', async ({ page }) => {
  await createGroup(page, 'Pokhara trip');
  await addExpense(page, 'Boat', '500');
  await expect(page.getByText('Total spent: Rs 500.00')).toBeVisible();

  const responsePromise = page.waitForResponse(
    (r) => r.request().method() === 'POST' && r.url().includes('/expenses'),
  );
  await addExpense(page, 'Bad', '-5');
  const response = await responsePromise;
  expect(response.status()).toBe(422);
  const body = await response.text();
  expect(body).not.toContain('<html');
  expect(body).toContain('Total spent:');
  expect(body).toContain('Rs 500.00');

  // The 422 fragment must actually be swapped in: the error is visible inside
  // #ledger, the total next to it is unchanged, and the rejected input is kept.
  const ledger = page.locator('#ledger');
  await expect(ledger.getByRole('alert')).toBeVisible();
  await expect(ledger.locator('p.error')).not.toBeEmpty();
  await expect(ledger.getByText('Total spent: Rs 500.00')).toBeVisible();
  await expect(page.getByLabel('What')).toHaveValue('Bad');
  await expect(page.getByLabel('Amount (Rs)')).toHaveValue('-5');
});

test('AC3: large totals use the standard amount format', async ({ page }) => {
  await createGroup(page, 'Big spenders');
  await addExpense(page, 'Land', '1000000');
  await expect(page.getByText('Total spent: Rs 1,000,000.00')).toBeVisible();
  await addExpense(page, 'Car', '234567.89');
  await expect(page.getByText('Total spent: Rs 1,234,567.89')).toBeVisible();
});

test('AC9: totals are scoped to each group', async ({ page }) => {
  await createGroup(page, 'Group A');
  await addExpense(page, 'A item', '100');
  await expect(page.getByText('Total spent: Rs 100.00')).toBeVisible();

  await createGroup(page, 'Group B');
  await expect(page.getByText('Total spent: Rs 0.00')).toBeVisible();
});
