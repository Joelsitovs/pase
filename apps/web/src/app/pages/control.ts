import { DatePipe } from '@angular/common';
import { Component, OnDestroy, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { CatalogService } from '../core/catalog.service';
import { EventChromeService } from '../core/event-chrome.service';
import { connectLiveStream, LiveStreamHandle, StreamStatus } from '../core/live-stream';
import {
  ACCESS_RESULT_LABEL,
  AccessLog,
  EventItem,
  FRAUD_ALERT_LABEL,
  FraudAlert,
  Gate,
  GateBottleneck,
  LiveMetrics,
  ObservabilitySummary,
  gateIsPaused,
  occupancyTone,
  occupancyAlertLabel,
  REJECTION_LABEL,
  ZoneOccupancy,
} from '../core/models';
import { formatEs, formatMs, formatOccupancy, formatPct } from '../core/format';
import { LiveCharts } from './live-charts';
import { VenueMap } from './venue-map';
import { GatePulse, buildVenueGates, buildVenueZones } from '../core/venue-map';

type FeedFilter = 'todos' | 'granted' | 'rechazos';

@Component({
  selector: 'app-control',
  imports: [DatePipe, RouterLink, LiveCharts, VenueMap],
  template: `
    <section class="page-head">
      <div>
        <p class="eyebrow">Sala de control</p>
        <h1>{{ event()?.name || 'Control en directo' }}</h1>
        <p class="muted">Aforo, ritmo de accesos y alertas de seguridad en tiempo real.</p>
      </div>
      <div class="live-head-actions">
        <span class="live-badge" [class.pulse]="status() === 'live'" [attr.data-status]="status()">
          {{ statusLabel() }}
        </span>
        @if (event(); as ev) {
          <a class="ghost-btn" [routerLink]="['/eventos', ev.id]">Ficha del evento</a>
        }
      </div>
    </section>

    <div class="telemetry-strip" data-testid="control-telemetry">
      <div class="telemetry-cell">
        <small>Latencia p50</small>
        <strong class="tabular">{{ formatMs(telemetry()?.validationLatencyMs?.p50) }} ms</strong>
      </div>
      <div class="telemetry-cell">
        <small>Latencia p95</small>
        <strong class="tabular">{{ formatMs(telemetry()?.validationLatencyMs?.p95) }} ms</strong>
      </div>
      <div class="telemetry-cell">
        <small>Latencia p99</small>
        <strong class="tabular">{{ formatMs(telemetry()?.validationLatencyMs?.p99) }} ms</strong>
      </div>
      <div class="telemetry-cell">
        <small>Tasa de rechazos</small>
        <strong class="tabular">{{ formatPct(telemetry()?.rejectionRatePct) }}</strong>
      </div>
      <div class="telemetry-cell">
        <small>Conexiones SSE</small>
        <strong class="tabular">{{ telemetry()?.sseActiveConnections ?? '—' }}</strong>
      </div>
    </div>

    @if (metrics(); as data) {
      <div class="kpi-strip">
        <article class="kpi-card">
          <small>Dentro ahora</small>
          <div class="kpi-value">{{ formatEs(kpis().inside) }}</div>
        </article>
        <article class="kpi-card">
          <small>Aforo total</small>
          <div class="kpi-value">{{ formatEs(kpis().capacity) }}</div>
        </article>
        <article class="kpi-card">
          <small>Concedidos</small>
          <div class="kpi-value">{{ formatEs(kpis().granted) }}</div>
        </article>
        <article class="kpi-card">
          <small>Rechazos</small>
          <div class="kpi-value">{{ formatEs(kpis().rejected) }}</div>
        </article>
      </div>

      <section class="live-block">
        <div class="section-head">
          <h2>Alertas de seguridad en directo</h2>
          <small class="muted">{{ openAlerts().length === 1 ? '1 abierta' : openAlerts().length + ' abiertas' }}</small>
        </div>
        <ul class="stack-list alert-list">
          @for (alert of alerts(); track alert.id) {
            <li class="alert-row" [attr.data-severity]="alert.severity" [attr.data-status]="alert.status">
              <span class="severity-dot" [attr.data-severity]="alert.severity" [attr.aria-label]="severityLabel(alert.severity)"></span>
              <div class="alert-copy">
                <strong>{{ alert.title || alertLabel(alert.alertType) }}</strong>
                <small>{{ alert.description }}</small>
                <small class="tabular">{{ severityLabel(alert.severity) }} · {{ alert.occurrences }} lecturas · {{ alert.status === 'open' ? 'Abierta' : 'Resuelta' }}</small>
              </div>
              <small class="feed-time">{{ alert.updatedAt || alert.createdAt | date: 'HH:mm:ss' }}</small>
              @if (auth.isOrganizer() && alert.status === 'open') {
                <div class="alert-actions">
                  @if (alert.ticketId) {
                    <button type="button" class="ghost-btn danger" [disabled]="busy()" (click)="revokeFromAlert(alert)">Revocar billete</button>
                  }
                  @if (alert.gateId) {
                    @if (isGatePaused(alert.gateId)) {
                      <button type="button" class="ghost-btn" [disabled]="busy()" (click)="resumeGate(alert.gateId)">Reanudar puerta</button>
                    } @else {
                      <button type="button" class="ghost-btn" [disabled]="busy()" (click)="pauseGate(alert.gateId)">Pausar puerta</button>
                    }
                  }
                  <button type="button" class="ghost-btn" [disabled]="busy()" (click)="resolveAlert(alert)">Marcar resuelta</button>
                </div>
              }
            </li>
          } @empty {
            <li class="muted">Sin alertas de fraude activas.</li>
          }
        </ul>
      </section>

      <app-venue-map
        [zones]="venueZones()"
        [gates]="venueGates()"
        [bottlenecks]="bottlenecks()"
        [canControl]="auth.isOrganizer()"
        [busy]="busy()"
        (pauseGate)="pauseGate($event)"
        (resumeGate)="resumeGate($event)"
      />

      <section class="live-block">
        <div class="section-head">
          <h2>Estado de puertas</h2>
        </div>
        <div class="table-wrap">
          <table class="zone-table gate-strip">
            <thead>
              <tr>
                <th>Puerta</th>
                <th>Código</th>
                <th>Estado</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              @for (gate of gates(); track gate.id) {
                <tr>
                  <td><strong>{{ gate.name }}</strong></td>
                  <td class="mono">{{ gate.code }}</td>
                  <td>
                    <span class="status" [attr.data-status]="gateIsPaused(gate) ? 'paused' : 'active'">
                      {{ gateIsPaused(gate) ? 'Pausada' : 'Activa' }}
                    </span>
                  </td>
                  <td>
                    @if (auth.isOrganizer()) {
                      @if (gateIsPaused(gate)) {
                        <button type="button" class="ghost-btn" [disabled]="busy()" (click)="resumeGate(gate.id)">Reanudar puerta</button>
                      } @else {
                        <button type="button" class="ghost-btn" [disabled]="busy()" (click)="pauseGate(gate.id)">Pausar puerta</button>
                      }
                    }
                  </td>
                </tr>
              }
            </tbody>
          </table>
        </div>
      </section>

      @if (thresholdZones().length > 0) {
        <div class="occupancy-warn" [attr.data-tone]="thresholdTone()" role="status">
          {{ thresholdTone() === 'red' ? 'Crítico ≥95 %' : 'Aviso 85 %' }} ·
          {{ thresholdSummary() }}
        </div>
      }

      <div class="table-wrap">
        <table class="zone-table">
          <thead>
            <tr>
              <th>Zona</th>
              <th>Ocupación</th>
              <th>Aforo</th>
              <th>%</th>
              <th>Estado</th>
            </tr>
          </thead>
          <tbody>
            @for (zone of data.zones; track zone.zone_id) {
              <tr [attr.data-tone]="tone(zone)">
                <td><strong>{{ zone.name }}</strong></td>
                <td class="zone-row-meter">
                  <div class="meter">
                    <span [style.width.%]="Math.min(zone.percent, 100)"></span>
                  </div>
                </td>
                <td class="zone-count">{{ formatOccupancy(zone.current_inside, zone.capacity) }}</td>
                <td class="percent-badge">{{ zone.percent.toFixed(1) }}%</td>
                <td>
                  @if (alertLabelFor(zone); as badge) {
                    <span class="threshold-badge" [attr.data-tone]="tone(zone)">{{ badge }}</span>
                  } @else {
                    {{ toneLabel(zone) }}
                  }
                </td>
              </tr>
            }
          </tbody>
        </table>
      </div>

      <app-live-charts [metrics]="data" />

      <div class="split live-split">
        <section class="card">
          <div class="section-head">
            <h2>Lecturas en puerta</h2>
            <div class="filter-pills">
              <button type="button" class="ghost-btn" [class.active]="filter() === 'todos'" (click)="filter.set('todos')">Todas</button>
              <button type="button" class="ghost-btn" [class.active]="filter() === 'granted'" (click)="filter.set('granted')">Concedidas</button>
              <button type="button" class="ghost-btn" [class.active]="filter() === 'rechazos'" (click)="filter.set('rechazos')">Rechazos</button>
            </div>
          </div>
          <ul class="stack-list live-feed">
            @for (log of filteredFeed(); track log.id) {
              <li>
                <div>
                  <strong>{{ resultLabel(log.result) }}</strong>
                  <small>{{ log.reason }}</small>
                </div>
                <small class="feed-time">{{ log.scannedAt | date: 'HH:mm:ss' }}</small>
              </li>
            } @empty {
              <li class="muted">Aún no hay lecturas en este filtro.</li>
            }
          </ul>
        </section>

        <section class="card">
          <h2>Alertas de aforo</h2>
          <ul class="stack-list">
            @for (alert of capacityAlerts(); track alert.id) {
              <li>
                <div>
                  <strong>{{ alert.kind === 'cloning_attempt' ? 'Posible clonado' : 'Aforo alto' }}</strong>
                  <small>{{ alert.message }}</small>
                </div>
                <small class="feed-time">{{ alert.created_at | date: 'HH:mm:ss' }}</small>
              </li>
            } @empty {
              <li class="muted">Sin alertas de aforo.</li>
            }
          </ul>
          <h3 class="subhead">Rendimiento por puerta</h3>
          <ul class="stack-list">
            @for (gate of data.gates; track gate.gate_id) {
              <li>
                <div>
                  <strong>{{ gate.name }}</strong>
                  <small>{{ gate.granted }} concedidas · {{ gate.rejected }} rechazos</small>
                </div>
                <small class="feed-time">{{ formatEs(gate.total) }}</small>
              </li>
            }
          </ul>
        </section>
      </div>
    } @else {
      <section class="card muted">Cargando métricas en directo…</section>
    }
  `,
})
export class ControlPage implements OnDestroy {
  private readonly catalog = inject(CatalogService);
  private readonly route = inject(ActivatedRoute);
  private readonly chrome = inject(EventChromeService);
  readonly auth = inject(AuthService);

  readonly event = signal<EventItem | null>(null);
  readonly metrics = signal<LiveMetrics | null>(null);
  readonly telemetry = signal<ObservabilitySummary | null>(null);
  readonly alerts = signal<FraudAlert[]>([]);
  readonly gates = signal<Gate[]>([]);
  readonly status = signal<StreamStatus>('connecting');
  readonly filter = signal<FeedFilter>('todos');
  readonly busy = signal(false);
  readonly pulses = signal<Record<string, GatePulse>>({});
  readonly venueZones = computed(() => buildVenueZones(this.metrics()));
  readonly venueGates = computed(() => buildVenueGates(this.gates(), this.metrics(), this.pulses()));
  readonly bottlenecks = computed(() => (this.metrics()?.bottlenecks ?? []) as GateBottleneck[]);
  readonly Math = Math;
  readonly formatEs = formatEs;
  readonly formatOccupancy = formatOccupancy;
  readonly formatMs = formatMs;
  readonly formatPct = formatPct;
  readonly gateIsPaused = gateIsPaused;

  readonly openAlerts = computed(() => this.alerts().filter((alert) => alert.status === 'open'));
  readonly capacityAlerts = computed(() => (this.metrics()?.alerts ?? []).filter((alert) => alert.kind === 'capacity_high'));
  readonly thresholdZones = computed(() => (this.metrics()?.zones ?? []).filter((zone) => zone.percent >= 85));
  readonly thresholdTone = computed(() => (this.thresholdZones().some((zone) => zone.percent >= 95) ? 'red' : 'amber'));
  readonly thresholdSummary = computed(() =>
    this.thresholdZones()
      .map((zone) => `${zone.name} ${zone.percent.toFixed(1)}%`)
      .join(' · '),
  );

  readonly kpis = computed(() => {
    const data = this.metrics();
    const zones = data?.zones ?? [];
    const timeline = data?.timeline ?? [];
    return {
      inside: zones.reduce((sum, zone) => sum + zone.current_inside, 0),
      capacity: zones.reduce((sum, zone) => sum + zone.capacity, 0),
      granted: timeline.reduce((sum, bucket) => sum + bucket.granted, 0),
      rejected: timeline.reduce((sum, bucket) => sum + bucket.rejected, 0),
    };
  });

  private stream: LiveStreamHandle | null = null;
  private refreshTimer: number | null = null;
  private telemetryTimer: number | null = null;

  readonly filteredFeed = computed(() => {
    const logs = this.metrics()?.recent_scans ?? [];
    const filter = this.filter();
    if (filter === 'granted') {
      return logs.filter((log) => log.result === 'granted');
    }
    if (filter === 'rechazos') {
      return logs.filter((log) => log.result !== 'granted');
    }
    return logs;
  });

  statusLabel(): string {
    switch (this.status()) {
      case 'live':
        return 'EN DIRECTO';
      case 'reconnecting':
        return 'RECONECTANDO';
      case 'offline':
        return 'SIN CONEXIÓN';
      default:
        return 'CONECTANDO';
    }
  }

  tone(zone: ZoneOccupancy): string {
    return occupancyTone(zone.percent);
  }

  toneLabel(zone: ZoneOccupancy): string {
    const tone = occupancyTone(zone.percent);
    if (tone === 'red') {
      return 'Crítico';
    }
    if (tone === 'amber') {
      return 'Atención';
    }
    return 'Normal';
  }

  alertLabelFor(zone: ZoneOccupancy): string | null {
    return occupancyAlertLabel(zone.percent);
  }

  resultLabel(result: string): string {
    return ACCESS_RESULT_LABEL[result] ?? REJECTION_LABEL[result] ?? result;
  }

  alertLabel(kind: string): string {
    return FRAUD_ALERT_LABEL[kind] ?? kind;
  }

  severityLabel(severity: string): string {
    return severity === 'high' ? 'Alta' : 'Media';
  }

  isGatePaused(gateId: string | null): boolean {
    if (!gateId) {
      return false;
    }
    return gateIsPaused(this.gates().find((gate) => gate.id === gateId));
  }

  async revokeFromAlert(alert: FraudAlert): Promise<void> {
    if (!alert.ticketId) {
      return;
    }
    this.busy.set(true);
    try {
      await this.catalog.revokeTicket(alert.ticketId);
      toast.success('Billete revocado. El acceso queda bloqueado.');
      await this.reloadSecurity();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async pauseGate(gateId: string | null): Promise<void> {
    if (!gateId) {
      return;
    }
    this.busy.set(true);
    try {
      await this.catalog.pauseGate(gateId, 'Puerta pausada por seguridad desde Sala de Control.');
      toast.message('Puerta pausada por seguridad');
      await this.reloadSecurity();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async resumeGate(gateId: string | null): Promise<void> {
    if (!gateId) {
      return;
    }
    this.busy.set(true);
    try {
      await this.catalog.resumeGate(gateId);
      toast.success('Puerta reanudada');
      await this.reloadSecurity();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async resolveAlert(alert: FraudAlert): Promise<void> {
    const eventId = this.event()?.id;
    if (!eventId) {
      return;
    }
    this.busy.set(true);
    try {
      await this.catalog.resolveAlert(eventId, alert.id, 'Marcada como resuelta desde Sala de Control.');
      toast.success('Alerta marcada como resuelta');
      await this.reloadSecurity();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  private routeSub = this.route.paramMap.subscribe(() => void this.bootstrap());

  ngOnDestroy(): void {
    this.routeSub.unsubscribe();
    this.teardownStream();
  }

  private async bootstrap(): Promise<void> {
    try {
      const events = await this.catalog.listEvents();
      const wanted = this.route.snapshot.paramMap.get('id');
      const current =
        events.find((item) => item.id === wanted) ??
        events.find((item) => item.status === 'live') ??
        events[0] ??
        null;
      this.event.set(current);
      this.chrome.setContext('Sala de control', events, current?.id ?? '', true);
      if (!current) {
        return;
      }
      this.teardownStream();
      await this.reloadMetrics(current.id);
      await this.reloadSecurity();
      this.stream = connectLiveStream(
        current.id,
        (event) => this.onStream(event.type, event.payload),
        (status) => this.status.set(status),
      );
      await this.reloadTelemetry();
      this.refreshTimer = window.setInterval(() => {
        void this.reloadMetrics(current.id);
        void this.reloadSecurity();
      }, 8000);
      this.telemetryTimer = window.setInterval(() => {
        void this.reloadTelemetry();
      }, 1000);
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private teardownStream(): void {
    this.stream?.close();
    this.stream = null;
    if (this.refreshTimer !== null) {
      window.clearInterval(this.refreshTimer);
      this.refreshTimer = null;
    }
    if (this.telemetryTimer !== null) {
      window.clearInterval(this.telemetryTimer);
      this.telemetryTimer = null;
    }
  }

  private onStream(type: string, payload: Record<string, unknown>): void {
    if (type === 'security_alert' || type === 'alert_created' || type === 'alert_updated') {
      toast.warning(String(payload['title'] ?? payload['message'] ?? 'Alerta de seguridad'));
    }
    if (type === 'access_validated') {
      const gateId = String(payload['gate_id'] ?? payload['gateId'] ?? '');
      const granted = String(payload['result'] ?? '') === 'granted';
      if (gateId) {
        this.pulses.update((current) => ({ ...current, [gateId]: granted ? 'granted' : 'rejected' }));
        window.setTimeout(() => {
          this.pulses.update((current) => {
            const next = { ...current };
            delete next[gateId];
            return next;
          });
        }, 1400);
      }
    }
    const eventId = this.event()?.id;
    if (eventId && type !== 'heartbeat') {
      void this.reloadMetrics(eventId);
      void this.reloadSecurity();
      void this.reloadTelemetry();
    }
  }

  private async reloadTelemetry(): Promise<void> {
    try {
      this.telemetry.set(await this.catalog.observabilitySummary());
    } catch {
      // Keep the last live readout if a poll fails.
    }
  }

  private async reloadMetrics(eventId: string): Promise<void> {
    try {
      const metrics = await this.catalog.metrics(eventId);
      this.metrics.set({
        ...metrics,
        recent_scans: (metrics.recent_scans ?? []).map((log) => this.normalizeLog(log)),
      });
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private async reloadSecurity(): Promise<void> {
    const eventId = this.event()?.id;
    if (!eventId) {
      return;
    }
    try {
      const [alerts, gates] = await Promise.all([this.catalog.listAlerts(eventId), this.catalog.listGates(eventId)]);
      this.alerts.set(alerts);
      this.gates.set(gates);
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private normalizeLog(log: AccessLog | Record<string, unknown>): AccessLog {
    const raw = log as Record<string, unknown>;
    return {
      id: String(raw['id'] ?? ''),
      eventId: String(raw['eventId'] ?? raw['event_id'] ?? ''),
      ticketId: (raw['ticketId'] ?? raw['ticket_id'] ?? null) as string | null,
      gateId: String(raw['gateId'] ?? raw['gate_id'] ?? ''),
      operatorId: (raw['operatorId'] ?? raw['operator_id'] ?? null) as string | null,
      action: (raw['action'] as AccessLog['action']) ?? 'entry',
      result: String(raw['result'] ?? ''),
      reason: String(raw['reason'] ?? ''),
      scannedAt: String(raw['scannedAt'] ?? raw['scanned_at'] ?? ''),
    };
  }
}
