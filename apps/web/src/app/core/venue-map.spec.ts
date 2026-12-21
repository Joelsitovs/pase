import { occupancyTone } from './models';
import { buildVenueGates, rejectRatePct, zoneFill, zoneStroke } from './venue-map';

describe('venue map helpers', () => {
  it('shades zones at the 85% and 95% thresholds', () => {
    expect(occupancyTone(84.9)).toBe('normal');
    expect(zoneStroke(85)).toBe('#d97706');
    expect(zoneFill(85)).toBe('#fffbeb');
    expect(zoneStroke(95)).toBe('#dc2626');
    expect(zoneFill(95)).toBe('#fef2f2');
  });

  it('computes reject rate and paused gate state', () => {
    expect(rejectRatePct(8, 2)).toBe(20);
    const gates = buildVenueGates(
      [{ id: 'g1', eventId: 'e', zoneId: 'z', name: 'Puerta Pista A', code: 'P-A', status: 'paused', createdAt: '' }],
      {
        event_id: 'e',
        generated_at: '',
        zones: [],
        timeline: [],
        rejections: {},
        gates: [{ gate_id: 'g1', name: 'Puerta Pista A', code: 'P-A', granted: 3, rejected: 1, total: 4 }],
        alerts: [],
        recent_scans: [],
      },
      { g1: 'rejected' },
    );
    expect(gates[0].paused).toBe(true);
    expect(gates[0].pulse).toBe('rejected');
    expect(gates[0].rejectRatePct).toBe(25);
  });
});
