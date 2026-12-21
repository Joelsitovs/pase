import { ringDashoffset, rotationState, serverOffsetMs } from './qr-rotation';

describe('qr rotation timer', () => {
  it('computes remaining time and progress from valid_until', () => {
    const now = Date.parse('2026-06-20T19:00:00.000Z');
    const state = rotationState('2026-06-20T19:00:09.000Z', 15, now);
    expect(state.remainingMs).toBe(9000);
    expect(state.remainingSeconds).toBe(9);
    expect(state.progress).toBeCloseTo(0.6);
    expect(state.expired).toBe(false);
  });

  it('marks the code as expired when the window has closed', () => {
    const now = Date.parse('2026-06-20T19:00:16.000Z');
    const state = rotationState('2026-06-20T19:00:15.000Z', 15, now);
    expect(state.remainingMs).toBe(0);
    expect(state.expired).toBe(true);
    expect(state.progress).toBe(0);
  });

  it('applies the server clock offset', () => {
    const clientNow = Date.parse('2026-06-20T19:00:00.000Z');
    const offset = serverOffsetMs('2026-06-20T19:00:02.000Z', clientNow);
    expect(offset).toBe(2000);
    const state = rotationState('2026-06-20T19:00:10.000Z', 15, clientNow, offset);
    expect(state.remainingMs).toBe(8000);
  });

  it('maps progress onto the countdown ring', () => {
    expect(ringDashoffset(1, 100)).toBe(0);
    expect(ringDashoffset(0, 100)).toBe(100);
    expect(ringDashoffset(0.25, 200)).toBe(150);
  });
});
