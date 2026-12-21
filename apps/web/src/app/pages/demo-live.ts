import { DatePipe } from '@angular/common';
import { Component, OnDestroy, OnInit, computed, inject, signal } from '@angular/core';
import { DomSanitizer, SafeHtml } from '@angular/platform-browser';
import QRCode from 'qrcode';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { CatalogService } from '../core/catalog.service';
import { connectLiveStream, LiveStreamHandle, StreamStatus } from '../core/live-stream';
import { ringDashoffset, rotationState, serverOffsetMs } from '../core/qr-rotation';
import { formatMs, formatOccupancy } from '../core/format';
import {
  ACCESS_RESULT_LABEL,
  EventItem,
  FRAUD_ALERT_LABEL,
  FraudAlert,
  Gate,
  GateBottleneck,
  GateSnapshot,
  LiveMetrics,
  ObservabilitySummary,
  TicketPass,
  ValidationResponse,
  ZoneOccupancy,
  gateIsPaused,
} from '../core/models';
import { VenueMap } from './venue-map';
import { GatePulse, buildVenueGates, buildVenueZones } from '../core/venue-map';

const GUIDED_STEPS = [
  'Avalancha de accesos iluminando zonas y puertas',
  'QR clonado o caducado bloqueado al instante',
  'Alerta de fraude en directo vía SSE',
  'Bloqueo inmediato y desvío del cuello de botella',
] as const;

const RING = 2 * Math.PI * 54;

interface GateResult {
  granted: boolean;
  title: string;
  detail: string;
}

