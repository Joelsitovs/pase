import { expect, test } from '@playwright/test';
import { loginAs, resetDemo } from './helpers';

test('Modo Evento en Directo: QR vivo, captura caducada, doble entrada y avalancha', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);

  await page.getByRole('link', { name: 'Modo Evento en Directo' }).click();
  await expect(page.getByRole('heading', { name: 'Modo Evento en Directo' })).toBeVisible();
  await expect(page.getByText('Código dinámico activo · Anti-captura')).toBeVisible();

  await page.getByRole('button', { name: 'Escanear QR vivo ahora' }).click();
  await expect(page.locator('.gate-result.granted')).toBeVisible();

  await page.getByRole('button', { name: 'Intentar colarse con captura caducada' }).click();
  await expect(page.locator('.gate-result.denied')).toContainText('QR caducado');

  await resetDemo(page);
  await page.reload();
  await expect(page.getByRole('button', { name: 'Intentar doble entrada simultánea' })).toBeVisible();
  await page.getByRole('button', { name: 'Intentar doble entrada simultánea' }).click();
  await expect(page.locator('.gate-result .overlay-kicker')).toHaveText('1 PERMITIDO / 1 RECHAZADO');

  await page.getByRole('button', { name: 'Simular avalancha en puerta (50 accesos)' }).click();
  await expect(page.getByText(/Avalancha:/)).toBeVisible({ timeout: 30_000 });
});
