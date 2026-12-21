import { DatePipe } from '@angular/common';
import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { BrnButton } from '@spartan-ng/brain/button';
import { BrnInput } from '@spartan-ng/brain/input';
import { BrnSwitch, BrnSwitchThumb } from '@spartan-ng/brain/switch';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { CatalogService } from '../core/catalog.service';
import {
  AccessLog,
  EVENT_STATUS_LABEL,
  EventItem,
  Gate,
  QrToken,
  TICKET_STATUS_LABEL,
  Ticket,
  Zone,
} from '../core/models';
import { OccupancyChart } from './occupancy-chart';

@Component({
  selector: 'app-event-detail',
  imports: [DatePipe, FormsModule, RouterLink, BrnButton, BrnInput, BrnSwitch, BrnSwitchThumb, OccupancyChart],
  template: `
    <a routerLink="/eventos" class="back-link">← Eventos</a>
    @if (event(); as ev) {
      <section class="page-head">
        <div>
          <p class="eyebrow">{{ statusLabel(ev) }} · {{ ev.city }}</p>
          <h1>{{ ev.name }}</h1>
          <p class="muted">{{ ev.venueName }} · {{ ev.startsAt | date: 'd MMM y, HH:mm' }}</p>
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
              <div class="switch-row">
                <span>Reentrada</span>
                <brn-switch [checked]="zoneForm.allowReentry" (checkedChange)="zoneForm.allowReentry = $event" aria-label="Permitir reentrada">
                  <brn-switch-thumb />
                </brn-switch>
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
                  <small>{{ zone.code }} · aforo {{ zone.capacity }}</small>
                </div>
                @if (auth.isOrganizer()) {
                  <div class="switch-row">
                    <span>Reentrada</span>
                    <brn-switch [checked]="zone.allowReentry" (checkedChange)="toggleReentry(zone, $event)" aria-label="Permitir reentrada">
                      <brn-switch-thumb />
                    </brn-switch>
                  </div>
                } @else {
                  <small>{{ zone.allowReentry ? 'Reentrada sí' : 'Sin reentrada' }}</small>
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
                      <button type="button" class="ghost-btn" (click)="showQr(ticket)">QR</button>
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

      @if (qr(); as token) {
        <section class="card qr-card">
          <h2>Pase rotativo</h2>
          <p class="muted">Caduca en {{ token.stepSeconds }} s · válido hasta {{ token.validUntil | date: 'HH:mm:ss' }}</p>
          <code>{{ token.payload }}</code>
        </section>
      }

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
export class EventDetailPage implements OnInit, OnDestroy {
  readonly auth = inject(AuthService);
  private readonly catalog = inject(CatalogService);
  private readonly route = inject(ActivatedRoute);

  readonly event = signal<EventItem | null>(null);
  readonly zones = signal<Zone[]>([]);
  readonly gates = signal<Gate[]>([]);
  readonly tickets = signal<Ticket[]>([]);
  readonly logs = signal<AccessLog[]>([]);
  readonly qr = signal<QrToken | null>(null);
  private qrTimer: number | null = null;
  private activeTicket: Ticket | null = null;

  zoneForm = { name: '', code: '', capacity: 100, colorHex: '#22D3EE', allowReentry: false };
  gateForm = { name: '', code: '', zoneId: '' };
  ticketForm = { holderName: '', holderEmail: '', seatLabel: '', zoneId: '' };

  async ngOnInit(): Promise<void> {
    const id = this.route.snapshot.paramMap.get('id');
    if (!id) {
      return;
    }
    await this.reload(id);
  }

  ngOnDestroy(): void {
    this.stopQr();
  }

  statusLabel(event: EventItem): string {
    return EVENT_STATUS_LABEL[event.status];
  }

  ticketLabel(ticket: Ticket): string {
    return TICKET_STATUS_LABEL[ticket.status];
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
      await this.catalog.createZone(eventId, this.zoneForm);
      toast.success('Zona creada');
      this.zoneForm = { name: '', code: '', capacity: 100, colorHex: '#22D3EE', allowReentry: false };
      await this.reload();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async toggleReentry(zone: Zone, allowReentry: boolean): Promise<void> {
    try {
      await this.catalog.updateZone(zone.id, { ...zone, allowReentry });
      toast.success(allowReentry ? 'Reentrada activada' : 'Reentrada desactivada');
      await this.reload();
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

  async showQr(ticket: Ticket): Promise<void> {
    this.activeTicket = ticket;
    await this.refreshQr();
    this.stopQr();
    this.qrTimer = window.setInterval(() => void this.refreshQr(), 5000);
  }

  private async refreshQr(): Promise<void> {
    if (!this.activeTicket) {
      return;
    }
    try {
      this.qr.set(await this.catalog.qrToken(this.activeTicket.id));
    } catch (err) {
      toast.error(apiErrorMessage(err));
      this.stopQr();
    }
  }

  private stopQr(): void {
    if (this.qrTimer !== null) {
      window.clearInterval(this.qrTimer);
      this.qrTimer = null;
    }
  }
}
