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
        <p class="eyebrow">Control de sala · Fase 4</p>
        <h1>Pase</h1>
        <p class="lede">Accesos en directo con QR rotativo anti-clonado. Entra con una cuenta de demostración o con tu correo.</p>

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
      </section>
      <aside class="login-aside">
        <div>
          <lucide-icon name="Radio" [size]="22"></lucide-icon>
          <h2>Sala de control</h2>
          <p>Eventos, zonas, puertas y aforo en una sola vista operativa.</p>
        </div>
        <div>
          <lucide-icon name="ShieldCheck" [size]="22"></lucide-icon>
          <h2>QR de 15 segundos</h2>
          <p>Cada código caduca al siguiente paso. Un clon antiguo se rechaza en puerta.</p>
        </div>
        <div>
          <lucide-icon name="Ticket" [size]="22"></lucide-icon>
          <h2>Un billete, un acceso</h2>
          <p>La validación es atómica: dos lecturas simultáneas nunca conceden las dos.</p>
        </div>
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
