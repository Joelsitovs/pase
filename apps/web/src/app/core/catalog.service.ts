import { Injectable, inject } from '@angular/core';
import { ApiClient } from './api';
import { AccessLog, EventItem, Gate, QrToken, SearchCatalog, Ticket, Zone } from './models';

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

  qrToken(id: string): Promise<QrToken> {
    return this.api.get<QrToken>(`/api/v1/tickets/${id}/qr-token`);
  }

  listLogs(eventId: string): Promise<AccessLog[]> {
    return this.api.get<AccessLog[]>(`/api/v1/events/${eventId}/access-logs`);
  }

  search(): Promise<SearchCatalog> {
    return this.api.get<SearchCatalog>('/api/v1/search');
  }
}
