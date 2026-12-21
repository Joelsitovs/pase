import { Role } from './models';

export function homeRouteFor(role: Role | undefined): string {
  if (role === 'asistente') {
    return '/pass';
  }
  if (role === 'operario_puerta') {
    return '/scanner';
  }
  return '/eventos';
}
