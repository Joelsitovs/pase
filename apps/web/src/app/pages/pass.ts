import { DatePipe } from '@angular/common';
import { Component, OnDestroy, OnInit, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { DomSanitizer, SafeHtml } from '@angular/platform-browser';
import QRCode from 'qrcode';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { CatalogService } from '../core/catalog.service';
import { TICKET_STATUS_LABEL, TicketPass } from '../core/models';
import { ringDashoffset, rotationState, serverOffsetMs } from '../core/qr-rotation';

const RING = 2 * Math.PI * 54;

@Component({
  selector: 'app-pass',
  imports: [DatePipe, RouterLink],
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
      <article class="wallet-pass" [class.light-pass]="themeLight()">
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
        </dl>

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
        </div>
        <code class="token-preview">{{ displayPayload() }}</code>
      </article>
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

  private validUntil = '';
  private stepSeconds = 15;
  private offsetMs = 0;
  private tickTimer: number | null = null;
  private refreshTimer: number | null = null;
  private alive = true;
  private refreshing = false;

  themeLight(): boolean {
    return document.documentElement.classList.contains('light');
  }

  statusLabel(ticket: TicketPass): string {
    return TICKET_STATUS_LABEL[ticket.status];
  }

  async ngOnInit(): Promise<void> {
    await this.reload();
    if (!this.alive) {
      return;
    }
    this.tickTimer = window.setInterval(() => this.tick(), 200);
  }

  ngOnDestroy(): void {
    this.alive = false;
    this.stopTimers();
  }

  async select(id: string): Promise<void> {
    await this.router.navigate(['/pass', id]);
    const ticket = this.passes().find((item) => item.id === id) ?? null;
    this.selected.set(ticket);
    this.frozenPayload.set(null);
    await this.refreshToken();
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
    const dark = this.themeLight() ? '#111827' : '#041016';
    const light = this.themeLight() ? '#fffdf8' : '#f8fafc';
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
  }
}
