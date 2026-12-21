export function formatEs(value: number): string {
  const sign = value < 0 ? '-' : '';
  const digits = Math.trunc(Math.abs(value)).toString();
  return sign + digits.replace(/\B(?=(\d{3})+(?!\d))/g, '.');
}

export function formatOccupancy(inside: number, capacity: number): string {
  return `${formatEs(inside)} / ${formatEs(capacity)}`;
}
