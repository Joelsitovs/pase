import { expect, test } from '@playwright/test';
import { loginAs, resetDemo } from './helpers';

test('GET /metrics expone histogramas, contadores y el gauge SSE', async ({ request }) => {
  const response = await request.get('http://127.0.0.1:8080/metrics');
  expect(response.ok()).toBeTruthy();
  expect(response.headers()['content-type'] || '').toContain('text/plain');
  expect(response.headers()['content-type'] || '').toContain('version=0.0.4');
  const body = await response.text();
  expect(body).toContain('pase_gate_validation_duration_seconds');
  expect(body).toContain('pase_gate_validations_total');
  expect(body).toContain('pase_sse_active_connections');
});

test('Sala de control y Modo Evento en Directo muestran latencia real', async ({ page }) => {
  await loginAs(page, 'Lucía Méndez');
  await resetDemo(page);

  await page.getByRole('link', { name: 'Modo Evento en Directo' }).click();
  await expect(page.getByRole('heading', { name: 'Modo Evento en Directo' })).toBeVisible();
  await expect(page.getByTestId('demo-live-latency')).toBeVisible();
  await page.getByRole('button', { name: 'Escanear QR vivo ahora' }).click();
  await expect(page.locator('.gate-result.granted')).toBeVisible();
  await expect(page.getByTestId('demo-live-latency')).toContainText(/p50\s+\d/);
  await expect(page.getByTestId('demo-live-latency')).toContainText(/p95\s+\d/);
  await expect(page.getByTestId('demo-live-latency')).toContainText(/última\s+\d/);

  await page.getByRole('link', { name: 'Sala de control', exact: true }).click();
  await expect(page.getByTestId('control-telemetry')).toBeVisible();
  await expect(page.getByTestId('control-telemetry')).toContainText('Latencia p50');
  await expect(page.getByTestId('control-telemetry')).toContainText('Latencia p95');
  await expect(page.getByTestId('control-telemetry')).toContainText('Latencia p99');
  await expect(page.getByTestId('control-telemetry')).toContainText('Tasa de rechazos');
  await expect(page.getByTestId('control-telemetry')).toContainText('Conexiones SSE');
  await expect(page.getByTestId('control-telemetry')).toContainText(/\d/);
});