@Component({
  selector: 'app-demo-live',
  imports: [DatePipe, VenueMap],
  template: `
    <section class="page-head">
      <div>
        <p class="eyebrow">Experiencia de demostración</p>
        <h1>Modo Evento en Directo</h1>
        <p class="muted">Pase rotativo a la izquierda y torno de puerta a la derecha. No hace falta cámara ni teléfono.</p>
      </div>
      <div class="live-head-actions">
        <span class="live-badge" [class.pulse]="status() === 'live'" [attr.data-status]="status()">
          {{ status() === 'live' ? 'EN DIRECTO' : 'CONECTANDO' }}
        </span>
        <button type="button" class="primary-btn" data-testid="guided-scenario-start" [disabled]="busy() || !demoEnabled() || scenarioRunning()" (click)="startGuidedScenario()">
          Escenario guiado (30 s)
        </button>
        @if (scenarioRunning()) {
          <button type="button" class="ghost-btn" data-testid="guided-scenario-stop" (click)="stopGuidedScenario()">Detener</button>
        }
      </div>
    </section>

    @if (scenarioStep() > 0 || scenarioNote()) {
      <section class="guided-scenario" data-testid="guided-scenario">
        <div class="section-head">
          <h2>Escenario guiado</h2>
          <small class="muted">{{ scenarioRunning() ? 'En curso' : 'Listo para repetir' }}</small>
        </div>
        <ol class="guided-steps">
          @for (label of guidedSteps; track label; let i = $index) {
            <li [class.active]="scenarioStep() === i + 1" [class.done]="scenarioStep() > i + 1">{{ i + 1 }}. {{ label }}</li>
          }
        </ol>
        @if (scenarioNote()) {
          <p class="muted">{{ scenarioNote() }}</p>
        }
      </section>
    }

    <app-venue-map
      [zones]="venueZones()"
      [gates]="venueGates()"
      [bottlenecks]="bottlenecks()"
      [canControl]="true"
      [busy]="busy()"
      (pauseGate)="pauseGateFromMap($event)"
      (resumeGate)="resumeGateFromMap($event)"
    />

    <div class="demo-live-grid">
      <section class="demo-pane">
        <p class="eyebrow">Pase móvil del asistente</p>
        @if (pass(); as ticket) {
          <article class="wallet-pass">
            <header class="wallet-head">
              <div>
                <p class="eyebrow">{{ ticket.event.city }} · {{ ticket.event.venueName }}</p>
                <h2>{{ ticket.event.name }}</h2>
              </div>
              <span class="status" [attr.data-status]="ticket.status">{{ ticket.status === 'revoked' ? 'Revocado' : ticket.status === 'checked_in' ? 'Dentro' : ticket.status === 'checked_out' ? 'Fuera' : 'Válido' }}</span>
            </header>
            <dl class="wallet-meta">
              <div>
                <dt>Titular</dt>
                <dd>{{ ticket.holderName }}</dd>
              </div>
              <div>
                <dt>Zona</dt>
                <dd>{{ ticket.zone.name }}</dd>
              </div>
            </dl>
            @if (pass()?.status === 'revoked') {
              <div class="revoked-notice" role="status">
                <strong>Entrada revocada — acceso bloqueado</strong>
                <p>El QR de este pase ya no concede acceso.</p>
              </div>
            } @else {
            <div class="wallet-qr">
              <div class="countdown-ring" aria-hidden="true">
                <svg viewBox="0 0 120 120">
                  <circle class="ring-track" cx="60" cy="60" r="54"></circle>
                  <circle
                    class="ring-value"
                    cx="60"
                    cy="60"
                    r="54"
                    [attr.stroke-dasharray]="ringCircumference"
                    [attr.stroke-dashoffset]="dashoffset()"
                  ></circle>
                </svg>
                <strong>{{ remainingSeconds() }}s</strong>
              </div>
              <div class="qr-frame" [innerHTML]="qrSvg()"></div>
            </div>
            <p class="freshness-badge">Código dinámico activo · Anti-captura</p>
            }
          </article>
        }

        <div class="demo-actions">
          <div class="mode-toggle" role="group" aria-label="Entrada / Salida">
            <button type="button" class="ghost-btn" [class.active]="scanAction() === 'entry'" (click)="scanAction.set('entry')">Entrada</button>
            <button type="button" class="ghost-btn" [class.active]="scanAction() === 'exit'" (click)="scanAction.set('exit')">Salida</button>
          </div>
          <button type="button" class="primary-btn" [disabled]="busy()" (click)="scanLive()">
            {{ scanAction() === 'exit' ? 'Escanear salida ahora' : 'Escanear QR vivo ahora' }}
          </button>
          <button type="button" class="secondary-btn" [disabled]="busy()" (click)="scanExit()">Registrar salida de prueba</button>
          <button type="button" class="secondary-btn" [disabled]="busy()" (click)="scanExpired()">Intentar colarse con captura caducada</button>
          <button type="button" class="secondary-btn" [disabled]="busy()" (click)="scanRace()">Intentar doble entrada simultánea</button>
          <button type="button" class="secondary-btn" [disabled]="busy()" (click)="tryAntiFraudTransfer()">Probar cesión anti-estafa</button>
        </div>
        @if (transferNote()) {
          <p class="muted">{{ transferNote() }}</p>
        }
      </section>

      <section class="demo-pane">
        <p class="eyebrow">Torno de puerta + aforo en vivo</p>
        <h2>{{ gate()?.name || 'Puerta Pista A' }}</h2>
        <p class="muted">{{ gate()?.zone?.name }} · validación atómica en Go y PostgreSQL</p>
        <p class="telemetry-inline tabular" data-testid="demo-live-latency">
          Latencia p50 {{ formatMs(telemetry()?.validationLatencyMs?.p50) }} ms
          · p95 {{ formatMs(telemetry()?.validationLatencyMs?.p95) }} ms
          · última {{ formatMs(telemetry()?.validationLatencyMs?.lastMs) }} ms
        </p>
        @if (gatePaused()) {
          <div class="pause-banner" role="status">
            <strong>Puerta pausada por seguridad</strong>
            <p>Las lecturas de este torno quedan bloqueadas hasta reanudar la puerta.</p>
          </div>
        }

        @if (result(); as banner) {
          <div class="gate-result" [class.granted]="banner.granted" [class.denied]="!banner.granted">
            <p class="overlay-kicker">{{ banner.title }}</p>
            <h3>{{ banner.detail }}</h3>
          </div>
        } @else {
          <div class="gate-result idle">
            <p class="overlay-kicker">TORNO EN ESPERA</p>
            <h3>Pulsa un botón del pase para validar.</h3>
          </div>
        }

        <div class="zone-cards compact">
          @for (zone of zones(); track zone.zone_id) {
            <article class="zone-card" [attr.data-tone]="tone(zone.percent)">
              <header>
                <strong>{{ zone.name }}</strong>
                <span class="percent-badge">{{ zone.percent.toFixed(1) }}%</span>
              @if (zone.percent >= 95) {
                <span class="threshold-badge" data-tone="red">Crítico ≥95 %</span>
              } @else if (zone.percent >= 85) {
                <span class="threshold-badge" data-tone="amber">Aviso 85 %</span>
              }
              </header>
              <p class="zone-count">{{ formatOccupancy(zone.current_inside, zone.capacity) }}</p>
              <div class="meter">
                <span [style.width.%]="Math.min(zone.percent, 100)"></span>
              </div>
            </article>
          }
        </div>

        <div class="demo-actions">
          <button type="button" class="primary-btn rush-btn" [disabled]="busy() || !demoEnabled()" (click)="simulateRush()">
            Simular avalancha en puerta (50 accesos)
          </button>
          <button type="button" class="secondary-btn" [disabled]="busy() || !demoEnabled()" (click)="resetDemo()">Reiniciar demo</button>
        </div>
        @if (rushNote()) {
          <p class="muted">{{ rushNote() }}</p>
        }

        <h3 class="subhead">Alertas de seguridad en directo</h3>
        <ul class="stack-list alert-list">
          @for (alert of openAlerts(); track alert.id) {
            <li class="alert-row" [attr.data-severity]="alert.severity">
              <span class="severity-dot" [attr.data-severity]="alert.severity"></span>
              <div class="alert-copy">
                <strong>{{ alert.title || alertLabel(alert.alertType) }}</strong>
                <small>{{ alert.description }}</small>
                <small class="tabular">{{ alert.severity === 'high' ? 'Alta' : 'Media' }} · {{ alert.occurrences }} lecturas</small>
              </div>
              <div class="alert-actions">
                @if (alert.ticketId) {
                  <button type="button" class="ghost-btn danger" [disabled]="busy()" (click)="revokeFromAlert(alert)">Revocar billete</button>
                }
                @if (alert.gateId) {
                  @if (gatePaused()) {
                    <button type="button" class="ghost-btn" [disabled]="busy()" (click)="resumeCurrentGate()">Reanudar puerta</button>
                  } @else {
                    <button type="button" class="ghost-btn" [disabled]="busy()" (click)="pauseFromAlert(alert)">Pausar puerta</button>
                  }
                }
              </div>
            </li>
          } @empty {
            <li class="muted">Pulsa dos veces «Intentar colarse con captura caducada» para disparar una alerta.</li>
          }
        </ul>

        <h3 class="subhead">Últimas lecturas</h3>
        <ul class="stack-list live-feed">
          @for (item of feed(); track item.id) {
            <li>
              <div>
                <strong>{{ resultLabel(item.result) }}</strong>
                <small>{{ item.reason }}</small>
              </div>
              <small class="feed-time">{{ item.scannedAt | date: 'HH:mm:ss' }}</small>
            </li>
          } @empty {
            <li class="muted">Todavía no hay lecturas en esta sesión.</li>
          }
        </ul>
      </section>
    </div>
  `,
})
export class DemoLivePage implements OnInit, OnDestroy {
  private readonly catalog = inject(CatalogService);
  private readonly sanitizer = inject(DomSanitizer);

