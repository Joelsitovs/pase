export type Role = 'organizador' | 'operario_puerta' | 'asistente';
export type EventStatus = 'draft' | 'live' | 'finished';
export type GateStatus = 'active' | 'paused';
export type TicketStatus = 'valid' | 'checked_in' | 'checked_out' | 'revoked';
export type ReentryPolicy = 'none' | 'limited' | 'unlimited';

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
  reentryPolicy: ReentryPolicy;
  maxReentries: number;
  createdAt: string;
}

export interface Gate {
  id: string;
  eventId: string;
  zoneId: string;
  name: string;
  code: string;
  status: GateStatus;
  isPaused?: boolean;
  pausedReason?: string | null;
  pausedAt?: string | null;
  createdAt: string;
}

export function gateIsPaused(gate: Pick<Gate, 'status' | 'isPaused'> | null | undefined): boolean {
  return !!gate && (gate.isPaused === true || gate.status === 'paused');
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
  exitedAt: string | null;
  reentriesUsed: number;
  lastGateId: string | null;
  externalRef: string | null;
  createdAt: string;
}

export interface TicketPass extends Ticket {
  event: EventItem;
  zone: Zone;
}

export interface GateSnapshot extends Gate {
  zone: Zone;
  occupancy: number;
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
  step: number;
  validUntil: string;
  stepSeconds: number;
  serverTime: string;
}

export type AccessAction = 'entry' | 'exit';

export interface ValidationResponse {
  result: string;
  action: AccessAction;
  reason: string;
  ticket?: Ticket;
  log?: AccessLog;
}

export interface OfflineScanInput {
  client_scan_id: string;
  qr_payload: string;
  action: AccessAction;
  scanned_at: string;
}

export interface OfflineScanResult {
  client_scan_id: string;
  status: 'reconciled' | 'duplicate';
  result: string;
  action: AccessAction;
  reason: string;
  ticket?: Ticket;
  log?: AccessLog;
}

export const ACCESS_RESULT_LABEL: Record<string, string> = {
  granted: 'ACCESO PERMITIDO',
  rejected_expired_qr: 'QR caducado',
  rejected_already_used: 'Entrada ya usada',
  rejected_wrong_zone: 'Zona incorrecta',
  rejected_revoked: 'Entrada revocada',
  rejected_capacity_full: 'Aforo completo',
  rejected_invalid_qr: 'QR inválido',
  rejected_gate_paused: 'Puerta pausada',
  rejected_reentry_not_allowed: 'Reentrada no permitida',
  rejected_reentry_limit: 'Límite de reentradas',
};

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
  checked_out: 'Fuera',
  revoked: 'Revocado',
};

export const REENTRY_POLICY_LABEL: Record<ReentryPolicy, string> = {
  none: 'Sin reentrada',
  limited: 'Hasta N reentradas',
  unlimited: 'Ilimitada',
};

export function reentryPolicyLabel(zone: Pick<Zone, 'reentryPolicy' | 'maxReentries' | 'allowReentry'>): string {
  const policy = zone.reentryPolicy || (zone.allowReentry ? 'unlimited' : 'none');
  if (policy === 'limited') {
    return zone.maxReentries === 1 ? 'Hasta 1 reentrada' : `Hasta ${zone.maxReentries} reentradas`;
  }
  if (policy === 'unlimited') {
    return 'Ilimitada';
  }
  return 'Sin reentrada';
}

export function occupancyAlertLabel(percent: number): string | null {
  if (percent >= 95) {
    return 'Crítico ≥95 %';
  }
  if (percent >= 85) {
    return 'Aviso 85 %';
  }
  return null;
}

export interface ZoneOccupancy {
  zone_id: string;
  name: string;
  code: string;
  color_hex: string;
  current_inside: number;
  capacity: number;
  percent: number;
}

export interface TimelineBucket {
  bucket: string;
  granted: number;
  rejected: number;
}

export interface GateThroughput {
  gate_id: string;
  name: string;
  code: string;
  granted: number;
  rejected: number;
  total: number;
}

export interface SecurityAlert {
  id: string;
  kind: string;
  severity: string;
  message: string;
  zone_id?: string;
  ticket_id?: string;
  created_at: string;
}

export interface GateBottleneck {
  gate_id: string;
  gate_name: string;
  gate_code: string;
  reason: string;
  scans: number;
  rejections: number;
  paused_attempts: number;
  alternative_gate_id?: string;
  alternative_gate_name?: string;
  alternative_gate_code?: string;
  recommendation: string;
}

export interface LiveMetrics {
  event_id: string;
  generated_at: string;
  zones: ZoneOccupancy[];
  timeline: TimelineBucket[];
  rejections: Record<string, number>;
  gates: GateThroughput[];
  bottlenecks?: GateBottleneck[];
  alerts: SecurityAlert[];
  recent_scans: AccessLog[];
}

export interface ObservabilitySummary {
  validationLatencyMs: {
    p50: number;
    p95: number;
    p99: number;
    lastMs: number;
  };
  validationsTotal: number;
  rejectionsTotal: number;
  rejectionRatePct: number;
  sseActiveConnections: number;
  uptimeSeconds: number;
}

export interface RushSummary {
  granted: number;
  rejected_already_used: number;
  rejected_expired_qr: number;
  rejected_wrong_zone: number;
  rejected_revoked: number;
  rejected_invalid_qr: number;
  rejected_capacity_full: number;
  duration_ms: number;
  total: number;
}

export interface LiveStreamEvent {
  type:
    | 'access_validated'
    | 'capacity_updated'
    | 'security_alert'
    | 'alert_created'
    | 'alert_updated'
    | 'alert_resolved'
    | 'gate_status_changed'
    | 'ticket_revoked'
    | 'gate_bottleneck'
    | 'heartbeat'
    | string;
  event_id: string;
  timestamp: string;
  payload: Record<string, unknown>;
}

