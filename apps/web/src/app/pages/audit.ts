import { DatePipe } from '@angular/common';
import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { CatalogService } from '../core/catalog.service';
import { EventChromeService } from '../core/event-chrome.service';
import { ACCESS_RESULT_LABEL, AuditRow, EventItem, EventTransfer, Gate, TRANSFER_STATUS_LABEL, WebhookDelivery } from '../core/models';

@Component({
  selector: 'app-audit',
  imports: [DatePipe, FormsModule, RouterLink],
  template: `
    <section class="page-head">
      <div>
        <p class="eyebrow">Cumplimiento</p>
        <h1>Auditoría e Integraciones</h1>
        <p class="muted">Lecturas de acceso, exportación CSV y sincronización firmada con ticketeras externas.</p>
      </div>
      @if (event(); as ev) {
        <a class="ghost-btn" [routerLink]="['/eventos', ev.id]">Ficha del evento</a>
      }
    </section>

    <section class="card">
      <div class="section-head">
        <h2>Auditoría de accesos</h2>
        <button type="button" class="primary-btn" [disabled]="busy() || !event()" (click)="exportCsv()">Exportar CSV</button>
      </div>
      <div class="toolbar audit-filters">
        <label>
          Evento
          <select [ngModel]="event()?.id ?? ''" (ngModelChange)="changeEvent($event)">
            @for (item of events(); track item.id) {
              <option [value]="item.id">{{ item.name }} · {{ item.city }}</option>
            }
          </select>
        </label>
        <label>
          Resultado
          <select [ngModel]="resultFilter()" (ngModelChange)="setResult($event)">
            <option value="">Todos</option>
            <option value="granted">Concedido</option>
            <option value="rejected_expired_qr">QR caducado</option>
            <option value="rejected_already_used">Ya usado</option>
            <option value="rejected_wrong_zone">Zona incorrecta</option>
            <option value="rejected_revoked">Revocado</option>
            <option value="rejected_invalid_qr">QR inválido</option>
            <option value="rejected_capacity_full">Aforo completo</option>
          </select>
        </label>
        <label>
          Puerta
          <select [ngModel]="gateFilter()" (ngModelChange)="setGate($event)">
            <option value="">Todas</option>
            @for (gate of gates(); track gate.id) {
              <option [value]="gate.id">{{ gate.name }}</option>
            }
          </select>
        </label>
      </div>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Titular</th>
              <th>Zona</th>
              <th>Puerta</th>
              <th>Operario</th>
              <th>Acción</th>
              <th>Resultado</th>
              <th>Motivo</th>
              <th>Hora</th>
            </tr>
          </thead>
          <tbody>
            @for (row of rows(); track row.id) {
              <tr>
                <td>
                  <strong>{{ row.holderName || 'Sin titular' }}</strong>
                  <small>{{ row.holderEmail }}</small>
                </td>
                <td>{{ row.zoneName }}</td>
                <td>{{ row.gateName }}</td>
                <td>{{ row.operatorName || '—' }}</td>
                <td>{{ row.action === 'exit' ? 'Salida' : 'Entrada' }}</td>
                <td><span class="result-pill" [attr.data-result]="row.result">{{ resultLabel(row.result) }}</span></td>
                <td>{{ row.reason }}</td>
                <td>{{ row.scannedAt | date: 'd MMM y, HH:mm:ss' }}</td>
              </tr>
            } @empty {
              <tr>
                <td colspan="8" class="muted">No hay lecturas con estos filtros.</td>
              </tr>
            }
          </tbody>
        </table>
      </div>
    </section>

    <section class="card">
      <div class="section-head">
        <div>
          <h2>Cesiones de titularidad</h2>
          <p class="muted">Cambios de titular y rotación del secreto criptográfico del billete.</p>
        </div>
      </div>
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Billete</th>
              <th>Titular anterior → nuevo titular</th>
              <th>Estado</th>
              <th>Rotación de secreto</th>
              <th>Fecha</th>
            </tr>
          </thead>
          <tbody>
            @for (item of transfers(); track item.id) {
              <tr>
                <td>
                  <strong>{{ item.externalRef || item.ticketId }}</strong>
                  <small>{{ item.zoneName }} · {{ item.seatLabel || 'General' }}</small>
                </td>
                <td>
                  <strong>{{ item.fromHolderName }} → {{ item.toHolderName }}</strong>
                  <small>{{ item.fromHolderEmail }} → {{ item.toEmail }}</small>
                </td>
                <td>{{ transferStatus(item.status) }}</td>
                <td>
                  @if (item.previousSecretFingerprint && item.newSecretFingerprint) {
                    <code>{{ item.previousSecretFingerprint }} → {{ item.newSecretFingerprint }}</code>
                  } @else {
                    <span class="muted">—</span>
                  }
                </td>
                <td>{{ (item.acceptedAt || item.createdAt) | date: 'd MMM y, HH:mm:ss' }}</td>
              </tr>
            } @empty {
              <tr>
                <td colspan="5" class="muted">Todavía no hay cesiones de titularidad en este evento.</td>
              </tr>
            }
          </tbody>
        </table>
      </div>
    </section>

    <section class="card">
      <div class="section-head">
        <div>
          <h2>Integración de ticketeras (Webhook HMAC-SHA256)</h2>
          <p class="muted">Cada lote llega con <code>X-Pase-Signature</code> y una clave de idempotencia. Un reenvío no duplica billetes.</p>
        </div>
        <div class="row-actions">
          <button type="button" class="primary-btn" [disabled]="busy() || !demoEnabled() || !event()" (click)="simulate(false)">
            Probar sincronización firmada (demo)
          </button>
          <button type="button" class="ghost-btn" [disabled]="busy() || !lastKey() || !event()" (click)="simulate(true)">
            Reenviar la misma clave
          </button>
        </div>
      </div>
      @if (syncNote()) {
        <p class="muted">{{ syncNote() }}</p>
      }
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Proveedor</th>
              <th>Clave de idempotencia</th>
              <th>SHA-256</th>
              <th>Billetes</th>
              <th>Estado</th>
              <th>Recibido</th>
            </tr>
          </thead>
          <tbody>
            @for (item of deliveries(); track item.id) {
              <tr>
                <td>{{ item.providerName }}</td>
                <td><code>{{ item.idempotencyKey }}</code></td>
                <td><small>{{ item.payloadSha256 }}</small></td>
                <td>{{ item.ticketsSynced }}</td>
                <td>{{ item.status === 'synced' ? 'Sincronizado' : item.status }}</td>
                <td>{{ item.receivedAt | date: 'd MMM y, HH:mm:ss' }}</td>
              </tr>
            } @empty {
              <tr>
                <td colspan="6" class="muted">Todavía no hay entregas de ticketeras externas.</td>
              </tr>
            }
          </tbody>
        </table>
      </div>
    </section>
  `,
})
export class AuditPage implements OnInit, OnDestroy {
  private routeSub: { unsubscribe(): void } | null = null;
  private readonly catalog = inject(CatalogService);
  private readonly route = inject(ActivatedRoute);
  private readonly chrome = inject(EventChromeService);

