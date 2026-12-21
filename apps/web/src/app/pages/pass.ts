import { DatePipe } from '@angular/common';
import { Component, OnDestroy, OnInit, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { DomSanitizer, SafeHtml } from '@angular/platform-browser';
import QRCode from 'qrcode';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { CatalogService } from '../core/catalog.service';
import { TICKET_STATUS_LABEL, TRANSFER_STATUS_LABEL, TicketPass, TicketTransfer, reentryPolicyLabel } from '../core/models';
import { absoluteAppUrl, saveBlob } from '../core/receipt';
import { ringDashoffset, rotationState, serverOffsetMs } from '../core/qr-rotation';
import { absoluteTransferUrl, clearTransferLink, readTransferLink, storeTransferLink } from '../core/transfer-link';
import { connectLiveStream, LiveStreamHandle } from '../core/live-stream';

const RING = 2 * Math.PI * 54;
const DEMO_RECIPIENT_NAME = 'Elena Navarro';
const DEMO_RECIPIENT_EMAIL = 'elena.navarro@correo.example.test';

@Component({
  selector: 'app-pass',
  imports: [DatePipe, FormsModule, RouterLink],
  template: `
    <section class="page-head">
      <div>
        <p class="eyebrow">Pase móvil</p>
        <h1>Tu entrada en directo</h1>
        <p class="muted">El código rota cada 15 segundos y queda sincronizado con el servidor.</p>
      </div>
    </section>

    @if (passes().length > 1) {
      <div class="pass-switcher">
        @for (item of passes(); track item.id) {
          <button type="button" class="ghost-btn" [class.active]="item.id === selected()?.id" (click)="select(item.id)">
            {{ item.event.name }} · {{ item.zone.name }}
          </button>
        }
      </div>
    }

    @if (selected(); as ticket) {
      <article class="wallet-pass">
        <header class="wallet-head">
          <div>
            <p class="eyebrow">{{ ticket.event.city }} · {{ ticket.event.venueName }}</p>
            <h2>{{ ticket.event.name }}</h2>
          </div>
          <span class="status" [attr.data-status]="ticket.status">{{ statusLabel(ticket) }}</span>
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
          <div>
            <dt>Asiento</dt>
            <dd>{{ ticket.seatLabel || 'General' }}</dd>
          </div>
          <div>
            <dt>Inicio</dt>
            <dd>{{ ticket.event.startsAt | date: 'd MMM · HH:mm' }}</dd>
          </div>
          <div>
            <dt>Reentrada</dt>
            <dd>{{ reentryLabel(ticket) }}</dd>
          </div>
        </dl>

        @if (ticket.status === 'revoked') {
          <div class="revoked-notice" role="status">
            <strong>Entrada revocada — acceso bloqueado</strong>
            <p>Este pase ya no abre ninguna puerta. Contacta con organización si necesitas ayuda.</p>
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
        @if (frozen()) {
          <p class="frozen-note">Instantánea congelada. Cuando caduque, la puerta debe rechazarla.</p>
        }

        <div class="wallet-actions">
          <button type="button" class="ghost-btn" (click)="copyToken()">Copiar código vivo</button>
          <button type="button" class="ghost-btn" (click)="freezeToken()">
            {{ frozen() ? 'Reanudar rotación' : 'Congelar instantánea' }}
          </button>
          <button type="button" class="ghost-btn" (click)="openMagicLink()">Enlace mágico</button>
          <button type="button" class="ghost-btn" (click)="downloadPdf()">Descargar PDF</button>
        </div>
        <code class="token-preview">{{ displayPayload() }}</code>
        }
      </article>

      <section class="pass-transfer">
        <div class="section-head">
          <div>
            <h2>Ceder entrada</h2>
            <p class="muted">La aceptación rota el secreto y anula el QR anterior en todas las puertas.</p>
          </div>
        </div>

        @if (ticket.status === 'valid' && !pendingTransfer()) {
          <form class="transfer-form" (ngSubmit)="createTransfer()">
            <label>
              Nombre del destinatario
              <input name="toHolderName" [(ngModel)]="toHolderName" required />
            </label>
            <label>
              Correo del destinatario
              <input name="toEmail" type="email" [(ngModel)]="toEmail" required />
            </label>
            <div class="row-actions">
              @if (demoEnabled()) {
                <button type="button" class="secondary-btn" (click)="prefillDemo()">Elena Navarro · elena.navarro@correo.example.test</button>
              }
              <button type="submit" class="primary-btn" [disabled]="transferBusy()">Crear cesión</button>
            </div>
          </form>
        } @else if (pendingTransfer(); as pending) {
          <p>Cesión pendiente para {{ pending.toHolderName }} · {{ pending.toEmail }}</p>
          @if (transferUrl()) {
            <code class="transfer-url">{{ transferUrl() }}</code>
            <div class="row-actions">
              <button type="button" class="secondary-btn" (click)="copyTransferUrl()">Copiar enlace</button>
              <a class="secondary-btn" [href]="transferUrl()" target="_blank" rel="noreferrer">Abrir enlace de cesión</a>
              <button type="button" class="ghost-btn danger" [disabled]="transferBusy()" (click)="cancelTransfer()">Cancelar cesión</button>
            </div>
          } @else {
            <p class="muted">El enlace se mostró al crear la cesión. Puedes cancelarla y generar uno nuevo.</p>
            <button type="button" class="ghost-btn danger" [disabled]="transferBusy()" (click)="cancelTransfer()">Cancelar cesión</button>
          }
        } @else {
          <p class="muted">Solo se puede ceder un billete válido que aún no haya entrado.</p>
        }

        <h3 class="subhead">Historial de titularidad</h3>
        <ul class="stack-list">
          @for (item of history(); track item.id) {
            <li>
              <div>
                <strong>{{ item.fromHolderName }} → {{ item.toHolderName }}</strong>
                <small>
                  {{ transferStatus(item) }}
                  @if (item.previousSecretFingerprint && item.newSecretFingerprint) {
                    · {{ item.previousSecretFingerprint }} → {{ item.newSecretFingerprint }}
                  }
                </small>
              </div>
              <small>{{ item.createdAt | date: 'd MMM · HH:mm' }}</small>
            </li>
          } @empty {
            <li class="muted">Todavía no hay cesiones para este billete.</li>
          }
        </ul>
      </section>
    } @else {
      <section class="card">
        <p class="muted">No hay pases visibles para esta cuenta.</p>
        <a routerLink="/eventos" class="back-link">Volver a eventos</a>
      </section>
    }
  `,
})
export class PassPage implements OnInit, OnDestroy {
  private readonly catalog = inject(CatalogService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly sanitizer = inject(DomSanitizer);
  readonly auth = inject(AuthService);

  readonly passes = signal<TicketPass[]>([]);
  readonly selected = signal<TicketPass | null>(null);
  readonly payload = signal('');
  readonly frozenPayload = signal<string | null>(null);
  readonly qrSvg = signal<SafeHtml | null>(null);
  readonly remainingSeconds = signal(15);
  readonly progress = signal(1);
  readonly frozen = computed(() => this.frozenPayload() !== null);
  readonly displayPayload = computed(() => this.frozenPayload() ?? this.payload());
  readonly dashoffset = computed(() => ringDashoffset(this.progress(), RING));
  readonly ringCircumference = RING;
  readonly history = signal<TicketTransfer[]>([]);
  readonly demoEnabled = signal(false);
  readonly transferBusy = signal(false);
  readonly transferUrl = signal('');
  readonly pendingTransfer = computed(() => this.history().find((item) => item.status === 'pending') ?? null);

  toHolderName = '';
  toEmail = '';

  private validUntil = '';
  private stepSeconds = 15;
  private offsetMs = 0;
  private tickTimer: number | null = null;
  private refreshTimer: number | null = null;
  private statusTimer: number | null = null;
  private stream: LiveStreamHandle | null = null;
  private alive = true;
  private refreshing = false;

  statusLabel(ticket: TicketPass): string {
    return TICKET_STATUS_LABEL[ticket.status];
  }

  reentryLabel(ticket: TicketPass): string {
    return reentryPolicyLabel(ticket.zone);
  }

  async openMagicLink(): Promise<void> {
    const ticket = this.selected();
    if (!ticket) {
      return;
    }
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

  async downloadPdf(): Promise<void> {
    const ticket = this.selected();
    if (!ticket) {
      return;
    }
    try {
      const blob = await this.catalog.downloadReceipt(ticket.id);
      saveBlob(blob, `comprobante-${ticket.externalRef || ticket.id}.pdf`);
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  transferStatus(item: TicketTransfer): string {
    return TRANSFER_STATUS_LABEL[item.status];
  }

  async ngOnInit(): Promise<void> {
    try {
      const demo = await this.catalog.demoStatus();
      this.demoEnabled.set(demo.enabled);
    } catch {
      this.demoEnabled.set(false);
    }
    await this.reload();
    if (!this.alive) {
      return;
    }
    this.tickTimer = window.setInterval(() => this.tick(), 200);
    this.statusTimer = window.setInterval(() => void this.refreshTicketStatus(), 4000);
  }

  ngOnDestroy(): void {
    this.alive = false;
    this.stream?.close();
    this.stopTimers();
  }

  async select(id: string): Promise<void> {
    await this.router.navigate(['/pass', id]);
    const ticket = this.passes().find((item) => item.id === id) ?? null;
    this.selected.set(ticket);
    this.frozenPayload.set(null);
    await this.refreshToken();
    await this.reloadHistory();
    this.watchTicket();
  }

  prefillDemo(): void {
    this.toHolderName = DEMO_RECIPIENT_NAME;
    this.toEmail = DEMO_RECIPIENT_EMAIL;
  }

  async createTransfer(): Promise<void> {
    const ticket = this.selected();
    if (!ticket) {
      return;
    }
    this.transferBusy.set(true);
    try {
      const created = await this.catalog.createTransfer(ticket.id, {
        toHolderName: this.toHolderName,
        toEmail: this.toEmail,
      });
      if (created.token && created.transferUrl) {
        storeTransferLink(ticket.id, {
          transferId: created.id,
          token: created.token,
          transferUrl: created.transferUrl,
        });
        this.transferUrl.set(absoluteTransferUrl(created.transferUrl));
      }
      toast.success('Cesión creada. Comparte el enlace con el nuevo titular.');
      await this.reloadHistory();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.transferBusy.set(false);
    }
  }

  async copyTransferUrl(): Promise<void> {
    const value = this.transferUrl();
    if (!value) {
      return;
    }
    try {
      await navigator.clipboard.writeText(value);
      toast.success('Enlace de cesión copiado');
    } catch {
      toast.error('No se pudo copiar el enlace');
    }
  }

  async cancelTransfer(): Promise<void> {
    const ticket = this.selected();
    const pending = this.pendingTransfer();
    if (!ticket || !pending) {
      return;
    }
    this.transferBusy.set(true);
    try {
      await this.catalog.cancelTransfer(ticket.id, pending.id);
      clearTransferLink(ticket.id);
      this.transferUrl.set('');
      toast.success('Cesión cancelada');
      await this.reloadHistory();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.transferBusy.set(false);
    }
  }

  async copyToken(): Promise<void> {
    const value = this.displayPayload();
    if (!value) {
      return;
    }
    try {
      await navigator.clipboard.writeText(value);
      toast.success('Código copiado');
    } catch {
      toast.error('No se pudo copiar el código');
    }
  }

  freezeToken(): void {
    if (this.frozenPayload()) {
      this.frozenPayload.set(null);
      void this.refreshToken();
      return;
    }
    if (this.payload()) {
      this.frozenPayload.set(this.payload());
      toast.message('Instantánea congelada para probar un QR caducado');
    }
  }

  private async reload(): Promise<void> {
    try {
      let passes = await this.catalog.listMyTickets();
      const wanted = this.route.snapshot.paramMap.get('ticketId');
      if (wanted && !passes.some((item) => item.id === wanted) && this.auth.isOrganizer()) {
        const ticket = await this.catalog.getTicket(wanted);
        const [event, zones] = await Promise.all([
          this.catalog.getEvent(ticket.eventId),
          this.catalog.listZones(ticket.eventId),
        ]);
        const zone = zones.find((item) => item.id === ticket.zoneId);
        if (zone) {
          passes = [{ ...ticket, event, zone }, ...passes];
        }
      }
      this.passes.set(passes);
      const current = passes.find((item) => item.id === wanted) ?? passes[0] ?? null;
      this.selected.set(current);
      if (current && current.id !== wanted) {
        await this.router.navigate(['/pass', current.id], { replaceUrl: true });
      }
      await this.refreshToken();
      await this.reloadHistory();
      this.watchTicket();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private watchTicket(): void {
    const ticket = this.selected();
    this.stream?.close();
    this.stream = null;
    if (!ticket) {
      return;
    }
    this.stream = connectLiveStream(
      ticket.eventId,
      (event) => {
        if (event.type === 'ticket_revoked') {
          const ticketId = String(event.payload['ticketId'] ?? event.payload['ticket_id'] ?? '');
          if (!ticketId || ticketId === this.selected()?.id) {
            void this.refreshTicketStatus();
          }
        }
      },
      () => undefined,
    );
  }

  private async refreshTicketStatus(): Promise<void> {
    const current = this.selected();
    if (!this.alive || !current) {
      return;
    }
    try {
      const ticket = await this.catalog.getTicket(current.id);
      if (ticket.status !== current.status || ticket.holderEmail !== current.holderEmail) {
        const next = { ...current, ...ticket };
        this.selected.set(next);
        this.passes.set(this.passes().map((item) => (item.id === next.id ? next : item)));
        if (ticket.status === 'revoked') {
          this.payload.set('');
          this.qrSvg.set(null);
          this.frozenPayload.set(null);
        } else {
          await this.refreshToken();
        }
      }
    } catch {
      // El pase sigue visible aunque falle un refresco puntual.
    }
  }

  private async reloadHistory(): Promise<void> {
    const ticket = this.selected();
    if (!ticket) {
      this.history.set([]);
      this.transferUrl.set('');
      return;
    }
    try {
      const history = await this.catalog.listTicketTransfers(ticket.id);
      this.history.set(history);
      const pending = history.find((item) => item.status === 'pending');
      const stored = readTransferLink(ticket.id);
      if (pending && stored && stored.transferId === pending.id) {
        this.transferUrl.set(absoluteTransferUrl(stored.transferUrl));
      } else {
        this.transferUrl.set('');
        if (!pending) {
          clearTransferLink(ticket.id);
        }
      }
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private async refreshToken(): Promise<void> {
    const ticket = this.selected();
    if (!this.alive || this.refreshing || !ticket || ticket.status === 'revoked') {
      if (!ticket || ticket.status === 'revoked') {
        this.payload.set('');
        this.qrSvg.set(null);
      }
      return;
    }
    this.refreshing = true;
    try {
      const token = await this.catalog.qrToken(ticket.id);
      if (!this.alive) {
        return;
      }
      this.payload.set(token.payload);
      this.validUntil = token.validUntil;
      this.stepSeconds = token.stepSeconds || 15;
      this.offsetMs = serverOffsetMs(token.serverTime, Date.now());
      if (!this.frozenPayload()) {
        await this.renderQr(token.payload);
      }
      this.tick();
      this.scheduleRefresh();
    } catch (err) {
      if (this.alive) {
        toast.error(apiErrorMessage(err));
      }
      this.stopTimers();
    } finally {
      this.refreshing = false;
    }
  }

  private async renderQr(payload: string): Promise<void> {
    const dark = '#09090B';
    const light = '#FFFFFF';
    const svg = await QRCode.toString(payload, {
      type: 'svg',
      margin: 1,
      width: 280,
      color: { dark, light },
      errorCorrectionLevel: 'M',
    });
    this.qrSvg.set(this.sanitizer.bypassSecurityTrustHtml(svg));
  }

  private tick(): void {
    if (!this.alive) {
      return;
    }
    const state = rotationState(this.validUntil, this.stepSeconds, Date.now(), this.offsetMs);
    this.remainingSeconds.set(state.remainingSeconds);
    this.progress.set(state.progress);
    if (state.expired && !this.frozenPayload()) {
      void this.refreshToken();
    }
  }

  private scheduleRefresh(): void {
    if (!this.alive) {
      return;
    }
    if (this.refreshTimer !== null) {
      window.clearTimeout(this.refreshTimer);
    }
    const state = rotationState(this.validUntil, this.stepSeconds, Date.now(), this.offsetMs);
    this.refreshTimer = window.setTimeout(() => void this.refreshToken(), Math.max(state.remainingMs, 400));
  }

  private stopTimers(): void {
    if (this.tickTimer !== null) {
      window.clearInterval(this.tickTimer);
    }
    if (this.refreshTimer !== null) {
      window.clearTimeout(this.refreshTimer);
    }
    if (this.statusTimer !== null) {
      window.clearInterval(this.statusTimer);
    }
  }
}
