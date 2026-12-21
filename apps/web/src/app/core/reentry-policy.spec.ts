import { occupancyAlertLabel, reentryPolicyLabel } from './models';

describe('reentryPolicyLabel', () => {
  it('renders the three zone policies in Spanish', () => {
    expect(reentryPolicyLabel({ reentryPolicy: 'none', maxReentries: 0, allowReentry: false })).toBe('Sin reentrada');
    expect(reentryPolicyLabel({ reentryPolicy: 'limited', maxReentries: 1, allowReentry: true })).toBe('Hasta 1 reentrada');
    expect(reentryPolicyLabel({ reentryPolicy: 'limited', maxReentries: 3, allowReentry: true })).toBe('Hasta 3 reentradas');
    expect(reentryPolicyLabel({ reentryPolicy: 'unlimited', maxReentries: 0, allowReentry: true })).toBe('Ilimitada');
  });
});

describe('occupancyAlertLabel', () => {
  it('marks 85 and 95 percent thresholds', () => {
    expect(occupancyAlertLabel(84.9)).toBeNull();
    expect(occupancyAlertLabel(85)).toBe('Aviso 85 %');
    expect(occupancyAlertLabel(95)).toBe('Crítico ≥95 %');
  });
});
