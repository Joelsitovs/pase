import { expect, type Page } from '@playwright/test';

export async function loginAs(page: Page, name: string): Promise<void> {
  await page.goto('/login');
  await page.getByRole('button', { name: new RegExp(name) }).click();
  await expect(page.getByRole('button', { name: 'Salir' })).toBeVisible();
}

export async function resetDemo(page: Page): Promise<void> {
  const response = await page.request.post('/api/v1/demo/reset', {
    data: {},
  });
  expect(response.ok()).toBeTruthy();
}
