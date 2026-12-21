import { occupancyTone } from './models';

describe('occupancyTone', () => {
  it('marks normal, amber and red thresholds', () => {
    expect(occupancyTone(40)).toBe('normal');
    expect(occupancyTone(85)).toBe('amber');
    expect(occupancyTone(94.9)).toBe('amber');
    expect(occupancyTone(95)).toBe('red');
  });
});
