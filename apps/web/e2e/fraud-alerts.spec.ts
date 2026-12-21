import { expect, test } from '@playwright/test';
import { loginAs, resetDemo } from './helpers';

test('alerta de fraude en directo, pausa de puerta y revocación inmediata', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);

  await page.getByRole('link', { name: 'Modo Evento en Directo' }).click();
  await expect(page.getByRole('heading', { name: 'Modo Evento en Directo' })).toBeVisible();

  await page.getByRole('button', { name: 'Intentar colarse con captura caducada' }).click();
  await expect(page.locator('.gate-result.denied')).toContainText('QR caducado');
  await page.getByRole('button', { name: 'Intentar colarse con captura caducada' }).click();
  await expect(page.locator('.alert-list').getByText('QR caducado repetido')).toBeVisible();

  await page.getByRole('link', { name: 'Sala de control' }).click();
  await expect(page.getByRole('heading', { name: 'Alertas de seguridad en directo' })).toBeVisible();
  const alertRow = page.locator('.alert-row').filter({ hasText: 'QR caducado repetido' });
  await expect(alertRow).toBeVisible();

  await alertRow.getByRole('button', { name: 'Pausar puerta' }).click();
  await expect(page.locator('.gate-strip').getByText('Pausada').first()).toBeVisible();

  await alertRow.getByRole('button', { name: 'Revocar billete' }).click();
  await expect(page.locator('.alert-row').filter({ hasText: 'QR caducado repetido' }).getByText('Resuelta')).toBeVisible();

  await page.getByRole('button', { name: 'Salir' }).click();
  await loginAs(page, 'Carlos Vega');
  await expect(page.getByRole('heading', { name: 'Escáner PWA' })).toBeVisible();
  await page.getByLabel('Seleccionar puerta').selectOption({ label: 'Puerta Pista A · Pista General' });
  await expect(page.getByText('Puerta pausada por seguridad')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Validar código' })).toBeDisabled();

  await page.getByRole('button', { name: 'Salir' }).click();
  await loginAs(page, 'Sofía Ruiz');
  await expect(page.getByRole('heading', { name: 'Tu entrada en directo' })).toBeVisible();
  const nochePass = page.getByRole('button', { name: /Noche Sonora Madrid 2026/ });
  if (await nochePass.count()) {
    await nochePass.click();
  }
  await expect(page.getByText('Entrada revocada — acceso bloqueado')).toBeVisible();

  await page.getByRole('button', { name: 'Salir' }).click();
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);
});