export type FraudAlertType = 'repeated_expired_qr' | 'repeated_duplicate_attempt' | 'gate_rejection_burst';
export type FraudAlertSeverity = 'medium' | 'high';
export type FraudAlertStatus = 'open' | 'resolved';

export interface FraudAlert {
  id: string;
  eventId: string;
  ticketId: string | null;
  gateId: string | null;
  alertType: FraudAlertType | string;
  severity: FraudAlertSeverity | string;
  title: string;
  description: string;
  occurrences: number;
  status: FraudAlertStatus | string;
  actionTaken: string | null;
  createdAt: string;
  updatedAt: string;
  resolvedAt: string | null;
  resolvedByUserId: string | null;
}

export const FRAUD_ALERT_LABEL: Record<string, string> = {
  repeated_expired_qr: 'QR caducado repetido',
  repeated_duplicate_attempt: 'Intento duplicado repetido',
  gate_rejection_burst: 'Ráfaga de rechazos en puerta',
};

export function normalizeFraudAlert(raw: Record<string, unknown> | FraudAlert): FraudAlert {
  const item = raw as Record<string, unknown>;
  return {
    id: String(item['id'] ?? ''),
    eventId: String(item['eventId'] ?? item['event_id'] ?? ''),
    ticketId: (item['ticketId'] ?? item['ticket_id'] ?? null) as string | null,
    gateId: (item['gateId'] ?? item['gate_id'] ?? null) as string | null,
    alertType: String(item['alertType'] ?? item['alert_type'] ?? item['kind'] ?? ''),
    severity: String(item['severity'] ?? 'medium'),
    title: String(item['title'] ?? FRAUD_ALERT_LABEL[String(item['alertType'] ?? item['kind'] ?? '')] ?? 'Alerta de seguridad'),
    description: String(item['description'] ?? item['message'] ?? ''),
    occurrences: Number(item['occurrences'] ?? 1),
    status: String(item['status'] ?? 'open'),
    actionTaken: (item['actionTaken'] ?? item['action_taken'] ?? null) as string | null,
    createdAt: String(item['createdAt'] ?? item['created_at'] ?? ''),
    updatedAt: String(item['updatedAt'] ?? item['updated_at'] ?? item['createdAt'] ?? item['created_at'] ?? ''),
    resolvedAt: (item['resolvedAt'] ?? item['resolved_at'] ?? null) as string | null,
    resolvedByUserId: (item['resolvedByUserId'] ?? item['resolved_by_user_id'] ?? null) as string | null,
  };
}

export const REJECTION_LABEL: Record<string, string> = {
  rejected_expired_qr: 'QR caducado',
  rejected_already_used: 'Ya usado',
  rejected_wrong_zone: 'Zona incorrecta',
  rejected_revoked: 'Revocado',
  rejected_invalid_qr: 'QR inválido',
  rejected_capacity_full: 'Aforo completo',
  rejected_gate_paused: 'Puerta pausada',
  rejected_reentry_not_allowed: 'Reentrada no permitida',
  rejected_reentry_limit: 'Límite de reentradas',
};

export interface AuditRow {
  id: string;
  eventId: string;
  ticketId: string | null;
  holderName: string;
  holderEmail: string;
  zoneName: string;
  zoneCode: string;
  gateId: string;
  gateName: string;
  gateCode: string;
  operatorId: string | null;
  operatorName: string;
  action: AccessAction;
  result: string;
  reason: string;
  scannedAt: string;
}

export interface WebhookDelivery {
  id: string;
  eventId: string;
  idempotencyKey: string;
  providerName: string;
  payloadSha256: string;
  ticketsSynced: number;
  status: string;
  receivedAt: string;
}

export interface WebhookSyncResult {
  delivery: WebhookDelivery;
  replayed: boolean;
  tickets: Ticket[];
}

export function occupancyTone(percent: number): 'normal' | 'amber' | 'red' {
  if (percent >= 95) {
    return 'red';
  }
  if (percent >= 85) {
    return 'amber';
  }
  return 'normal';
}

export type TransferStatus = 'pending' | 'accepted' | 'cancelled' | 'expired';

export interface TicketTransfer {
  id: string;
  ticketId: string;
  fromUserId: string | null;
  fromHolderName: string;
  fromHolderEmail: string;
  toHolderName: string;
  toEmail: string;
  status: TransferStatus;
  expiresAt: string;
  createdAt: string;
  acceptedAt: string | null;
  acceptedByUserId: string | null;
  previousSecretFingerprint: string | null;
  newSecretFingerprint: string | null;
  token?: string;
  transferUrl?: string;
}

export interface TransferPreview extends TicketTransfer {
  eventName: string;
  venueName: string;
  city: string;
  zoneName: string;
  zoneCode: string;
  seatLabel: string | null;
  ticketStatus: TicketStatus;
  holderName: string;
  holderEmail: string;
}

export interface EventTransfer extends TicketTransfer {
  ticketStatus: TicketStatus;
  seatLabel: string | null;
  zoneName: string;
  zoneCode: string;
  externalRef: string | null;
}

export const TRANSFER_STATUS_LABEL: Record<TransferStatus, string> = {
  pending: 'Pendiente',
  accepted: 'Aceptada',
  cancelled: 'Cancelada',
  expired: 'Caducada',
};

export interface MagicLinkResponse {
  token: string;
  url: string;
  expiresAt: string;
}

export interface MagicPassResponse {
  ticket: TicketPass;
  expiresAt: string;
  revoked: boolean;
}
