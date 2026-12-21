import { Component, inject, signal } from '@angular/core';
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
    <div class="shell" [class.nav-open]="navOpen()">
      <header class="mobile-bar">
        <button type="button" class="icon-btn" (click)="navOpen.set(!navOpen())" [attr.aria-expanded]="navOpen()" aria-label="Abrir navegación">
          <lucide-icon [name]="navOpen() ? 'X' : 'Menu'" [size]="16" [strokeWidth]="1.75"></lucide-icon>
        </button>
        <a [routerLink]="homeLink()" class="brand">
          <span class="brand-mark" aria-hidden="true">
            <svg viewBox="0 0 24 24" width="16" height="16" fill="none">
              <path d="M6 4.5h12A2.5 2.5 0 0 1 20.5 7v2.2a2.3 2.3 0 0 0 0 4.6V17A2.5 2.5 0 0 1 18 19.5H6A2.5 2.5 0 0 1 3.5 17v-3.2a2.3 2.3 0 0 0 0-4.6V7A2.5 2.5 0 0 1 6 4.5Z" fill="currentColor"/>
            </svg>
          </span>
          <strong>Pase</strong>
        </a>
        <button type="button" class="icon-btn" (click)="palette.toggle()" aria-label="Buscar">
          <lucide-icon name="Search" [size]="16" [strokeWidth]="1.75"></lucide-icon>
        </button>
      </header>

      @if (navOpen()) {
        <button type="button" class="nav-scrim" aria-label="Cerrar navegación" (click)="navOpen.set(false)"></button>
      }

      <aside class="sidebar">
        <a [routerLink]="homeLink()" class="brand" (click)="navOpen.set(false)">
          <span class="brand-mark" aria-hidden="true">
            <svg viewBox="0 0 24 24" width="16" height="16" fill="none">
              <path d="M6 4.5h12A2.5 2.5 0 0 1 20.5 7v2.2a2.3 2.3 0 0 0 0 4.6V17A2.5 2.5 0 0 1 18 19.5H6A2.5 2.5 0 0 1 3.5 17v-3.2a2.3 2.3 0 0 0 0-4.6V7A2.5 2.5 0 0 1 6 4.5Z" fill="currentColor"/>
            </svg>
          </span>
          <span>
            <strong>Pase</strong>
            <small>Control de accesos</small>
          </span>
        </a>

        <button type="button" class="search-trigger" (click)="palette.toggle()">
          <lucide-icon name="Search" [size]="16" [strokeWidth]="1.75"></lucide-icon>
          <span>Buscar en Pase</span>
          <kbd>⌘K</kbd>
        </button>

        <div class="nav-groups">
          <nav class="nav-group" aria-label="Operación">
            <p class="nav-label">Operación</p>
            <a routerLink="/eventos" routerLinkActive="active" (click)="navOpen.set(false)">
              <lucide-icon name="Calendar" [size]="16" [strokeWidth]="1.75"></lucide-icon>
              Eventos
            </a>
            @if (auth.isOperator() || auth.isOrganizer()) {
              <a routerLink="/control" routerLinkActive="active" (click)="navOpen.set(false)">
                <lucide-icon name="Radio" [size]="16" [strokeWidth]="1.75"></lucide-icon>
                Sala de control
              </a>
            }
            @if (auth.isOrganizer()) {
              <a routerLink="/demo-live" routerLinkActive="active" (click)="navOpen.set(false)">
                <lucide-icon name="Activity" [size]="16" [strokeWidth]="1.75"></lucide-icon>
                Modo Evento en Directo
              </a>
            }
          </nav>

          @if (auth.isAttendee() || auth.isOrganizer() || auth.isOperator()) {
            <nav class="nav-group" aria-label="Puerta y pase">
              <p class="nav-label">Puerta y pase</p>
              @if (auth.isAttendee() || auth.isOrganizer()) {
                <a routerLink="/pass" routerLinkActive="active" (click)="navOpen.set(false)">
                  <lucide-icon name="Ticket" [size]="16" [strokeWidth]="1.75"></lucide-icon>
                  Mi pase
                </a>
              }
              @if (auth.isOperator() || auth.isOrganizer()) {
                <a routerLink="/scanner" routerLinkActive="active" (click)="navOpen.set(false)">
                  <lucide-icon name="ScanLine" [size]="16" [strokeWidth]="1.75"></lucide-icon>
                  Escáner de puerta
                </a>
              }
            </nav>
          }

          @if (auth.isOrganizer()) {
            <nav class="nav-group" aria-label="Cumplimiento">
              <p class="nav-label">Cumplimiento</p>
              <a routerLink="/audit" routerLinkActive="active" (click)="navOpen.set(false)">
                <lucide-icon name="ClipboardList" [size]="16" [strokeWidth]="1.75"></lucide-icon>
                Auditoría y Webhooks
              </a>
              <a class="nav-link" href="/docs" (click)="navOpen.set(false)">
                <lucide-icon name="BookOpen" [size]="16" [strokeWidth]="1.75"></lucide-icon>
                Documentación API
              </a>
            </nav>
          }
        </div>

        <div class="sidebar-footer">
          <div class="who">
            <strong>{{ auth.user()?.fullName }}</strong>
            <span class="role-badge">{{ roleLabel() }}</span>
          </div>
          <div class="footer-actions">
            <button type="button" class="icon-btn" (click)="theme.toggle()" [attr.aria-label]="theme.theme() === 'dark' ? 'Cambiar a modo claro' : 'Cambiar a modo oscuro'">
              <lucide-icon [name]="theme.theme() === 'dark' ? 'Sun' : 'Moon'" [size]="16" [strokeWidth]="1.75"></lucide-icon>
            </button>
            <button type="button" class="ghost-btn" (click)="logout()">Salir</button>
          </div>
        </div>
      </aside>

      <div class="shell-body">
        <main class="shell-main">
          <router-outlet />
        </main>
      </div>
    </div>
    <app-command-palette #palette />
    <ngx-sonner-toaster position="top-right" richColors />
  `,
})
export class Shell {
  readonly auth = inject(AuthService);
  readonly theme = inject(ThemeService);
  readonly navOpen = signal(false);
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
