import { DatePipe } from '@angular/common';
import { Component, OnDestroy, OnInit, computed, inject, signal } from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { DomSanitizer, SafeHtml } from '@angular/platform-browser';
import QRCode from 'qrcode';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { CatalogService } from '../core/catalog.service';
import { TICKET_STATUS_LABEL, TicketPass, reentryPolicyLabel } from '../core/models';
import { ringDashoffset, rotationState, serverOffsetMs } from '../core/qr-rotation';
import { saveBlob } from '../core/receipt';

const RING = 2 * Math.PI * 54;

@Component({
  selector: 'app-magic-pass',
  imports: [DatePipe, RouterLink],
  template: `
    <main class="magic-shell">
      <header class="transfer-brand">
        <a routerLink="/" class="brand">
          <span class="brand-mark" aria-hidden="true">
            <svg viewBox="0 0 18 18" width="18" height="18" fill="none">
              <rect x="2.2" y="3.2" width="13.6" height="11.6" rx="1.4" stroke="currentColor" stroke-width="1.5"/>
              <path d="M6.4 3.2v11.6" stroke="currentColor" stroke-width="1.5"/>
              <circle cx="4.3" cy="9" r="0.7" fill="currentColor"/>
            </svg>
          </span>
          <strong>Pase</strong>
        </a>
        <p class="eyebrow">Enlace mágico</p>
      </header>

      @if (error()) {
        <section class="transfer-panel">
          <h1>No se pudo abrir el pase</h1>
          <p class="muted">{{ error() }}</p>
        </section>
      } @else if (pass(); as ticket) {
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
            <div>
              <dt>Referencia</dt>
              <dd>{{ ticket.externalRef || ticket.id }}</dd>
            </div>
          </dl>

          @if (ticket.status === 'revoked' || revoked()) {
            <div class="revoked-notice" role="status">
              <strong>Entrada revocada — acceso bloqueado</strong>
              <p>Este pase ya no abre ninguna puerta.</p>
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

          <div class="wallet-actions">
            <button type="button" class="ghost-btn" (click)="downloadPdf()">Descargar comprobante PDF</button>
          </div>
          <p class="freshness-badge">Comprobante informativo: para entrar en puerta se requiere el QR dinámico en directo</p>
        </article>
      } @else {
        <section class="transfer-panel">
          <p class="muted">Abriendo el pase…</p>
        </section>
      }
    </main>
  `,
})
export class MagicPassPage implements OnInit, OnDestroy {
  private readonly catalog = inject(CatalogService);
  private readonly route = inject(ActivatedRoute);
  private readonly sanitizer = inject(DomSanitizer);

  readonly pass = signal<TicketPass | null>(null);
  readonly error = signal('');
  readonly revoked = signal(false);
  readonly qrSvg = signal<SafeHtml | null>(null);
  readonly remainingSeconds = signal(15);
  readonly progress = signal(1);
  readonly dashoffset = computed(() => ringDashoffset(this.progress(), RING));
  readonly ringCircumference = RING;

  private token = '';
  private validUntil = '';
  private stepSeconds = 15;
  private offsetMs = 0;
  private tickTimer: number | null = null;
  private refreshTimer: number | null = null;
  private alive = true;

  statusLabel(ticket: TicketPass): string {
    return TICKET_STATUS_LABEL[ticket.status];
  }

  reentryLabel(ticket: TicketPass): string {
    return reentryPolicyLabel(ticket.zone);
  }

  async ngOnInit(): Promise<void> {
    this.token = this.route.snapshot.paramMap.get('token') ?? '';
    if (!this.token) {
      this.error.set('El enlace mágico no es válido');
      return;
    }
    try {
      const preview = await this.catalog.magicPass(this.token);
      this.pass.set(preview.ticket);
      this.revoked.set(preview.revoked || preview.ticket.status === 'revoked');
      this.tickTimer = window.setInterval(() => this.tick(), 200);
      if (!this.revoked()) {
        await this.refreshToken();
      }
    } catch (err) {
      this.error.set(apiErrorMessage(err));
    }
  }

  ngOnDestroy(): void {
    this.alive = false;
    if (this.tickTimer !== null) {
      window.clearInterval(this.tickTimer);
    }
    if (this.refreshTimer !== null) {
      window.clearTimeout(this.refreshTimer);
    }
  }

  async downloadPdf(): Promise<void> {
    try {
      const blob = await this.catalog.downloadMagicReceipt(this.token);
      if (blob.type && blob.type !== 'application/pdf') {
        throw new Error('El comprobante no es un PDF');
      }
      saveBlob(blob, 'comprobante-pase.pdf');
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  private async refreshToken(): Promise<void> {
    if (!this.alive || this.revoked()) {
      return;
    }
    try {
      const token = await this.catalog.magicQrToken(this.token);
      if (!this.alive) {
        return;
      }
      this.validUntil = token.validUntil;
      this.stepSeconds = token.stepSeconds || 15;
      this.offsetMs = serverOffsetMs(token.serverTime, Date.now());
      const svg = await QRCode.toString(token.payload, {
        type: 'svg',
        margin: 1,
        width: 280,
        color: { dark: '#09090B', light: '#FFFFFF' },
        errorCorrectionLevel: 'M',
      });
      this.qrSvg.set(this.sanitizer.bypassSecurityTrustHtml(svg));
      this.tick();
      this.scheduleRefresh();
    } catch (err) {
      if (this.alive) {
        this.revoked.set(true);
        toast.error(apiErrorMessage(err));
      }
    }
  }

  private tick(): void {
    if (!this.alive || !this.validUntil) {
      return;
    }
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
