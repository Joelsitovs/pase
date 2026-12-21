import { gateIsPaused, normalizeFraudAlert } from './models';

describe('fraud alert helpers', () => {
  it('normalizes camelCase and snake_case payloads', () => {
    const alert = normalizeFraudAlert({
      id: 'a1',
      event_id: 'e1',
      ticket_id: 't1',
      gate_id: 'g1',
      alert_type: 'repeated_expired_qr',
      severity: 'high',
      title: 'QR caducado repetido',
      description: 'Dos lecturas caducadas',
      occurrences: 2,
      status: 'open',
      created_at: '2026-06-20T19:00:00Z',
    });
    expect(alert.eventId).toBe('e1');
    expect(alert.ticketId).toBe('t1');
    expect(alert.alertType).toBe('repeated_expired_qr');
    expect(alert.occurrences).toBe(2);
  });

  it('treats paused status and isPaused as blocked gates', () => {
    expect(gateIsPaused({ status: 'active', isPaused: false })).toBe(false);
    expect(gateIsPaused({ status: 'paused' })).toBe(true);
    expect(gateIsPaused({ status: 'active', isPaused: true })).toBe(true);
  });
});
