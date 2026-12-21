import { expect, type Page } from '@playwright/test';

export async function loginAs(page: Page, name: string): Promise<void> {
  await page.goto('/login');
  const salir = page.getByRole('button', { name: 'Salir' });
  if (await salir.isVisible().catch(() => false)) {
    await salir.click();
    await page.goto('/login');
  }
  const account = page.getByRole('button', { name: new RegExp(name) });
  await expect(account).toBeVisible();
  await account.click();
  await expect(page.getByRole('button', { name: 'Salir' })).toBeVisible();
}

export async function resetDemo(page: Page): Promise<void> {
  const response = await page.request.post('/api/v1/demo/reset', {
    data: {},
  });
  expect(response.ok()).toBeTruthy();
}

export async function waitForPassReady(page: Page): Promise<void> {
  await expect(page.getByRole('heading', { name: 'Tu entrada en directo' })).toBeVisible();
  await expect(page.locator('.wallet-pass')).toBeVisible();
}

export async function selectNochePass(page: Page): Promise<void> {
  await waitForPassReady(page);
  const nochePass = page.getByRole('button', { name: /Noche Sonora Madrid 2026/ });
  if (await nochePass.count()) {
    await nochePass.click();
  }
  await expect(page.getByRole('heading', { name: 'Noche Sonora Madrid 2026' })).toBeVisible();
}
