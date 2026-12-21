import { DatePipe } from '@angular/common';
import { Component, OnInit, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { BrnButton } from '@spartan-ng/brain/button';
import { BrnInput } from '@spartan-ng/brain/input';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { CatalogService } from '../core/catalog.service';
import {
  AccessLog,
  EVENT_STATUS_LABEL,
  EventItem,
  Gate,
  TICKET_STATUS_LABEL,
  Ticket,
  Zone,
  reentryPolicyLabel,
} from '../core/models';
import { absoluteAppUrl, saveBlob } from '../core/receipt';
import { OccupancyChart } from './occupancy-chart';

@Component({
  selector: 'app-event-detail',
  imports: [DatePipe, FormsModule, RouterLink, BrnButton, BrnInput, OccupancyChart],
  template: `
    <a routerLink="/eventos" class="back-link">← Eventos</a>
    @if (event(); as ev) {
      <section class="page-head">
        <div>
          <p class="eyebrow">{{ statusLabel(ev) }} · {{ ev.city }}</p>
          <h1>{{ ev.name }}</h1>
          <p class="muted">{{ ev.venueName }} · {{ ev.startsAt | date: 'd MMM y, HH:mm' }}</p>
        </div>
        <div class="row-actions">
          @if (!auth.isAttendee()) {
            <a class="ghost-btn" [routerLink]="['/events', ev.id, 'live']">Ver en directo</a>
          }
          @if (auth.isOrganizer()) {
            <a class="ghost-btn" [routerLink]="['/events', ev.id, 'audit']">Auditoría</a>
          }
        </div>
      </section>

      @defer (on viewport) {
        <section class="card">
          <h2>Ocupación por zona</h2>
          <app-occupancy-chart [zones]="zones()" [tickets]="tickets()" />
        </section>
      } @placeholder {
        <section class="card muted">Cargando gráfica de aforo…</section>
      }

      <div class="split">
        <section class="card">
          <div class="section-head">
            <h2>Zonas</h2>
          </div>
          @if (auth.isOrganizer()) {
            <form class="inline-form" (ngSubmit)="createZone()">
              <input brnInput name="zname" placeholder="Nombre" [(ngModel)]="zoneForm.name" required />
              <input brnInput name="zcode" placeholder="Código" [(ngModel)]="zoneForm.code" required />
              <input brnInput name="zcap" type="number" placeholder="Aforo" [(ngModel)]="zoneForm.capacity" required />
              <input brnInput name="zcolor" type="color" [(ngModel)]="zoneForm.colorHex" />
              <div class="zone-policy-edit">
                <select name="zpolicy" [(ngModel)]="zoneForm.reentryPolicy" aria-label="Política de reentrada">
                  <option value="none">Sin reentrada</option>
                  <option value="limited">Hasta N reentradas</option>
                  <option value="unlimited">Ilimitada</option>
                </select>
                @if (zoneForm.reentryPolicy === 'limited') {
                  <input brnInput name="zmax" type="number" min="1" placeholder="Máx. reentradas" [(ngModel)]="zoneForm.maxReentries" />
                }
              </div>
              <button brnButton class="primary-btn" type="submit">Añadir zona</button>
            </form>
          }
          <ul class="stack-list">
            @for (zone of zones(); track zone.id) {
              <li>
                <span class="swatch" [style.background]="zone.colorHex"></span>
                <div>
                  <strong>{{ zone.name }}</strong>
                  <small>{{ zone.code }} · aforo {{ zone.capacity }} · {{ policyLabel(zone) }}</small>
                </div>
                @if (auth.isOrganizer()) {
                  <div class="zone-policy-edit">
                    <select [ngModel]="zone.reentryPolicy" (ngModelChange)="updatePolicy(zone, $event, zone.maxReentries || 1)" [attr.aria-label]="'Política de reentrada de ' + zone.name">
                      <option value="none">Sin reentrada</option>
                      <option value="limited">Hasta N reentradas</option>
                      <option value="unlimited">Ilimitada</option>
                    </select>
                    @if (zone.reentryPolicy === 'limited') {
                      <input brnInput type="number" min="1" [ngModel]="zone.maxReentries" (ngModelChange)="updatePolicy(zone, 'limited', $event)" aria-label="Máximo de reentradas" />
                    }
                  </div>
                } @else {
                  <small>{{ policyLabel(zone) }}</small>
                }
              </li>
            }
          </ul>
        </section>

        @if (!auth.isAttendee()) {
          <section class="card">
            <h2>Puertas</h2>
            @if (auth.isOrganizer()) {
              <form class="inline-form" (ngSubmit)="createGate()">
                <input brnInput name="gname" placeholder="Nombre" [(ngModel)]="gateForm.name" required />
                <input brnInput name="gcode" placeholder="Código" [(ngModel)]="gateForm.code" required />
                <select name="gzone" [(ngModel)]="gateForm.zoneId">
                  @for (zone of zones(); track zone.id) {
                    <option [value]="zone.id">{{ zone.name }}</option>
                  }
                </select>
                <button brnButton class="primary-btn" type="submit">Añadir puerta</button>
              </form>
            }
            <ul class="stack-list">
              @for (gate of gates(); track gate.id) {
                <li>
                  <div>
                    <strong>{{ gate.name }}</strong>
                    <small>{{ gate.code }} · {{ zoneName(gate.zoneId) }}</small>
                  </div>
                  <span class="status" [attr.data-status]="gate.status">{{ gate.status === 'active' ? 'Activa' : 'Pausa' }}</span>
                  @if (auth.isOrganizer()) {
                    <button type="button" class="ghost-btn" (click)="toggleGate(gate)">
                      {{ gate.status === 'active' ? 'Pausar' : 'Activar' }}
                    </button>
                  }
                </li>
              }
            </ul>
          </section>
        }
      </div>

      <section class="card">
        <h2>Billetes</h2>
        @if (auth.isOrganizer()) {
          <form class="inline-form" (ngSubmit)="issue()">
            <input brnInput name="hname" placeholder="Nombre" [(ngModel)]="ticketForm.holderName" required />
            <input brnInput name="hemail" placeholder="Correo" [(ngModel)]="ticketForm.holderEmail" required />
            <input brnInput name="hseat" placeholder="Asiento" [(ngModel)]="ticketForm.seatLabel" />
            <select name="hzone" [(ngModel)]="ticketForm.zoneId">
              @for (zone of zones(); track zone.id) {
                <option [value]="zone.id">{{ zone.name }}</option>
              }
            </select>
            <button brnButton class="primary-btn" type="submit">Emitir billete</button>
          </form>
        }
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Titular</th>
                <th>Zona</th>
                <th>Estado</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              @for (ticket of tickets(); track ticket.id) {
                <tr>
                  <td>
                    <strong>{{ ticket.holderName }}</strong>
                    <small>{{ ticket.holderEmail }}</small>
                  </td>
                  <td>{{ zoneName(ticket.zoneId) }}</td>
                  <td><span class="status" [attr.data-status]="ticket.status">{{ ticketLabel(ticket) }}</span></td>
                  <td class="row-actions">
                    @if (ticket.status !== 'revoked' && (auth.isOrganizer() || auth.isAttendee())) {
                      <a class="ghost-btn" [routerLink]="['/pass', ticket.id]">QR</a>
                      <button type="button" class="ghost-btn" (click)="openMagicLink(ticket)">Enlace mágico</button>
                      <button type="button" class="ghost-btn" (click)="downloadPdf(ticket)">Descargar PDF</button>
                    }
                    @if (auth.isOrganizer() && ticket.status !== 'revoked') {
                      <button type="button" class="ghost-btn danger" (click)="revoke(ticket)">Revocar</button>
                    }
                  </td>
                </tr>
              }
            </tbody>
          </table>
        </div>
      </section>

      @if (!auth.isAttendee()) {
        <section class="card">
          <h2>Últimos accesos</h2>
          <ul class="stack-list">
            @for (log of logs(); track log.id) {
              <li>
                <div>
                  <strong>{{ log.result }}</strong>
                  <small>{{ log.reason }}</small>
                </div>
                <small>{{ log.scannedAt | date: 'HH:mm:ss' }}</small>
              </li>
            } @empty {
              <li class="muted">Todavía no hay lecturas.</li>
            }
          </ul>
        </section>
      }
    }
  `,
})
export class EventDetailPage implements OnInit {
  readonly auth = inject(AuthService);
  private readonly catalog = inject(CatalogService);
  private readonly route = inject(ActivatedRoute);

  readonly event = signal<EventItem | null>(null);
  readonly zones = signal<Zone[]>([]);
  readonly gates = signal<Gate[]>([]);
  readonly tickets = signal<Ticket[]>([]);
  readonly logs = signal<AccessLog[]>([]);
  zoneForm = { name: '', code: '', capacity: 100, colorHex: '#09090B', reentryPolicy: 'none' as Zone['reentryPolicy'], maxReentries: 1 };
  gateForm = { name: '', code: '', zoneId: '' };
  ticketForm = { holderName: '', holderEmail: '', seatLabel: '', zoneId: '' };

  async ngOnInit(): Promise<void> {
    const id = this.route.snapshot.paramMap.get('id');
    if (!id) {
      return;
    }
    await this.reload(id);
  }

  statusLabel(event: EventItem): string {
    return EVENT_STATUS_LABEL[event.status];
  }

  ticketLabel(ticket: Ticket): string {
    return TICKET_STATUS_LABEL[ticket.status];
  }

  policyLabel(zone: Zone): string {
    return reentryPolicyLabel(zone);
  }

  zoneName(id: string): string {
    return this.zones().find((z) => z.id === id)?.name ?? '—';
  }

  async reload(id = this.event()?.id): Promise<void> {
    if (!id) {
      return;
    }
    try {
      const event = await this.catalog.getEvent(id);
      this.event.set(event);
      const [zones, tickets] = await Promise.all([this.catalog.listZones(id), this.catalog.listTickets(id)]);
      this.zones.set(zones);
      this.tickets.set(tickets);
      if (!this.gateForm.zoneId && zones[0]) {
        this.gateForm.zoneId = zones[0].id;
      }
      if (!this.ticketForm.zoneId && zones[0]) {
        this.ticketForm.zoneId = zones[0].id;
      }
      if (!this.auth.isAttendee()) {
        const [gates, logs] = await Promise.all([this.catalog.listGates(id), this.catalog.listLogs(id)]);
        this.gates.set(gates);
        this.logs.set(logs);
      }
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async createZone(): Promise<void> {
    const eventId = this.event()?.id;
    if (!eventId) {
      return;
    }
    try {
      await this.catalog.createZone(eventId, {
        ...this.zoneForm,
        allowReentry: this.zoneForm.reentryPolicy !== 'none',
        maxReentries: this.zoneForm.reentryPolicy === 'limited' ? Number(this.zoneForm.maxReentries) || 1 : 0,
      });
      toast.success('Zona creada');
      this.zoneForm = { name: '', code: '', capacity: 100, colorHex: '#09090B', reentryPolicy: 'none', maxReentries: 1 };
      await this.reload();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async updatePolicy(zone: Zone, reentryPolicy: Zone['reentryPolicy'], maxReentries: number): Promise<void> {
    try {
      const limitedMax = reentryPolicy === 'limited' ? Math.max(1, Number(maxReentries) || 1) : 0;
      await this.catalog.updateZone(zone.id, {
        name: zone.name,
        code: zone.code,
        capacity: zone.capacity,
        colorHex: zone.colorHex,
        reentryPolicy,
        maxReentries: limitedMax,
        allowReentry: reentryPolicy !== 'none',
      });
      toast.success('Política de reentrada actualizada');
      await this.reload();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async openMagicLink(ticket: Ticket): Promise<void> {
    try {
      const link = await this.catalog.createMagicLink(ticket.id);
      const url = absoluteAppUrl(link.url);
      try {
        await navigator.clipboard.writeText(url);
        toast.success('Enlace mágico copiado');
      } catch {
        toast.message(url);
      }
      window.open(url, '_blank', 'noopener');
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async downloadPdf(ticket: Ticket): Promise<void> {
    try {
      const blob = await this.catalog.downloadReceipt(ticket.id);
      saveBlob(blob, `comprobante-${ticket.externalRef || ticket.id}.pdf`);
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async createGate(): Promise<void> {
    const eventId = this.event()?.id;
    if (!eventId) {
      return;
    }
    try {
      await this.catalog.createGate(eventId, { ...this.gateForm, status: 'active' });
      toast.success('Puerta creada');
      this.gateForm = { name: '', code: '', zoneId: this.zones()[0]?.id ?? '' };
      await this.reload();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async toggleGate(gate: Gate): Promise<void> {
    try {
      await this.catalog.updateGate(gate.id, { ...gate, status: gate.status === 'active' ? 'paused' : 'active' });
      toast.success('Estado de puerta actualizado');
      await this.reload();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async issue(): Promise<void> {
    const eventId = this.event()?.id;
    if (!eventId) {
      return;
    }
    try {
      await this.catalog.issueTicket(eventId, this.ticketForm);
      toast.success('Billete emitido');
      this.ticketForm = { holderName: '', holderEmail: '', seatLabel: '', zoneId: this.zones()[0]?.id ?? '' };
      await this.reload();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async revoke(ticket: Ticket): Promise<void> {
    try {
      await this.catalog.revokeTicket(ticket.id);
      toast.success('Billete revocado');
      await this.reload();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }
}
