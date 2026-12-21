import { expect, test } from '@playwright/test';
import { loginAs } from './helpers';

test('organización entra por la demo, recorre eventos, control y la paleta Cmd+K', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await expect(page.getByRole('heading', { name: 'Eventos' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Noche Sonora Madrid 2026' })).toBeVisible();

  await page.getByRole('link', { name: 'Sala de control', exact: true }).click();
  await expect(page.getByRole('heading', { name: /Noche Sonora Madrid 2026|Control en directo/ })).toBeVisible();
  await expect(page.locator('.live-badge')).toBeVisible();

  await page.keyboard.press('Control+K');
  await expect(page.getByRole('dialog', { name: 'Paleta de comandos' })).toBeVisible();
  await page.getByPlaceholder('Buscar eventos, zonas, puertas o acciones…').fill('auditor');
  await expect(page.getByRole('button', { name: /Auditoría e Integraciones/ })).toBeVisible();
  await page.keyboard.press('Escape');
});
