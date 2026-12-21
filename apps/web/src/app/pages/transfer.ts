import { DatePipe } from '@angular/common';
import { Component, OnInit, inject, signal } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { CatalogService } from '../core/catalog.service';
import { homeRouteFor } from '../core/home-route';
import { TRANSFER_STATUS_LABEL, TransferPreview } from '../core/models';

@Component({
  selector: 'app-transfer',
  imports: [DatePipe, RouterLink],
  template: `
    <main class="transfer-shell">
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
        <p class="eyebrow">Cesión segura</p>
      </header>

      @if (error()) {
        <section class="transfer-panel">
          <h1>No se pudo abrir la cesión</h1>
          <p class="muted">{{ error() }}</p>
          <a routerLink="/login" class="secondary-btn">Ir a iniciar sesión</a>
        </section>
      } @else if (preview(); as item) {
        <section class="transfer-panel">
          <p class="eyebrow">{{ item.city }} · {{ item.venueName }}</p>
          <h1>{{ item.eventName }}</h1>
          @if (item.status === 'pending') {
            <p class="muted">Revisa los datos antes de aceptar. El enlace caduca el {{ item.expiresAt | date: 'd MMM y, HH:mm' }}.</p>
          } @else if (item.status === 'accepted') {
            <p class="muted">La cesión ya está aceptada y el secreto del billete se ha rotado.</p>
          }

          <dl class="transfer-meta">
            <div>
              <dt>Zona</dt>
              <dd>{{ item.zoneName }}</dd>
            </div>
            <div>
              <dt>Asiento</dt>
              <dd>{{ item.seatLabel || 'General' }}</dd>
            </div>
            <div>
              <dt>Titular anterior</dt>
              <dd>{{ item.fromHolderName }}</dd>
            </div>
            <div>
              <dt>Nuevo titular</dt>
              <dd>{{ item.toHolderName }} · {{ item.toEmail }}</dd>
            </div>
            <div>
              <dt>Estado</dt>
              <dd>{{ statusLabel(item.status) }}</dd>
            </div>
            @if (item.status === 'accepted') {
              <div>
                <dt>Titular confirmado</dt>
                <dd>{{ item.holderName }}</dd>
              </div>
            }
          </dl>

          @if (item.status === 'pending') {
            <p class="transfer-notice">
              Al aceptar se rota el secreto criptográfico del billete. El QR del titular anterior queda invalidado de inmediato en todas las puertas.
            </p>
            <button type="button" class="primary-btn" [disabled]="busy()" (click)="accept()">
              {{ busy() ? 'Aceptando…' : 'Aceptar cesión y rotar QR' }}
            </button>
          } @else if (item.status === 'accepted') {
            <div class="transfer-accepted">
              <p>Titularidad confirmada para {{ item.holderName }}.</p>
              <p class="muted">El secreto se ha rotado. El QR del titular anterior ya no es válido en ninguna puerta.</p>
              <p class="mono">
                Huella del secreto: {{ item.previousSecretFingerprint || '—' }} → {{ item.newSecretFingerprint || '—' }}
              </p>
              <button type="button" class="primary-btn" (click)="openApp()">Ver y probar en la aplicación</button>
            </div>
          } @else {
            <p class="muted">Esta cesión ya no se puede aceptar.</p>
            <a routerLink="/login" class="secondary-btn">Ir a iniciar sesión</a>
          }
        </section>
      } @else {
        <section class="transfer-panel">
          <p class="muted">Cargando cesión…</p>
        </section>
      }
    </main>
  `,
})
export class TransferPage implements OnInit {
  private readonly catalog = inject(CatalogService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly auth = inject(AuthService);

  readonly preview = signal<TransferPreview | null>(null);
  readonly error = signal('');
  readonly busy = signal(false);

  statusLabel(status: TransferPreview['status']): string {
    return TRANSFER_STATUS_LABEL[status];
  }

  async ngOnInit(): Promise<void> {
    if (!this.auth.ready()) {
      await this.auth.restore();
    }
    const token = this.route.snapshot.paramMap.get('token') ?? '';
    try {
      this.preview.set(await this.catalog.previewTransfer(token));
    } catch (err) {
      this.error.set(apiErrorMessage(err));
    }
  }

  async accept(): Promise<void> {
    const token = this.route.snapshot.paramMap.get('token') ?? '';
    this.busy.set(true);
    try {
      const accepted = await this.catalog.acceptTransfer(token);
      this.preview.set(accepted);
      toast.success('Cesión aceptada. El QR anterior ya no es válido.');
    } catch (err) {
      toast.error(apiErrorMessage(err));
      try {
        this.preview.set(await this.catalog.previewTransfer(token));
      } catch {
        this.error.set(apiErrorMessage(err));
      }
    } finally {
      this.busy.set(false);
    }
  }

  async openApp(): Promise<void> {
    if (!this.auth.ready()) {
      await this.auth.restore();
    }
    const user = this.auth.user();
    if (!user) {
      await this.router.navigateByUrl('/login');
      return;
    }
    const preview = this.preview();
    if (user.role === 'asistente' && preview) {
      await this.router.navigate(['/pass', preview.ticketId]);
      return;
    }
    await this.router.navigateByUrl(homeRouteFor(user.role));
  }
}
