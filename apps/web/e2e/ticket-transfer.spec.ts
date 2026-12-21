import { expect, test } from '@playwright/test';
import { loginAs, resetDemo } from './helpers';

test('cesión de entrada invalida de inmediato el QR del titular anterior', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);

  await page.getByRole('button', { name: 'Salir' }).click();
  await loginAs(page, 'Sofía Ruiz');
  await expect(page.getByRole('heading', { name: 'Tu entrada en directo' })).toBeVisible();
  const nochePass = page.getByRole('button', { name: /Noche Sonora Madrid 2026/ });
  if (await nochePass.count()) {
    await nochePass.click();
  }
  await expect(page.getByRole('heading', { name: 'Noche Sonora Madrid 2026' })).toBeVisible();

  await expect(page.locator('.token-preview')).toContainText('PASE1.');
  const captured = (await page.locator('.token-preview').innerText()).trim();
  expect(captured.startsWith('PASE1.')).toBeTruthy();

  await page.getByRole('button', { name: 'Elena Navarro · elena.navarro@correo.example.test' }).click();
  await page.getByRole('button', { name: 'Crear cesión' }).click();
  await expect(page.getByText('Cesión pendiente para Elena Navarro')).toBeVisible();

  const transferUrl = (await page.locator('.transfer-url').innerText()).trim();
  expect(transferUrl).toContain('/transfer/');

  await page.goto(transferUrl);
  await expect(page.getByRole('heading', { name: 'Noche Sonora Madrid 2026' })).toBeVisible();
  await expect(page.getByText('El QR del titular anterior queda invalidado')).toBeVisible();
  await expect(page.getByText('Titular anterior', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Aceptar cesión y rotar QR' }).click();
  await expect(page.getByText('Titularidad confirmada para Elena Navarro.')).toBeVisible();
  await expect(page.locator('.transfer-accepted .mono')).toContainText('→');

  await page.request.post('/api/v1/auth/logout', { data: {} });
  await loginAs(page, 'Lucía Méndez');

  const events = await page.request.get('/api/v1/events');
  expect(events.ok()).toBeTruthy();
  const eventList = (await events.json()) as Array<{ id: string; slug: string }>;
  const event = eventList.find((item) => item.slug === 'noche-sonora-madrid-2026');
  expect(event).toBeTruthy();

  const ticketsResponse = await page.request.get(`/api/v1/events/${event!.id}/tickets`);
  const tickets = (await ticketsResponse.json()) as Array<{ id: string; holderEmail: string; externalRef: string | null }>;
  const ticket = tickets.find((item) => item.externalRef === 'NS-0001');
  expect(ticket?.holderEmail).toBe('elena.navarro@correo.example.test');

  const gatesResponse = await page.request.get(`/api/v1/events/${event!.id}/gates`);
  const gates = (await gatesResponse.json()) as Array<{ id: string; code: string }>;
  const gate = gates.find((item) => item.code === 'P-A');
  expect(gate).toBeTruthy();

  const denied = await page.request.post(`/api/v1/gates/${gate!.id}/validate`, {
    data: { payload: captured, action: 'entry' },
  });
  expect(denied.ok()).toBeTruthy();
  expect(((await denied.json()) as { result: string }).result).toBe('rejected_invalid_qr');

  const fresh = await page.request.get(`/api/v1/tickets/${ticket!.id}/qr-token`);
  const freshPayload = ((await fresh.json()) as { payload: string }).payload;
  const granted = await page.request.post(`/api/v1/gates/${gate!.id}/validate`, {
    data: { payload: freshPayload, action: 'entry' },
  });
  expect(((await granted.json()) as { result: string }).result).toBe('granted');

  await page.getByRole('link', { name: 'Auditoría y Webhooks' }).click();
  await expect(page.getByRole('heading', { name: 'Cesiones de titularidad' })).toBeVisible();
  await expect(page.getByText('Sofía Ruiz → Elena Navarro')).toBeVisible();
});
