export type Role = 'organizador' | 'operario_puerta' | 'asistente';
export type EventStatus = 'draft' | 'live' | 'finished';
export type GateStatus = 'active' | 'paused';
export type TicketStatus = 'valid' | 'checked_in' | 'revoked';

export interface User {
  id: string;
  email: string;
  fullName: string;
  role: Role;
  createdAt: string;
}

export interface EventItem {
  id: string;
  slug: string;
  name: string;
  venueName: string;
  city: string;
  startsAt: string;
  endsAt: string;
  status: EventStatus;
  totalCapacity: number;
  createdBy: string;
  createdAt: string;
}

export interface Zone {
  id: string;
  eventId: string;
  name: string;
  code: string;
  capacity: number;
  colorHex: string;
  allowReentry: boolean;
  createdAt: string;
}

export interface Gate {
  id: string;
  eventId: string;
  zoneId: string;
  name: string;
  code: string;
  status: GateStatus;
  createdAt: string;
}

export interface Ticket {
  id: string;
  eventId: string;
  zoneId: string;
  holderName: string;
  holderEmail: string;
  seatLabel: string | null;
  status: TicketStatus;
  checkedInAt: string | null;
  lastGateId: string | null;
  externalRef: string | null;
  createdAt: string;
}

export interface AccessLog {
  id: string;
  eventId: string;
  ticketId: string | null;
  gateId: string;
  operatorId: string | null;
  action: 'entry' | 'exit';
  result: string;
  reason: string;
  scannedAt: string;
}

export interface QrToken {
  payload: string;
  validUntil: string;
  stepSeconds: number;
}

export interface SearchCatalog {
  events: EventItem[];
  zones: Zone[];
  gates: Gate[];
}

export const ROLE_LABEL: Record<Role, string> = {
  organizador: 'Organización',
  operario_puerta: 'Puerta',
  asistente: 'Asistente',
};

export const EVENT_STATUS_LABEL: Record<EventStatus, string> = {
  draft: 'Borrador',
  live: 'En directo',
  finished: 'Finalizado',
};

export const TICKET_STATUS_LABEL: Record<TicketStatus, string> = {
  valid: 'Válido',
  checked_in: 'Dentro',
  revoked: 'Revocado',
};
