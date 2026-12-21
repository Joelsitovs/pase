import { expect, test } from '@playwright/test';
import { loginAs, resetDemo } from './helpers';

test('Sala de control muestra el mapa SVG y permite pausar o reanudar una puerta', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);

  await page.getByRole('link', { name: 'Sala de control', exact: true }).click();
  await expect(page.getByTestId('venue-map')).toBeVisible();
  await expect(page.getByTestId('zone-pista')).toBeVisible();
  await expect(page.getByTestId('zone-grada')).toBeVisible();
  await expect(page.getByTestId('zone-vip')).toBeVisible();
  await expect(page.getByTestId('map-gate-P-A')).toBeVisible();

  await page.getByTestId('map-gate-P-A').click();
  await expect(page.getByTestId('gate-popover')).toBeVisible();
  await expect(page.getByTestId('gate-popover')).toContainText('Puerta Pista A');
  await page.getByTestId('gate-popover-toggle').click();
  await expect(page.getByTestId('gate-popover')).toContainText('Pausada');
  await page.getByTestId('gate-popover-toggle').click();
  await expect(page.getByTestId('gate-popover')).toContainText('Activa');
});

test('el mapa avisa de un cuello de botella y recomienda otra puerta', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);

  const events = await page.request.get('/api/v1/events');
  const catalog = (await events.json()) as Array<{ id: string; slug: string }>;
  const event = catalog.find((item) => item.slug === 'noche-sonora-madrid-2026') ?? catalog[0];
  const gatesRes = await page.request.get(`/api/v1/events/${event.id}/gates`);
  const gates = (await gatesRes.json()) as Array<{ id: string; code: string; zoneId: string }>;
  const gate = gates.find((item) => item.code === 'P-A') ?? gates[0];

  const pause = await page.request.post(`/api/v1/gates/${gate.id}/pause`, {
    data: { reason: 'Prueba de cuello de botella en el mapa' },
  });
  expect(pause.ok()).toBeTruthy();

  const ticketsRes = await page.request.get(`/api/v1/events/${event.id}/tickets`);
  const tickets = (await ticketsRes.json()) as Array<{ id: string; zoneId: string; status: string }>;
  const ticket = tickets.find((item) => item.zoneId === gate.zoneId && item.status !== 'revoked') ?? tickets[0];
  const qr = await page.request.get(`/api/v1/tickets/${ticket.id}/qr-token`);
  const token = (await qr.json()) as { payload: string };
  const scan = await page.request.post(`/api/v1/gates/${gate.id}/validate`, {
    data: { payload: token.payload },
  });
  expect(scan.ok()).toBeTruthy();

  await page.getByRole('link', { name: 'Sala de control', exact: true }).click();
  await expect(page.getByTestId('bottleneck-callout')).toBeVisible();
  await expect(page.getByTestId('bottleneck-callout')).toContainText('Desvía');
});

test('Modo Evento en Directo ejecuta el escenario guiado de 30 s junto al mapa', async ({ page }) => {
  test.setTimeout(120_000);
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);

  await page.getByRole('link', { name: 'Modo Evento en Directo' }).click();
  await expect(page.getByTestId('venue-map')).toBeVisible();
  await page.getByTestId('guided-scenario-start').click();
  await expect(page.getByTestId('guided-scenario')).toBeVisible();
  await expect(page.getByTestId('guided-scenario')).toContainText('Avalancha de accesos');
  await expect(page.getByTestId('guided-scenario')).toContainText('Escenario completado', { timeout: 90_000 });
  await expect(page.getByTestId('venue-map')).toBeVisible();
});
