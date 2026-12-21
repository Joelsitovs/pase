import { expect, test } from '@playwright/test';
import { loginAs } from './helpers';

test('auditoría exporta CSV y la demo sincroniza un webhook firmado', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await page.getByRole('link', { name: 'Auditoría y Webhooks' }).click();
  await expect(page.getByRole('heading', { name: 'Auditoría e Integraciones' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Auditoría de accesos' })).toBeVisible();
  await expect(page.locator('table').getByText('Carlos Vega').first()).toBeVisible();

  const downloadPromise = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Exportar CSV' }).click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toContain('pase-auditoria');

  await page.getByRole('button', { name: 'Probar sincronización firmada (demo)' }).click();
  await expect(page.getByText(/Sincronización firmada:/)).toBeVisible();
  await expect(page.locator('table').getByText('TaquillaNorte Demo').first()).toBeVisible();

  await page.getByRole('button', { name: 'Reenviar la misma clave' }).click();
  await expect(page.getByText(/Reenvío idempotente:/)).toBeVisible();
});
