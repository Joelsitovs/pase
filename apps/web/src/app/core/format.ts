export function formatEs(value: number): string {
  const sign = value < 0 ? '-' : '';
  const digits = Math.trunc(Math.abs(value)).toString();
  return sign + digits.replace(/\B(?=(\d{3})+(?!\d))/g, '.');
}

export function formatOccupancy(inside: number, capacity: number): string {
  return `${formatEs(inside)} / ${formatEs(capacity)}`;
}

export function formatMs(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value) || value <= 0) {
    return '—';
  }
  return value.toFixed(1);
}

export function formatPct(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value)) {
    return '—';
  }
  return `${value.toFixed(1)} %`;
}