  readonly events = signal<EventItem[]>([]);
  readonly event = signal<EventItem | null>(null);
  readonly gates = signal<Gate[]>([]);
  readonly rows = signal<AuditRow[]>([]);
  readonly deliveries = signal<WebhookDelivery[]>([]);
  readonly transfers = signal<EventTransfer[]>([]);
  readonly resultFilter = signal('');
  readonly gateFilter = signal('');
  readonly busy = signal(false);
  readonly demoEnabled = signal(false);
  readonly lastKey = signal('');
  readonly syncNote = signal('');

  resultLabel(result: string): string {
    return ACCESS_RESULT_LABEL[result] ?? result;
  }

  transferStatus(status: EventTransfer['status']): string {
    return TRANSFER_STATUS_LABEL[status];
  }

  ngOnDestroy(): void {
    this.routeSub?.unsubscribe();
  }

  async ngOnInit(): Promise<void> {
    try {
      const demo = await this.catalog.demoStatus();
      this.demoEnabled.set(demo.enabled);
      const events = await this.catalog.listEvents();
      this.events.set(events);
      this.routeSub = this.route.paramMap.subscribe((params) => {
        const routeId = params.get('id');
        const selected =
          events.find((item) => item.id === routeId) ??
          events.find((item) => item.slug === 'noche-sonora-madrid-2026') ??
          events[0] ??
          null;
        if (selected) {
          void this.loadEvent(selected);
        }
      });
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async changeEvent(id: string): Promise<void> {
    const selected = this.events().find((item) => item.id === id);
    if (selected) {
      await this.loadEvent(selected);
    }
  }

  async setResult(value: string): Promise<void> {
    this.resultFilter.set(value);
    await this.reloadAudit();
  }

  async setGate(value: string): Promise<void> {
    this.gateFilter.set(value);
    await this.reloadAudit();
  }

  async exportCsv(): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.busy.set(true);
    try {
      const blob = await this.catalog.exportAuditCsv(event.id, {
        result: this.resultFilter() || undefined,
        gateId: this.gateFilter() || undefined,
      });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `pase-auditoria-${event.slug}.csv`;
      link.click();
      URL.revokeObjectURL(url);
      toast.success('CSV de auditoría descargado');
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async simulate(replay: boolean): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.busy.set(true);
    try {
      const key = replay ? this.lastKey() : undefined;
      const result = await this.catalog.simulateWebhook(event.id, key);
      this.lastKey.set(result.delivery.idempotencyKey);
      this.syncNote.set(
        result.replayed
          ? `Reenvío idempotente: ${result.delivery.ticketsSynced} billetes ya sincronizados, sin duplicar.`
          : `Sincronización firmada: ${result.delivery.ticketsSynced} billetes de ${result.delivery.providerName}.`,
      );
      toast.success(result.replayed ? 'Idempotencia confirmada' : 'Lote firmado sincronizado');
      await this.reloadWebhooks();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  private async loadEvent(event: EventItem): Promise<void> {
    this.event.set(event);
    this.chrome.setContext('Auditoría', this.events(), event.id, false);
    this.gates.set(await this.catalog.listGates(event.id));
    await this.reloadAudit();
    await this.reloadWebhooks();
    await this.reloadTransfers();
  }

  private async reloadAudit(): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.rows.set(
      await this.catalog.listAudit(event.id, {
        result: this.resultFilter() || undefined,
        gateId: this.gateFilter() || undefined,
      }),
    );
  }

  private async reloadWebhooks(): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.deliveries.set(await this.catalog.listWebhooks(event.id));
  }

  private async reloadTransfers(): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.transfers.set(await this.catalog.listEventTransfers(event.id));
  }
}