  readonly pass = signal<TicketPass | null>(null);
  readonly event = signal<EventItem | null>(null);
  readonly gate = signal<GateSnapshot | null>(null);
  readonly metrics = signal<LiveMetrics | null>(null);
  readonly telemetry = signal<ObservabilitySummary | null>(null);
  readonly qrSvg = signal<SafeHtml | null>(null);
  readonly remainingSeconds = signal(15);
  readonly progress = signal(1);
  readonly dashoffset = computed(() => ringDashoffset(this.progress(), RING));
  readonly ringCircumference = RING;
  readonly result = signal<GateResult | null>(null);
  readonly busy = signal(false);
  readonly demoEnabled = signal(false);
  readonly status = signal<StreamStatus>('connecting');
  readonly rushNote = signal('');
  readonly transferNote = signal('');
  readonly payload = signal('');
  readonly scanAction = signal<'entry' | 'exit'>('entry');
  readonly alerts = signal<FraudAlert[]>([]);
  readonly gates = signal<Gate[]>([]);
  readonly pulses = signal<Record<string, GatePulse>>({});
  readonly scenarioRunning = signal(false);
  readonly scenarioStep = signal(0);
  readonly scenarioNote = signal('');
  readonly guidedSteps = GUIDED_STEPS;
  readonly venueZones = computed(() => buildVenueZones(this.metrics()));
  readonly venueGates = computed(() => buildVenueGates(this.gates(), this.metrics(), this.pulses()));
  readonly bottlenecks = computed(() => (this.metrics()?.bottlenecks ?? []) as GateBottleneck[]);
  readonly formatOccupancy = formatOccupancy;
  readonly formatMs = formatMs;
  readonly Math = Math;
  readonly gatePaused = computed(() => gateIsPaused(this.gate()));
  readonly openAlerts = computed(() => this.alerts().filter((alert) => alert.status === 'open'));

