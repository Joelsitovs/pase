import { formatMs, formatPct } from './format';
import { occupancyTone } from './models';

describe('occupancyTone', () => {
  it('marks normal, amber and red thresholds', () => {
    expect(occupancyTone(40)).toBe('normal');
    expect(occupancyTone(85)).toBe('amber');
    expect(occupancyTone(94.9)).toBe('amber');
    expect(occupancyTone(95)).toBe('red');
  });
});

describe('telemetry formatters', () => {
  it('renders live latency and rejection rate with tabular precision', () => {
    expect(formatMs(0)).toBe('—');
    expect(formatMs(1.234)).toBe('1.2');
    expect(formatPct(12.345)).toBe('12.3 %');
  });
});
