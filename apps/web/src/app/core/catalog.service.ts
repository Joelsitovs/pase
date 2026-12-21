import { Injectable, inject } from '@angular/core';
import { ApiClient } from './api';
import {
  AccessAction,
  AccessLog,
  AuditRow,
  EventItem,
  EventTransfer,
  FraudAlert,
  Gate,
  GateSnapshot,
  OfflineScanInput,
  OfflineScanResult,
  QrToken,
  LiveMetrics,
  ObservabilitySummary,
  RushSummary,
  SearchCatalog,
  Ticket,
  TicketPass,
  TicketTransfer,
  TransferPreview,
  ValidationResponse,
  WebhookDelivery,
  WebhookSyncResult,
  Zone,
  MagicLinkResponse,
  MagicPassResponse,
  normalizeFraudAlert,
} from './models';

@Injectable({ providedIn: 'root' })
export class CatalogService {
  private readonly api = inject(ApiClient);

  listEvents(): Promise<EventItem[]> {
    return this.api.get<EventItem[]>('/api/v1/events');
  }

  getEvent(id: string): Promise<EventItem> {
    return this.api.get<EventItem>(`/api/v1/events/${id}`);
  }

  createEvent(body: Partial<EventItem>): Promise<EventItem> {
    return this.api.post<EventItem>('/api/v1/events', body);
  }

  listZones(eventId: string): Promise<Zone[]> {
    return this.api.get<Zone[]>(`/api/v1/events/${eventId}/zones`);
  }

  createZone(eventId: string, body: Partial<Zone>): Promise<Zone> {
    return this.api.post<Zone>(`/api/v1/events/${eventId}/zones`, body);
  }

  updateZone(id: string, body: Partial<Zone>): Promise<Zone> {
    return this.api.patch<Zone>(`/api/v1/zones/${id}`, body);
  }

  listGates(eventId: string): Promise<Gate[]> {
    return this.api.get<Gate[]>(`/api/v1/events/${eventId}/gates`);
  }

  createGate(eventId: string, body: Partial<Gate>): Promise<Gate> {
    return this.api.post<Gate>(`/api/v1/events/${eventId}/gates`, body);
  }

  updateGate(id: string, body: Partial<Gate>): Promise<Gate> {
    return this.api.patch<Gate>(`/api/v1/gates/${id}`, body);
  }

  listTickets(eventId: string): Promise<Ticket[]> {
    return this.api.get<Ticket[]>(`/api/v1/events/${eventId}/tickets`);
  }

  issueTicket(eventId: string, body: Partial<Ticket>): Promise<Ticket> {
    return this.api.post<Ticket>(`/api/v1/events/${eventId}/tickets`, body);
  }

  revokeTicket(id: string): Promise<Ticket> {
    return this.api.post<Ticket>(`/api/v1/tickets/${id}/revoke`);
  }

  listMyTickets(): Promise<TicketPass[]> {
    return this.api.get<TicketPass[]>('/api/v1/tickets/mine');
  }

  getTicket(id: string): Promise<Ticket> {
    return this.api.get<Ticket>(`/api/v1/tickets/${id}`);
  }

  async qrToken(id: string): Promise<QrToken> {
    const raw = await this.api.get<Record<string, unknown>>(`/api/v1/tickets/${id}/qr-token`);
    return {
      payload: String(raw['payload'] ?? ''),
      step: Number(raw['step'] ?? 0),
      validUntil: String(raw['validUntil'] ?? raw['valid_until'] ?? ''),
      stepSeconds: Number(raw['stepSeconds'] ?? raw['step_seconds'] ?? 15),
      serverTime: String(raw['serverTime'] ?? raw['server_time'] ?? ''),
    };
  }

  listVisibleGates(): Promise<GateSnapshot[]> {
    return this.api.get<GateSnapshot[]>('/api/v1/gates');
  }

  getGate(id: string): Promise<GateSnapshot> {
    return this.api.get<GateSnapshot>(`/api/v1/gates/${id}`);
  }

  validateGate(gateId: string, payload: string, action?: AccessAction): Promise<ValidationResponse> {
    return this.api.post<ValidationResponse>(`/api/v1/gates/${gateId}/validate`, {
      payload,
      ...(action ? { action } : {}),
    });
  }

  syncOffline(gateId: string, scans: OfflineScanInput[]): Promise<{ results: OfflineScanResult[] }> {
    return this.api.post<{ results: OfflineScanResult[] }>(`/api/v1/gates/${gateId}/sync-offline`, scans);
  }

  listLogs(eventId: string): Promise<AccessLog[]> {
    return this.api.get<AccessLog[]>(`/api/v1/events/${eventId}/access-logs`);
  }

  search(): Promise<SearchCatalog> {
    return this.api.get<SearchCatalog>('/api/v1/search');
  }

  metrics(eventId: string): Promise<LiveMetrics> {
    return this.api.get<LiveMetrics>(`/api/v1/events/${eventId}/metrics`);
  }

  observabilitySummary(): Promise<ObservabilitySummary> {
    return this.api.get<ObservabilitySummary>('/api/v1/observability/summary');
  }

  simulateRush(eventId: string): Promise<RushSummary> {
    return this.api.post<RushSummary>(`/api/v1/events/${eventId}/simulate-rush`);
  }

  demoStatus(): Promise<{ enabled: boolean; demo_mode: boolean }> {
    return this.api.get<{ enabled: boolean; demo_mode: boolean }>('/api/v1/demo/status');
  }

