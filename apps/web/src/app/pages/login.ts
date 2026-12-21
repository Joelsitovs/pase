import { Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { BrnButton } from '@spartan-ng/brain/button';
import { BrnInput } from '@spartan-ng/brain/input';
import { LucideAngularModule } from 'lucide-angular';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { homeRouteFor } from '../core/home-route';

@Component({
  selector: 'app-login',
  imports: [FormsModule, BrnButton, BrnInput, LucideAngularModule],
  template: `
    <main class="login-shell">
      <section class="login-panel">
        <div class="login-card">
          <div class="login-brand">
            <span class="brand-mark" aria-hidden="true">
              <svg viewBox="0 0 24 24" width="16" height="16" fill="none">
                <path d="M6 4.5h12A2.5 2.5 0 0 1 20.5 7v2.2a2.3 2.3 0 0 0 0 4.6V17A2.5 2.5 0 0 1 18 19.5H6A2.5 2.5 0 0 1 3.5 17v-3.2a2.3 2.3 0 0 0 0-4.6V7A2.5 2.5 0 0 1 6 4.5Z" fill="currentColor"/>
              </svg>
            </span>
            <span>
              <strong>Pase</strong>
              <small>Control de accesos</small>
            </span>
          </div>
          <p class="eyebrow">Acceso operativo</p>
          <h1>Entra a la sala</h1>
          <p class="lede">Accesos en directo con QR rotativo anti-clonado. Usa una cuenta de demostración o tu correo.</p>

          <div class="demo-grid">
            @for (account of demoAccounts; track account.email) {
              <button class="demo-card" type="button" (click)="loginDemo(account.email)">
                <span>{{ account.role }}</span>
                <strong>{{ account.name }}</strong>
                <small>{{ account.email }}</small>
              </button>
            }
          </div>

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
              {{ busy() ? 'Entrando…' : 'Entrar a la sala' }}
            </button>
          </form>
        </div>
      </section>
      <aside class="login-aside">
        <div>
          <p class="eyebrow">Por qué Pase</p>
          <h2>Operación de puerta, sin improvisar</h2>
          <p class="lede">Tres mecanismos que el recinto puede comprobar en directo: el código caduca, la concesión es atómica y la sala ve cada lectura.</p>
        </div>
        <article class="showcase-card">
          <span class="icon-tile"><lucide-icon name="Timer" [size]="16" [strokeWidth]="1.75"></lucide-icon></span>
          <div>
            <h2>QR TOTP rotativo de 15 s</h2>
            <p>Cada código vive un paso. Una captura antigua se rechaza en puerta como QR caducado.</p>
          </div>
        </article>
        <article class="showcase-card">
          <span class="icon-tile"><lucide-icon name="Database" [size]="16" [strokeWidth]="1.75"></lucide-icon></span>
          <div>
            <h2>Concurrencia PostgreSQL FOR UPDATE</h2>
            <p>Dos tornos que leen el mismo billete serializan en la base: uno entra y el otro recibe ya usado.</p>
          </div>
        </article>
        <article class="showcase-card">
          <span class="icon-tile"><lucide-icon name="Activity" [size]="16" [strokeWidth]="1.75"></lucide-icon></span>
          <div>
            <h2>Telemetría SSE en tiempo real</h2>
            <p>Aforo, ritmo de accesos y alertas de seguridad llegan a la sala de control sin recargar.</p>
          </div>
        </article>
      </aside>
    </main>
  `,
})
export class LoginPage {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);

  email = 'organizador@pase.example.test';
  password = 'demo-1234';
  readonly busy = signal(false);

  readonly demoAccounts = [
    { role: 'Organización', name: 'Lucía Méndez', email: 'organizador@pase.example.test' },
    { role: 'Puerta', name: 'Carlos Vega', email: 'puerta@pase.example.test' },
    { role: 'Asistente', name: 'Sofía Ruiz', email: 'asistente@pase.example.test' },
  ];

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
