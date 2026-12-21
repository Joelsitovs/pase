import { expect, test } from '@playwright/test';
import { loginAs, resetDemo } from './helpers';

test('el asistente ve el pase rotativo y el escáner permite la cola sin conexión', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);
  await page.getByRole('button', { name: 'Salir' }).click();
  await loginAs(page, 'Sofía Ruiz');
  await expect(page.getByRole('heading', { name: 'Tu entrada en directo' })).toBeVisible();
  await expect(page.getByText('Código dinámico activo · Anti-captura')).toBeVisible();
  await expect(page.locator('.qr-frame svg')).toBeVisible();

  await page.getByRole('button', { name: 'Salir' }).click();
  await loginAs(page, 'Carlos Vega');
  await expect(page.getByRole('heading', { name: 'Escáner PWA' })).toBeVisible();
  await page.getByText('Modo sin conexión').click();
  await expect(page.locator('.offline-pill')).toHaveText('Sin conexión');
  await expect(page.getByText(/Pendientes:/)).toBeVisible();
});