  readonly zones = computed<ZoneOccupancy[]>(() => this.metrics()?.zones ?? []);
  readonly feed = computed(() =>
    (this.metrics()?.recent_scans ?? []).map((log) => ({
      id: String((log as { id?: string }).id ?? ''),
      result: String((log as { result?: string }).result ?? ''),
      reason: String((log as { reason?: string }).reason ?? ''),
      scannedAt: String((log as { scannedAt?: string; scanned_at?: string }).scannedAt ?? (log as { scanned_at?: string }).scanned_at ?? ''),
    })),
  );

  private validUntil = '';
  private stepSeconds = 15;
  private offsetMs = 0;
  private tickTimer: number | null = null;
  private refreshTimer: number | null = null;
  private telemetryTimer: number | null = null;
  private stream: LiveStreamHandle | null = null;
  private alive = true;
  private scenarioToken = 0;

  resultLabel(result: string): string {
    return ACCESS_RESULT_LABEL[result] ?? result;
  }

  alertLabel(kind: string): string {
    return FRAUD_ALERT_LABEL[kind] ?? kind;
  }

  tone(percent: number): string {
    if (percent >= 95) {
      return 'red';
    }
    if (percent >= 85) {
      return 'amber';
    }
    return 'normal';
  }

  async ngOnInit(): Promise<void> {
    try {
      const demo = await this.catalog.demoStatus();
      this.demoEnabled.set(demo.enabled);
      await this.bootstrap();
      this.tickTimer = window.setInterval(() => this.tick(), 200);
      this.telemetryTimer = window.setInterval(() => void this.reloadTelemetry(), 1000);
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  ngOnDestroy(): void {
    this.alive = false;
    this.stream?.close();
    if (this.tickTimer !== null) {
      window.clearInterval(this.tickTimer);
    }
    if (this.refreshTimer !== null) {
      window.clearTimeout(this.refreshTimer);
    }
    if (this.telemetryTimer !== null) {
      window.clearInterval(this.telemetryTimer);
    }
  }

  async scanLive(): Promise<void> {
    const payload = this.payload();
    if (!payload) {
      toast.error('El pase todavía no tiene un código vivo');
      return;
    }
    await this.validate(payload, true, this.scanAction());
  }

  async scanExit(): Promise<void> {
    const payload = this.payload();
    if (!payload) {
      toast.error('El pase todavía no tiene un código vivo');
      return;
    }
    this.scanAction.set('exit');
    await this.validate(payload, true, 'exit');
  }

  async scanExpired(): Promise<void> {
    const ticket = this.pass();
    if (!ticket) {
      return;
    }
    this.busy.set(true);
    try {
      const expired = await this.catalog.expiredToken(ticket.id);
      await this.validate(expired.payload, false);
      toast.error('ACCESO DENEGADO · QR caducado (anti-clonado)');
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async scanRace(): Promise<void> {
    const gate = this.gate();
    const payload = this.payload();
    if (!gate || !payload) {
      return;
    }
    this.busy.set(true);
    try {
      const [first, second] = await Promise.all([
        this.catalog.validateGate(gate.id, payload, 'entry'),
        this.catalog.validateGate(gate.id, payload, 'entry'),
      ]);
      const granted = [first, second].filter((item) => item.result === 'granted').length;
      const used = [first, second].filter((item) => item.result === 'rejected_already_used').length;
      this.result.set({
        granted: granted === 1,
        title: granted === 1 ? '1 PERMITIDO / 1 RECHAZADO' : 'RESULTADO DE CARRERA',
        detail: `${granted} permitido / ${used} rechazado por ya usado`,
      });
      toast.message(`Doble entrada simultánea: ${granted} permitido / ${used} rechazado por ya usado`);
      await this.reloadMetrics();
      await this.reloadTelemetry();
      await this.refreshPass();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async simulateRush(): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.busy.set(true);
    try {
      const summary = await this.catalog.simulateRush(event.id);
      this.rushNote.set(
        `Avalancha: ${summary.granted} concedidos, ${summary.rejected_already_used} ya usados, ${summary.rejected_expired_qr} QR caducados, ${summary.rejected_wrong_zone} zona incorrecta · ${summary.duration_ms} ms`,
      );
      toast.success('Avalancha simulada en puerta');
      await this.reloadMetrics();
      await this.reloadTelemetry();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async resetDemo(): Promise<void> {
    this.busy.set(true);
    try {
      await this.catalog.demoReset();
      this.result.set(null);
      this.rushNote.set('');
      this.transferNote.set('');
      this.alerts.set([]);
      toast.success('Demo reiniciada');
      await this.bootstrap();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async tryAntiFraudTransfer(): Promise<void> {
    this.busy.set(true);
    try {
      await this.catalog.demoReset();
      await this.bootstrap();
      const ticket = this.pass();
      if (!ticket) {
        toast.error('No hay un pase válido para ceder');
        return;
      }
      const captured = (await this.catalog.qrToken(ticket.id)).payload;
      const created = await this.catalog.createTransfer(ticket.id, {
        toHolderName: 'Elena Navarro',
        toEmail: 'elena.navarro@correo.example.test',
      });
      if (!created.token) {
        throw new Error('missing transfer token');
      }
      const accepted = await this.catalog.acceptTransfer(created.token);
      await this.validate(captured, false);
      this.transferNote.set(
        `Cesión aceptada para ${accepted.holderName}. Secreto ${accepted.previousSecretFingerprint} → ${accepted.newSecretFingerprint}. El QR capturado del titular anterior ha sido rechazado.`,
      );
      toast.message('Cesión anti-estafa: el QR anterior ya no abre la puerta');
      await this.refreshPass();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  private async bootstrap(): Promise<void> {
    const events = await this.catalog.listEvents();
    const live = events.find((item) => item.slug === 'noche-sonora-madrid-2026') ?? events.find((item) => item.status === 'live') ?? events[0];
    this.event.set(live ?? null);
    const passes = await this.catalog.listMyTickets();
    const selected =
      passes.find((item) => item.holderEmail === 'asistente@pase.example.test' && item.event.slug === 'noche-sonora-madrid-2026') ??
      passes.find((item) => item.event.id === live?.id && item.status !== 'revoked') ??
      passes[0] ??
      null;
    this.pass.set(selected);
    if (live) {
      const gates = await this.catalog.listVisibleGates();
      const gate =
        gates.find((item) => item.eventId === live.id && item.zone.id === selected?.zoneId && item.status === 'active') ??
        gates.find((item) => item.eventId === live.id && item.status === 'active') ??
        null;
      this.gate.set(gate);
      await this.reloadGates();
      await this.reloadMetrics();
      this.stream?.close();
      this.stream = connectLiveStream(
        live.id,
        (event) => {
          if (event.type === 'security_alert' || event.type === 'alert_created' || event.type === 'alert_updated') {
            toast.warning(String(event.payload['title'] ?? event.payload['message'] ?? 'Alerta de seguridad'));
          }
          if (event.type === 'access_validated') {
            this.pulseGate(String(event.payload['gate_id'] ?? event.payload['gateId'] ?? ''), String(event.payload['result'] ?? '') === 'granted');
          }
          if (event.type !== 'heartbeat') {
            void this.reloadMetrics();
            void this.reloadTelemetry();
            void this.reloadAlerts();
            void this.reloadGate();
            void this.reloadGates();
            void this.refreshPass();
          }
        },
        (status) => this.status.set(status),
      );
    }
    await this.reloadAlerts();
    await this.refreshToken();
  }

  async revokeFromAlert(alert: FraudAlert): Promise<void> {
    if (!alert.ticketId) {
      return;
    }
    this.busy.set(true);
    try {
      await this.catalog.revokeTicket(alert.ticketId);
      toast.success('Billete revocado. El acceso queda bloqueado.');
      await this.reloadAlerts();
      await this.refreshPass();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async pauseFromAlert(alert: FraudAlert): Promise<void> {
    const gateId = alert.gateId ?? this.gate()?.id;
    if (!gateId) {
      return;
    }
    this.busy.set(true);
    try {
      await this.catalog.pauseGate(gateId, 'Puerta pausada por seguridad desde Sala de Control.');
      toast.message('Puerta pausada por seguridad');
      await this.reloadGate();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async resumeCurrentGate(): Promise<void> {
    const gate = this.gate();
    if (!gate) {
      return;
    }
    this.busy.set(true);
    try {
      await this.catalog.resumeGate(gate.id);
      toast.success('Puerta reanudada');
      await this.reloadGate();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  private async validate(payload: string, manageBusy = true, action: 'entry' | 'exit' = 'entry'): Promise<void> {
    const gate = this.gate();
    if (!gate) {
      toast.error('No hay una puerta activa para este pase');
      return;
    }
    if (manageBusy) {
      this.busy.set(true);
    }
    try {
      const response = await this.catalog.validateGate(gate.id, payload, action);
      this.applyResult(response);
      await this.reloadMetrics();
      await this.reloadTelemetry();
      await this.reloadAlerts();
      await this.reloadGate();
      await this.refreshPass();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      if (manageBusy) {
        this.busy.set(false);
      }
    }
  }

  private applyResult(response: ValidationResponse): void {
    const granted = response.result === 'granted';
    const denied =
      response.result === 'rejected_expired_qr'
        ? 'ACCESO DENEGADO · QR caducado (anti-clonado)'
        : `ACCESO DENEGADO · ${ACCESS_RESULT_LABEL[response.result] ?? response.reason}`;
    this.result.set({
      granted,
      title: granted ? 'ACCESO PERMITIDO' : 'ACCESO DENEGADO',
      detail: granted ? `${response.ticket?.holderName ?? 'Titular verificado'} · ${response.reason}` : denied,
    });
  }

  private async refreshPass(): Promise<void> {
    const current = this.pass();
    if (!current) {
      return;
    }
    const ticket = await this.catalog.getTicket(current.id);
    this.pass.set({ ...current, ...ticket });
  }

  private async reloadMetrics(): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.metrics.set(await this.catalog.metrics(event.id));
    await this.reloadTelemetry();
  }

  private async reloadTelemetry(): Promise<void> {
    try {
      this.telemetry.set(await this.catalog.observabilitySummary());
    } catch {
      // Keep the last live readout if a poll fails.
    }
  }

  private async reloadAlerts(): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.alerts.set(await this.catalog.listAlerts(event.id));
  }

  private async reloadGate(): Promise<void> {
    const current = this.gate();
    if (!current) {
      return;
    }
    this.gate.set(await this.catalog.getGate(current.id));
  }

  private async reloadGates(): Promise<void> {
    const event = this.event();
    if (!event) {
      return;
    }
    this.gates.set(await this.catalog.listGates(event.id));
  }

  private pulseGate(gateId: string, granted: boolean): void {
    if (!gateId) {
      return;
    }
    this.pulses.update((current) => ({ ...current, [gateId]: granted ? 'granted' : 'rejected' }));
    window.setTimeout(() => {
      this.pulses.update((current) => {
        const next = { ...current };
        delete next[gateId];
        return next;
      });
    }, 1400);
  }

  async pauseGateFromMap(gateId: string): Promise<void> {
    this.busy.set(true);
    try {
      await this.catalog.pauseGate(gateId, 'Puerta pausada por seguridad desde el mapa del recinto.');
      toast.message('Puerta pausada por seguridad');
      await this.reloadGates();
      await this.reloadGate();
      await this.reloadMetrics();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  async resumeGateFromMap(gateId: string): Promise<void> {
    this.busy.set(true);
    try {
      await this.catalog.resumeGate(gateId);
      toast.success('Puerta reanudada');
      await this.reloadGates();
      await this.reloadGate();
      await this.reloadMetrics();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }

  stopGuidedScenario(): void {
    this.scenarioToken += 1;
    this.scenarioRunning.set(false);
    this.scenarioNote.set('Escenario detenido. Puedes volver a lanzarlo.');
  }

  async startGuidedScenario(): Promise<void> {
    const token = ++this.scenarioToken;
    this.scenarioRunning.set(true);
    this.scenarioStep.set(1);
    this.scenarioNote.set('Lanzando la avalancha de 50 accesos…');
    this.busy.set(true);
    try {
      await this.catalog.demoReset();
      await this.bootstrap();
      if (!this.scenarioAlive(token)) {
        return;
      }
      await this.simulateRush();
      this.scenarioNote.set('Las zonas y puertas del mapa se iluminan con la avalancha.');
      await this.waitScenario(7000, token);
      if (!this.scenarioAlive(token)) {
        return;
      }

      this.scenarioStep.set(2);
      this.scenarioNote.set('Intentando entrar con un QR caducado…');
      await this.scanExpired();
      await this.waitScenario(6000, token);
      if (!this.scenarioAlive(token)) {
        return;
      }

      this.scenarioStep.set(3);
      this.scenarioNote.set('Repitiendo el QR caducado para disparar la alerta de fraude.');
      await this.scanExpired();
      await this.reloadAlerts();
      await this.waitScenario(6000, token);
      if (!this.scenarioAlive(token)) {
        return;
      }

      this.scenarioStep.set(4);
      this.scenarioNote.set('Revocando el billete y pausando la puerta saturada.');
      const alert = this.openAlerts()[0];
      if (alert?.ticketId) {
        await this.catalog.revokeTicket(alert.ticketId);
      }
      const gate = this.gate();
      if (gate) {
        await this.catalog.pauseGate(gate.id, 'Puerta pausada durante el escenario guiado.');
        const ticket = this.pass();
        if (ticket) {
          const expired = await this.catalog.expiredToken(ticket.id);
          try {
            await this.catalog.validateGate(gate.id, expired.payload, 'entry');
          } catch {
            // La puerta pausada rechaza la lectura y dispara el cuello de botella.
          }
        }
      }
      await this.reloadAlerts();
      await this.reloadGates();
      await this.reloadGate();
      await this.reloadMetrics();
      await this.refreshPass();
      this.scenarioNote.set('Bloqueo aplicado. El mapa recomienda desviar asistentes a otra puerta abierta.');
      await this.waitScenario(5000, token);
      if (this.scenarioAlive(token)) {
        this.scenarioStep.set(5);
        this.scenarioNote.set('Escenario completado. Puedes volver a lanzarlo.');
      }
    } catch (err) {
      if (this.scenarioAlive(token)) {
        toast.error(apiErrorMessage(err));
        this.scenarioNote.set('El escenario se ha interrumpido.');
      }
    } finally {
      if (this.scenarioToken === token) {
        this.scenarioRunning.set(false);
        this.busy.set(false);
      }
    }
  }

  private scenarioAlive(token: number): boolean {
    return this.alive && this.scenarioToken === token && this.scenarioRunning();
  }

  private waitScenario(ms: number, token: number): Promise<void> {
    return new Promise((resolve) => {
      window.setTimeout(() => resolve(), ms);
      void token;
    });
  }

  private async refreshToken(): Promise<void> {
    const ticket = this.pass();
    if (!this.alive || !ticket || ticket.status === 'revoked') {
      this.qrSvg.set(null);
      this.payload.set('');
      return;
    }
    try {
      const token = await this.catalog.qrToken(ticket.id);
      if (!this.alive) {
        return;
      }
      this.payload.set(token.payload);
      this.validUntil = token.validUntil;
      this.stepSeconds = token.stepSeconds || 15;
      this.offsetMs = serverOffsetMs(token.serverTime, Date.now());
      const svg = await QRCode.toString(token.payload, {
        type: 'svg',
        margin: 1,
        width: 240,
        color: { dark: '#09090B', light: '#FFFFFF' },
        errorCorrectionLevel: 'M',
      });
      this.qrSvg.set(this.sanitizer.bypassSecurityTrustHtml(svg));
      this.tick();
      this.scheduleRefresh();
    } catch (err) {
      if (this.alive) {
        toast.error(apiErrorMessage(err));
      }
    }
  }

  private tick(): void {
    const state = rotationState(this.validUntil, this.stepSeconds, Date.now(), this.offsetMs);
    this.remainingSeconds.set(state.remainingSeconds);
    this.progress.set(state.progress);
    if (state.expired) {
      void this.refreshToken();
    }
  }

  private scheduleRefresh(): void {
    if (this.refreshTimer !== null) {
      window.clearTimeout(this.refreshTimer);
    }
    const state = rotationState(this.validUntil, this.stepSeconds, Date.now(), this.offsetMs);
    this.refreshTimer = window.setTimeout(() => void this.refreshToken(), Math.max(state.remainingMs, 400));
  }
}
