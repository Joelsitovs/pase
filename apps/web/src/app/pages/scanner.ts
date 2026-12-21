import { DatePipe } from '@angular/common';
import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { Html5Qrcode } from 'html5-qrcode';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { CatalogService } from '../core/catalog.service';
import { ACCESS_RESULT_LABEL, AccessAction, GateSnapshot, OfflineScanResult, ValidationResponse, gateIsPaused } from '../core/models';
import { OfflineQueueStore, QueuedScan, newClientScanId } from '../core/offline-queue';
import { connectLiveStream, LiveStreamHandle } from '../core/live-stream';

interface Feedback {
  granted: boolean;
  queued?: boolean;
  title: string;
  reason: string;
  holder?: string;
  zone?: string;
  seat?: string;
  action?: AccessAction;
}

@Component({
  selector: 'app-scanner',
  imports: [DatePipe, FormsModule],
  template: `
    <section class="page-head">
      <div>
        <p class="eyebrow">Control de puerta</p>
        <h1>Escáner PWA</h1>
        <p class="muted">Valida el QR rotativo, registra entradas o salidas y reconcilia lecturas sin conexión.</p>
      </div>
    </section>

    <div class="scanner-toolbar">
      <label class="toggle-chip">
        <input type="checkbox" [checked]="forcedOffline()" (change)="toggleOffline($event)" />
        Modo sin conexión
      </label>
      <label class="toggle-chip">
        <input type="checkbox" [checked]="beepEnabled()" (change)="toggleBeep($event)" />
        Aviso sonoro
      </label>
      <span class="pending-badge">Pendientes: {{ pendingCount() }}</span>
      @if (offlineActive()) {
        <span class="offline-pill">Sin conexión</span>
      }
    </div>

    @if (paused()) {
      <div class="pause-banner" role="status">
        <strong>Puerta pausada por seguridad</strong>
        <p>Sala de Control ha bloqueado las lecturas de esta puerta. Espera a que se reanude.</p>
      </div>
    }

    <section class="card">
      <div class="section-head">
        <h2>Puerta activa</h2>
        @if (gate(); as current) {
          <span class="status" [attr.data-status]="paused() ? 'paused' : current.status">{{ paused() ? 'Pausada' : 'Activa' }}</span>
        }
      </div>
      <label>
        Seleccionar puerta
        <select [ngModel]="gate()?.id ?? ''" (ngModelChange)="changeGate($event)">
          @for (item of gates(); track item.id) {
            <option [value]="item.id">{{ item.name }} · {{ item.zone.name }}</option>
          }
        </select>
      </label>
      @if (gate(); as current) {
        <div class="gate-meta">
          <div>
            <strong>{{ current.name }}</strong>
            <small>{{ current.code }} · {{ current.zone.name }}</small>
          </div>
          @if (paused()) {
            <span class="reentry-badge muted-badge">Lecturas bloqueadas</span>
          } @else if (current.zone.allowReentry) {
            <span class="reentry-badge">Reentrada permitida</span>
          } @else {
            <span class="reentry-badge muted-badge">Sin reentrada</span>
          }
          <div class="occupancy-chip">
            Aforo {{ current.occupancy }} / {{ current.zone.capacity }}
          </div>
        </div>
      }

      @if (gate()?.zone?.allowReentry) {
        <div class="mode-toggle">
          <button type="button" class="ghost-btn" [class.active]="action() === 'entry'" (click)="action.set('entry')">Entrada</button>
          <button type="button" class="ghost-btn" [class.active]="action() === 'exit'" (click)="action.set('exit')">Salida</button>
        </div>
      }
    </section>

    <div class="split scanner-split">
      <section class="card">
        <h2>Cámara</h2>
        <div id="pase-reader" class="reader-box"></div>
        @if (cameraError()) {
          <p class="muted">{{ cameraError() }}</p>
        } @else {
          <p class="muted">Si el navegador admite BarcodeDetector se usará de forma nativa.</p>
        }
        <button type="button" class="ghost-btn" [disabled]="paused()" (click)="toggleCamera()">
          {{ cameraOn() ? 'Detener cámara' : 'Activar cámara' }}
        </button>
      </section>

      <section class="card">
        <h2>Lectura manual</h2>
        <p class="muted">Pega el código del pase para validar desde el escritorio, sin cámara.</p>
        <textarea
          class="manual-input"
          rows="4"
          name="manual"
          [(ngModel)]="manualPayload"
          placeholder="PASE1.…"
        ></textarea>
        <button type="button" class="primary-btn" [disabled]="paused()" (click)="submitManual()">Validar código</button>
      </section>
    </div>

    @if (feedback(); as banner) {
      <div class="scan-overlay" [class.granted]="banner.granted && !banner.queued" [class.denied]="!banner.granted && !banner.queued" [class.queued]="banner.queued">
        <p class="overlay-kicker">{{ banner.queued ? 'EN COLA' : banner.granted ? 'ACCESO PERMITIDO' : 'ACCESO DENEGADO' }}</p>
        <h2>{{ banner.queued ? banner.reason : banner.granted ? banner.holder || 'Titular verificado' : banner.reason }}</h2>
        @if (banner.granted && !banner.queued) {
          <p>{{ banner.zone }} · {{ banner.seat || 'General' }} · {{ banner.action === 'exit' ? 'Salida' : 'Entrada' }}</p>
        }
        <button type="button" class="ghost-btn" (click)="feedback.set(null)">Cerrar</button>
      </div>
    }

    <section class="card">
      <h2>Cola y reconciliación</h2>
      <ul class="stack-list">
        @for (item of pending(); track item.clientScanId) {
          <li>
            <div>
              <strong>Pendiente · {{ item.action === 'exit' ? 'Salida' : 'Entrada' }}</strong>
              <small>{{ item.qrPayload }}</small>
            </div>
            <small>{{ item.scannedAt | date: 'HH:mm:ss' }}</small>
          </li>
        }
        @for (item of reconciled(); track item.client_scan_id) {
          <li>
            <div>
              <strong>{{ item.status === 'duplicate' ? 'Duplicado evitado' : resultLabel(item.result) }}</strong>
              <small>{{ item.reason }}</small>
            </div>
            <small>{{ item.action === 'exit' ? 'Salida' : 'Entrada' }}</small>
          </li>
        } @empty {
          @if (pending().length === 0) {
            <li class="muted">No hay lecturas en cola ni reconciliaciones recientes.</li>
          }
        }
      </ul>
    </section>
  `,
})
export class ScannerPage implements OnInit, OnDestroy {
  private readonly catalog = inject(CatalogService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly queue = new OfflineQueueStore();

  readonly gates = signal<GateSnapshot[]>([]);
  readonly gate = signal<GateSnapshot | null>(null);
  readonly action = signal<AccessAction>('entry');
  readonly pending = signal<QueuedScan[]>([]);
  readonly pendingCount = signal(0);
  readonly reconciled = signal<OfflineScanResult[]>([]);
  readonly feedback = signal<Feedback | null>(null);
  readonly forcedOffline = signal(false);
  readonly browserOffline = signal(typeof navigator !== 'undefined' ? !navigator.onLine : false);
  readonly beepEnabled = signal(false);
  readonly cameraOn = signal(false);
  readonly cameraError = signal('');
  readonly paused = signal(false);
  manualPayload = '';

  private scanner: Html5Qrcode | null = null;
  private stream: LiveStreamHandle | null = null;
  private statusTimer: number | null = null;
  private lastScan = '';
  private lastScanAt = 0;
  private onlineHandler = () => this.onConnectivity(true);
  private offlineHandler = () => this.onConnectivity(false);

  offlineActive(): boolean {
    return this.forcedOffline() || this.browserOffline();
  }

  resultLabel(result: string): string {
    return ACCESS_RESULT_LABEL[result] ?? result;
  }

  async ngOnInit(): Promise<void> {
    window.addEventListener('online', this.onlineHandler);
    window.addEventListener('offline', this.offlineHandler);
    await this.reloadGates();
    await this.refreshQueue();
    this.watchGate();
    if (!this.offlineActive()) {
      await this.syncPending();
    }
  }

  ngOnDestroy(): void {
    window.removeEventListener('online', this.onlineHandler);
    window.removeEventListener('offline', this.offlineHandler);
    this.stream?.close();
    if (this.statusTimer !== null) {
      window.clearInterval(this.statusTimer);
    }
    void this.stopCamera();
  }

  toggleOffline(event: Event): void {
    const checked = (event.target as HTMLInputElement).checked;
    this.forcedOffline.set(checked);
    if (!this.offlineActive()) {
      void this.syncPending();
    }
  }

  toggleBeep(event: Event): void {
    this.beepEnabled.set((event.target as HTMLInputElement).checked);
  }

  async changeGate(id: string): Promise<void> {
    await this.router.navigate(['/scanner', id]);
    const found = this.gates().find((item) => item.id === id) ?? null;
    this.gate.set(found);
    this.action.set('entry');
    this.syncPaused();
    this.watchGate();
    await this.refreshQueue();
  }

  async toggleCamera(): Promise<void> {
    if (this.cameraOn()) {
      await this.stopCamera();
      return;
    }
    await this.startCamera();
  }

  async submitManual(): Promise<void> {
    const payload = this.manualPayload.trim();
    if (!payload) {
      toast.error('Pega un código QR para validarlo');
      return;
    }
    await this.handlePayload(payload);
  }

  private async reloadGates(): Promise<void> {
    try {
      const gates = await this.catalog.listVisibleGates();
      this.gates.set(gates);
      const wanted = this.route.snapshot.paramMap.get('gateId') ?? this.gate()?.id;
      const current =
        gates.find((item) => item.id === wanted) ??
        gates.find((item) => item.zone.allowReentry) ??
        gates[0] ??
        null;
      this.gate.set(current);
      this.syncPaused();
      if (current && current.id !== wanted) {
        await this.router.navigate(['/scanner', current.id], { replaceUrl: true });
      }
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private async handlePayload(payload: string): Promise<void> {
    const now = Date.now();
    if (payload === this.lastScan && now - this.lastScanAt < 2500) {
      return;
    }
    this.lastScan = payload;
    this.lastScanAt = now;
    const gate = this.gate();
    if (!gate) {
      toast.error('Selecciona una puerta activa');
      return;
    }
    if (this.paused() || gateIsPaused(gate)) {
      this.showFeedback({
        granted: false,
        title: 'ACCESO DENEGADO',
        reason: 'Puerta pausada por seguridad',
      });
      return;
    }
    const action = gate.zone.allowReentry ? this.action() : 'entry';
    if (this.offlineActive()) {
      const queued: QueuedScan = {
        clientScanId: newClientScanId(),
        gateId: gate.id,
        qrPayload: payload,
        action,
        scannedAt: new Date().toISOString(),
      };
      await this.queue.enqueue(queued);
      await this.refreshQueue();
      this.showFeedback({
        granted: false,
        queued: true,
        title: 'EN COLA',
        reason: 'Lectura guardada sin conexión. Se reconciliará al recuperar la red.',
        action,
      });
      toast.message('Lectura guardada en la cola local');
      return;
    }

    try {
      const result = await this.catalog.validateGate(gate.id, payload, action);
      this.applyValidation(result, gate);
      await this.reloadGates();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private applyValidation(result: ValidationResponse, gate: GateSnapshot): void {
    const granted = result.result === 'granted';
    this.showFeedback({
      granted,
      title: granted ? 'ACCESO PERMITIDO' : 'ACCESO DENEGADO',
      reason: granted ? result.reason : this.denialReason(result),
      holder: result.ticket?.holderName,
      zone: gate.zone.name,
      seat: result.ticket?.seatLabel ?? undefined,
      action: result.action,
    });
    this.playBeep(granted);
  }

  private denialReason(result: ValidationResponse): string {
    return ACCESS_RESULT_LABEL[result.result] ?? result.reason;
  }

  private showFeedback(feedback: Feedback): void {
    this.feedback.set(feedback);
    window.setTimeout(() => {
      if (this.feedback() === feedback) {
        this.feedback.set(null);
      }
    }, 3200);
  }

  private async refreshQueue(): Promise<void> {
    const gateId = this.gate()?.id;
    const items = gateId ? await this.queue.listByGate(gateId) : await this.queue.list();
    this.pending.set(items);
    this.pendingCount.set(await this.queue.count());
  }

  private async syncPending(): Promise<void> {
    if (this.offlineActive()) {
      return;
    }
    const pending = await this.queue.list();
    if (pending.length === 0) {
      return;
    }
    const byGate = new Map<string, QueuedScan[]>();
    for (const item of pending) {
      const list = byGate.get(item.gateId) ?? [];
      list.push(item);
      byGate.set(item.gateId, list);
    }
    const collected: OfflineScanResult[] = [];
    try {
      for (const [gateId, items] of byGate) {
        const response = await this.catalog.syncOffline(
          gateId,
          items.map((item) => ({
            client_scan_id: item.clientScanId,
            qr_payload: item.qrPayload,
            action: item.action,
            scanned_at: item.scannedAt,
          })),
        );
        collected.push(...response.results);
        await this.queue.remove(items.map((item) => item.clientScanId));
      }
      this.reconciled.set(collected);
      const granted = collected.filter((item) => item.result === 'granted' && item.status === 'reconciled').length;
      const lecturas = collected.length === 1 ? '1 lectura' : `${collected.length} lecturas`;
      const accesos = granted === 1 ? '1 acceso concedido' : `${granted} accesos concedidos`;
      toast.success(`Reconciliación lista: ${lecturas}, ${accesos}`);
      await this.refreshQueue();
      await this.reloadGates();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private onConnectivity(online: boolean): void {
    this.browserOffline.set(!online);
    if (online && !this.forcedOffline()) {
      void this.syncPending();
    }
  }

  private watchGate(): void {
    const gate = this.gate();
    this.stream?.close();
    this.stream = null;
    if (this.statusTimer !== null) {
      window.clearInterval(this.statusTimer);
    }
    if (!gate) {
      return;
    }
    this.stream = connectLiveStream(
      gate.eventId,
      (event) => {
        if (event.type === 'gate_status_changed') {
          const gateId = String(event.payload['gateId'] ?? event.payload['gate_id'] ?? event.payload['id'] ?? '');
          if (!gateId || gateId === this.gate()?.id) {
            void this.reloadGates();
          }
        }
      },
      () => undefined,
    );
    this.statusTimer = window.setInterval(() => void this.reloadGates(), 4000);
  }

  private syncPaused(): void {
    const paused = gateIsPaused(this.gate());
    this.paused.set(paused);
    if (paused && this.cameraOn()) {
      void this.stopCamera();
    }
  }

  private async startCamera(): Promise<void> {
    this.cameraError.set('');
    try {
      this.scanner = new Html5Qrcode('pase-reader', {
        verbose: false,
        useBarCodeDetectorIfSupported: true,
      });
      await this.scanner.start(
        { facingMode: 'environment' },
        { fps: 8, qrbox: 240 },
        (decoded) => void this.handlePayload(decoded),
        () => undefined,
      );
      this.cameraOn.set(true);
    } catch {
      this.cameraError.set('No hay cámara disponible. Usa la lectura manual o pega el código.');
      this.cameraOn.set(false);
      this.scanner = null;
    }
  }

  private async stopCamera(): Promise<void> {
    if (this.scanner && this.cameraOn()) {
      try {
        await this.scanner.stop();
        this.scanner.clear();
      } catch {
        // La cámara ya estaba detenida.
      }
    }
    this.cameraOn.set(false);
    this.scanner = null;
  }

  private playBeep(granted: boolean): void {
    if (!this.beepEnabled()) {
      return;
    }
    const ctx = new AudioContext();
    const oscillator = ctx.createOscillator();
    const gain = ctx.createGain();
    oscillator.frequency.value = granted ? 880 : 220;
    gain.gain.value = 0.04;
    oscillator.connect(gain);
    gain.connect(ctx.destination);
    oscillator.start();
    oscillator.stop(ctx.currentTime + 0.12);
    oscillator.onended = () => void ctx.close();
  }
}
