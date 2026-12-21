import { expect, test } from '@playwright/test';
import { loginAs, resetDemo } from './helpers';

test('salida baja el aforo, la reentrada respeta la política, el enlace mágico abre sin sesión y el PDF es application/pdf', async ({ page, browser }) => {
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);

  const events = await page.request.get('/api/v1/events');
  expect(events.ok()).toBeTruthy();
  const eventList = (await events.json()) as Array<{ id: string; slug: string }>;
  const event = eventList.find((item) => item.slug === 'noche-sonora-madrid-2026');
  expect(event).toBeTruthy();

  const ticketsRes = await page.request.get(`/api/v1/events/${event!.id}/tickets`);
  const tickets = (await ticketsRes.json()) as Array<{ id: string; externalRef: string | null; zoneId: string; status: string }>;
  const pistaTicket = tickets.find((item) => item.externalRef === 'NS-0001');
  const gradaTicket = tickets.find((item) => item.externalRef === 'NS-0007');
  expect(pistaTicket && gradaTicket).toBeTruthy();

  const gatesRes = await page.request.get('/api/v1/gates');
  const gates = (await gatesRes.json()) as Array<{ id: string; zone: { id: string; code: string }; occupancy: number }>;
  const pistaGate = gates.find((item) => item.zone.code === 'PISTA');
  const gradaGate = gates.find((item) => item.zone.code === 'GRADA');
  expect(pistaGate && gradaGate).toBeTruthy();

  const metricsBefore = await page.request.get(`/api/v1/events/${event!.id}/metrics`);
  const before = (await metricsBefore.json()) as { zones: Array<{ code: string; current_inside: number }> };
  const pistaInsideBefore = before.zones.find((zone) => zone.code === 'PISTA')?.current_inside ?? 0;

  const qrPista = await page.request.get(`/api/v1/tickets/${pistaTicket!.id}/qr-token`);
  const pistaPayload = ((await qrPista.json()) as { payload: string }).payload;
  const entry = await page.request.post(`/api/v1/gates/${pistaGate!.id}/validate`, {
    data: { payload: pistaPayload, action: 'entry' },
  });
  expect(entry.ok()).toBeTruthy();
  expect(((await entry.json()) as { result: string }).result).toBe('granted');

  const afterEntry = (await (await page.request.get(`/api/v1/events/${event!.id}/metrics`)).json()) as {
    zones: Array<{ code: string; current_inside: number }>;
  };
  expect(afterEntry.zones.find((zone) => zone.code === 'PISTA')?.current_inside).toBe(pistaInsideBefore + 1);

  const qrExit = await page.request.get(`/api/v1/tickets/${pistaTicket!.id}/qr-token`);
  const exitPayload = ((await qrExit.json()) as { payload: string }).payload;
  const exit = await page.request.post(`/api/v1/gates/${pistaGate!.id}/validate`, {
    data: { payload: exitPayload, action: 'exit' },
  });
  expect(((await exit.json()) as { result: string; action: string }).result).toBe('granted');

  const afterExit = (await (await page.request.get(`/api/v1/events/${event!.id}/metrics`)).json()) as {
    zones: Array<{ code: string; current_inside: number }>;
  };
  expect(afterExit.zones.find((zone) => zone.code === 'PISTA')?.current_inside).toBe(pistaInsideBefore);

  const qrReentry = await page.request.get(`/api/v1/tickets/${pistaTicket!.id}/qr-token`);
  const reentry = await page.request.post(`/api/v1/gates/${pistaGate!.id}/validate`, {
    data: { payload: ((await qrReentry.json()) as { payload: string }).payload, action: 'entry' },
  });
  expect(((await reentry.json()) as { result: string }).result).toBe('granted');

  const qrGrada = await page.request.get(`/api/v1/tickets/${gradaTicket!.id}/qr-token`);
  const gradaEntry = await page.request.post(`/api/v1/gates/${gradaGate!.id}/validate`, {
    data: { payload: ((await qrGrada.json()) as { payload: string }).payload, action: 'entry' },
  });
  expect(((await gradaEntry.json()) as { result: string }).result).toBe('granted');
  const qrGradaExit = await page.request.get(`/api/v1/tickets/${gradaTicket!.id}/qr-token`);
  await page.request.post(`/api/v1/gates/${gradaGate!.id}/validate`, {
    data: { payload: ((await qrGradaExit.json()) as { payload: string }).payload, action: 'exit' },
  });
  const qrGradaBack = await page.request.get(`/api/v1/tickets/${gradaTicket!.id}/qr-token`);
  const blocked = await page.request.post(`/api/v1/gates/${gradaGate!.id}/validate`, {
    data: { payload: ((await qrGradaBack.json()) as { payload: string }).payload, action: 'entry' },
  });
  const blockedBody = (await blocked.json()) as { result: string; reason: string };
  expect(blockedBody.result).toBe('rejected_reentry_not_allowed');
  expect(blockedBody.reason).toContain('Esta zona no permite reentrada tras salir.');

  await page.goto(`/eventos/${event!.id}`);
  await expect(page.getByText('PISTA · aforo 2800 · Hasta 1 reentrada')).toBeVisible();
  await expect(page.getByText('GRADA · aforo 1000 · Sin reentrada')).toBeVisible();
  await expect(page.getByText('VIP · aforo 400 · Ilimitada')).toBeVisible();

  await page.goto('/scanner');
  await expect(page.getByRole('group', { name: 'Entrada / Salida' })).toBeVisible();

  const magic = await page.request.post(`/api/v1/tickets/${pistaTicket!.id}/magic-link`, { data: {} });
  expect(magic.ok()).toBeTruthy();
  const magicBody = (await magic.json()) as { token: string; url: string };
  expect(magicBody.url).toContain('/pass/magic/');

  const guest = await browser.newContext();
  const guestPage = await guest.newPage();
  await guestPage.goto(magicBody.url);
  await expect(guestPage.getByText('Sofía Ruiz')).toBeVisible();
  await expect(guestPage.getByText('Código dinámico activo · Anti-captura')).toBeVisible();
  await expect(guestPage.locator('.qr-frame svg')).toBeVisible();
  await expect(guestPage.getByRole('button', { name: 'Descargar comprobante PDF' })).toBeVisible();

  const pdf = await guestPage.request.get(`/api/v1/pass/magic/${magicBody.token}/receipt.pdf`);
  expect(pdf.ok()).toBeTruthy();
  expect(pdf.headers()['content-type']).toContain('application/pdf');
  const pdfBody = await pdf.body();
  expect(pdfBody.subarray(0, 5).toString()).toBe('%PDF-');
  await guest.close();

  const authPdf = await page.request.get(`/api/v1/tickets/${pistaTicket!.id}/receipt.pdf`);
  expect(authPdf.headers()['content-type']).toContain('application/pdf');

  await resetDemo(page);
});
