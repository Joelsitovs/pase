import { Component, inject } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { LucideAngularModule } from 'lucide-angular';
import { NgxSonnerToaster } from 'ngx-sonner';
import { AuthService } from '../core/auth.service';
import { homeRouteFor } from '../core/home-route';
import { ROLE_LABEL } from '../core/models';
import { ThemeService } from '../core/theme.service';
import { CommandPalette } from './command-palette';

@Component({
  selector: 'app-shell',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, LucideAngularModule, NgxSonnerToaster, CommandPalette],
  template: `
    <div class="shell">
      <header class="topbar">
        <a [routerLink]="homeLink()" class="brand">
          <span class="brand-mark">P</span>
          <span>
            <strong>Pase</strong>
            <small>Sala de control</small>
          </span>
        </a>
        <nav>
          <a routerLink="/eventos" routerLinkActive="active">Eventos</a>
          @if (auth.isAttendee() || auth.isOrganizer()) {
            <a routerLink="/pass" routerLinkActive="active">Mi pase</a>
          }
          @if (auth.isOperator() || auth.isOrganizer()) {
            <a routerLink="/scanner" routerLinkActive="active">Escáner</a>
            <a routerLink="/control" routerLinkActive="active">Control</a>
          }
          @if (auth.isOrganizer()) {
            <a routerLink="/audit" routerLinkActive="active">Auditoría</a>
            <a routerLink="/demo-live" routerLinkActive="active" class="nav-live">Modo Evento en Directo</a>
          }
        </nav>
        <div class="topbar-actions">
          <button type="button" class="ghost-btn" (click)="palette.toggle()">⌘K</button>
          <button type="button" class="ghost-btn" (click)="theme.toggle()">
            <lucide-icon [name]="theme.theme() === 'dark' ? 'Sun' : 'Moon'" [size]="16"></lucide-icon>
          </button>
          <div class="who">
            <strong>{{ auth.user()?.fullName }}</strong>
            <small>{{ roleLabel() }}</small>
          </div>
          <button type="button" class="ghost-btn" (click)="logout()">Salir</button>
        </div>
      </header>
      <main class="shell-main">
        <router-outlet />
      </main>
    </div>
    <app-command-palette #palette />
    <ngx-sonner-toaster position="top-right" richColors />
  `,
})
export class Shell {
  readonly auth = inject(AuthService);
  readonly theme = inject(ThemeService);
  private readonly router = inject(Router);

  roleLabel(): string {
    const role = this.auth.user()?.role;
    return role ? ROLE_LABEL[role] : '';
  }

  homeLink(): string {
    return homeRouteFor(this.auth.user()?.role);
  }

  async logout(): Promise<void> {
    await this.auth.logout();
    await this.router.navigateByUrl('/login');
  }
}