  demoReset(): Promise<{ ok: boolean }> {
    return this.api.post<{ ok: boolean }>('/api/v1/demo/reset');
  }

  expiredToken(ticketId: string): Promise<{ payload: string }> {
    return this.api.get<{ payload: string }>(`/api/v1/demo/tickets/${ticketId}/expired-token`);
  }

  listAudit(eventId: string, filters?: { result?: string; gateId?: string }): Promise<AuditRow[]> {
    const params = new URLSearchParams();
    if (filters?.result) {
      params.set('result', filters.result);
    }
    if (filters?.gateId) {
      params.set('gate_id', filters.gateId);
    }
    const query = params.toString();
    return this.api.get<AuditRow[]>(`/api/v1/events/${eventId}/audit${query ? `?${query}` : ''}`);
  }

  async exportAuditCsv(eventId: string, filters?: { result?: string; gateId?: string }): Promise<Blob> {
    const params = new URLSearchParams();
    if (filters?.result) {
      params.set('result', filters.result);
    }
    if (filters?.gateId) {
      params.set('gate_id', filters.gateId);
    }
    const query = params.toString();
    const response = await fetch(`/api/v1/events/${eventId}/audit/export.csv${query ? `?${query}` : ''}`, {
      credentials: 'include',
    });
    if (!response.ok) {
      throw new Error('No se pudo exportar la auditoría');
    }
    return response.blob();
  }

  listWebhooks(eventId: string): Promise<WebhookDelivery[]> {
    return this.api.get<WebhookDelivery[]>(`/api/v1/events/${eventId}/webhooks`);
  }

  simulateWebhook(eventId: string, idempotencyKey?: string): Promise<WebhookSyncResult> {
    return this.api.post<WebhookSyncResult>(`/api/v1/events/${eventId}/webhooks/simulate`, {
      ...(idempotencyKey ? { idempotencyKey } : {}),
    });
  }

  createTransfer(ticketId: string, body: { toHolderName: string; toEmail: string }): Promise<TicketTransfer> {
    return this.api.post<TicketTransfer>(`/api/v1/tickets/${ticketId}/transfers`, body);
  }

  listTicketTransfers(ticketId: string): Promise<TicketTransfer[]> {
    return this.api.get<TicketTransfer[]>(`/api/v1/tickets/${ticketId}/transfers`);
  }

  cancelTransfer(ticketId: string, transferId: string): Promise<TicketTransfer> {
    return this.api.post<TicketTransfer>(`/api/v1/tickets/${ticketId}/transfers/${transferId}/cancel`);
  }

  previewTransfer(token: string): Promise<TransferPreview> {
    return this.api.get<TransferPreview>(`/api/v1/transfers/${token}`);
  }

  acceptTransfer(token: string): Promise<TransferPreview> {
    return this.api.post<TransferPreview>(`/api/v1/transfers/${token}/accept`);
  }

  listEventTransfers(eventId: string): Promise<EventTransfer[]> {
    return this.api.get<EventTransfer[]>(`/api/v1/events/${eventId}/transfers`);
  }

  async listAlerts(eventId: string): Promise<FraudAlert[]> {
    const raw = await this.api.get<Array<Record<string, unknown>>>(`/api/v1/events/${eventId}/alerts`);
    return raw.map((item) => normalizeFraudAlert(item));
  }

  async resolveAlert(eventId: string, alertId: string, actionTaken?: string): Promise<FraudAlert> {
    const raw = await this.api.post<Record<string, unknown>>(`/api/v1/events/${eventId}/alerts/${alertId}/resolve`, {
      ...(actionTaken ? { actionTaken } : {}),
    });
    return normalizeFraudAlert(raw);
  }

  pauseGate(gateId: string, reason?: string): Promise<Gate> {
    return this.api.post<Gate>(`/api/v1/gates/${gateId}/pause`, reason ? { reason } : {});
  }

  resumeGate(gateId: string): Promise<Gate> {
    return this.api.post<Gate>(`/api/v1/gates/${gateId}/resume`, {});
  }

  createMagicLink(ticketId: string): Promise<MagicLinkResponse> {
    return this.api.post<MagicLinkResponse>(`/api/v1/tickets/${ticketId}/magic-link`);
  }

  magicPass(token: string): Promise<MagicPassResponse> {
    return this.api.get<MagicPassResponse>(`/api/v1/pass/magic/${encodeURIComponent(token)}`);
  }

  async magicQrToken(token: string): Promise<QrToken> {
    const raw = await this.api.get<Record<string, unknown>>(`/api/v1/pass/magic/${encodeURIComponent(token)}/qr-token`);
    return {
      payload: String(raw['payload'] ?? ''),
      step: Number(raw['step'] ?? 0),
      validUntil: String(raw['validUntil'] ?? raw['valid_until'] ?? ''),
      stepSeconds: Number(raw['stepSeconds'] ?? raw['step_seconds'] ?? 15),
      serverTime: String(raw['serverTime'] ?? raw['server_time'] ?? ''),
    };
  }

  async downloadReceipt(ticketId: string): Promise<Blob> {
    const response = await fetch(`/api/v1/tickets/${ticketId}/receipt.pdf`, { credentials: 'include' });
    if (!response.ok) {
      throw new Error('No se pudo descargar el comprobante');
    }
    return response.blob();
  }

  async downloadMagicReceipt(token: string): Promise<Blob> {
    const response = await fetch(`/api/v1/pass/magic/${encodeURIComponent(token)}/receipt.pdf`);
    if (!response.ok) {
      throw new Error('No se pudo descargar el comprobante');
    }
    return response.blob();
  }
}
