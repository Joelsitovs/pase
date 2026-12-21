import { Component, OnDestroy, OnInit, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { BrnButton } from '@spartan-ng/brain/button';
import { BrnInput } from '@spartan-ng/brain/input';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { homeRouteFor } from '../core/home-route';

@Component({
  selector: 'app-login',
  imports: [FormsModule, BrnButton, BrnInput],
  template: `
    <main class="login-shell">
      <section class="login-panel">
        <div class="login-brand">
          <span class="brand-mark" aria-hidden="true">
            <svg viewBox="0 0 18 18" width="18" height="18" fill="none">
              <rect x="2.2" y="3.2" width="13.6" height="11.6" rx="1.4" stroke="currentColor" stroke-width="1.5"/>
              <path d="M6.4 3.2v11.6" stroke="currentColor" stroke-width="1.5"/>
              <circle cx="4.3" cy="9" r="0.7" fill="currentColor"/>
            </svg>
          </span>
          <strong>Pase</strong>
        </div>
        <div class="login-form-wrap">
          <h1>Iniciar sesión</h1>
          <p class="lede">Entra con tu correo o usa una cuenta de demostración.</p>

          <form class="login-form" (ngSubmit)="submit()">
            <label>
              Correo
              <input brnInput name="email" type="email" [(ngModel)]="email" autocomplete="username" required />
            </label>
            <label>
              Contraseña
              <input brnInput name="password" type="password" [(ngModel)]="password" autocomplete="current-password" required />
            </label>
            <button brnButton class="primary-btn" type="submit" [disabled]="busy()">
              {{ busy() ? 'Entrando…' : 'Entrar' }}
            </button>
          </form>

          <div class="demo-pills">
            @for (account of demoAccounts; track account.email) {
              <button class="demo-pill" type="button" (click)="loginDemo(account.email)">
                {{ account.role }}
                <small>{{ account.name }}</small>
              </button>
            }
          </div>
        </div>
      </section>
      <aside class="login-aside">
        <div class="specimen">
          <p class="specimen-kicker">Espécimen de consola · Puerta Pista A</p>
          <div class="specimen-token">
            <span>PASE1.7c2a.1840291.a3f91c</span>
            <strong>{{ remaining() }}s</strong>
          </div>
          <ul class="specimen-log">
            <li><span class="ok">14:47:19 · PUERTA A · GRANTED · 11ms</span></li>
            <li><span class="bad">14:47:21 · PUERTA A · QR caducado · 8ms</span></li>
            <li>14:47:22 · PUERTA A · ya usado · 9ms</li>
          </ul>
        </div>
        <h2>Control de accesos con validación atómica y QR rotativo.</h2>
      </aside>
    </main>
  `,
})
export class LoginPage implements OnInit, OnDestroy {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);

  email = 'organizador@pase.example.test';
  password = 'demo-1234';
  readonly busy = signal(false);
  readonly remaining = signal(15);
  private timer: number | null = null;

  readonly demoAccounts = [
    { role: 'Organización', name: 'Lucía Méndez', email: 'organizador@pase.example.test' },
    { role: 'Puerta', name: 'Carlos Vega', email: 'puerta@pase.example.test' },
    { role: 'Asistente', name: 'Sofía Ruiz', email: 'asistente@pase.example.test' },
  ];

  ngOnInit(): void {
    this.timer = window.setInterval(() => {
      this.remaining.update((value) => (value <= 1 ? 15 : value - 1));
    }, 1000);
  }

  ngOnDestroy(): void {
    if (this.timer !== null) {
      window.clearInterval(this.timer);
    }
  }

  async loginDemo(email: string): Promise<void> {
    this.email = email;
    this.password = 'demo-1234';
    await this.submit();
  }

  async submit(): Promise<void> {
    this.busy.set(true);
    try {
      const user = await this.auth.login(this.email, this.password);
      toast.success(`Hola, ${user.fullName}`);
      await this.router.navigateByUrl(homeRouteFor(user.role));
    } catch (err) {
      toast.error(apiErrorMessage(err));
    } finally {
      this.busy.set(false);
    }
  }
}
