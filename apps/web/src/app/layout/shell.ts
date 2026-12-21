import { Component, OnInit, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { NavigationEnd, Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { LucideAngularModule } from 'lucide-angular';
import { NgxSonnerToaster } from 'ngx-sonner';
import { filter } from 'rxjs';
import { AuthService } from '../core/auth.service';
import { CatalogService } from '../core/catalog.service';
import { EventChromeService } from '../core/event-chrome.service';
import { homeRouteFor } from '../core/home-route';
import { ROLE_LABEL } from '../core/models';
import { ThemeService } from '../core/theme.service';
import { CommandPalette } from './command-palette';

@Component({
  selector: 'app-shell',
  imports: [FormsModule, RouterOutlet, RouterLink, RouterLinkActive, LucideAngularModule, NgxSonnerToaster, CommandPalette],
  template: `
    <div class="shell" [class.nav-open]="navOpen()">
      <header class="mobile-bar">
        <button type="button" class="icon-btn" (click)="navOpen.set(!navOpen())" [attr.aria-expanded]="navOpen()" aria-label="Abrir navegación">
          <lucide-icon [name]="navOpen() ? 'X' : 'Menu'" [size]="16" [strokeWidth]="1.75"></lucide-icon>
        </button>
        <a [routerLink]="homeLink()" class="brand">
          <span class="brand-mark" aria-hidden="true">
            <svg viewBox="0 0 18 18" width="18" height="18" fill="none">
              <rect x="2.2" y="3.2" width="13.6" height="11.6" rx="1.4" stroke="currentColor" stroke-width="1.5"/>
              <path d="M6.4 3.2v11.6" stroke="currentColor" stroke-width="1.5"/>
              <circle cx="4.3" cy="9" r="0.7" fill="currentColor"/>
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
            <svg viewBox="0 0 18 18" width="18" height="18" fill="none">
              <rect x="2.2" y="3.2" width="13.6" height="11.6" rx="1.4" stroke="currentColor" stroke-width="1.5"/>
              <path d="M6.4 3.2v11.6" stroke="currentColor" stroke-width="1.5"/>
              <circle cx="4.3" cy="9" r="0.7" fill="currentColor"/>
            </svg>
          </span>
          <strong>Pase</strong>
        </a>

        <button type="button" class="search-trigger" (click)="palette.toggle()">
          <lucide-icon name="Search" [size]="16" [strokeWidth]="1.75"></lucide-icon>
          <span>Buscar</span>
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
        <header class="topbar">
          <nav class="crumb" aria-label="Migas de pan">
            <span>Pase</span>
            <span>/</span>
            <strong>{{ chrome.section() }}</strong>
          </nav>
          @if (chrome.live()) {
            <span class="live-badge pulse" data-status="live">En directo</span>
          }
          @if (chrome.events().length > 0) {
            <select class="topbar-event" [ngModel]="chrome.selectedId()" (ngModelChange)="changeEvent($event)" aria-label="Seleccionar evento">
              @for (item of chrome.events(); track item.id) {
                <option [value]="item.id">{{ item.name }}</option>
              }
            </select>
          }
        </header>
        <main class="shell-main">
          <router-outlet />
        </main>
      </div>
    </div>
    <app-command-palette #palette />
    <ngx-sonner-toaster position="top-right" richColors />
  `,
})
export class Shell implements OnInit {
  readonly auth = inject(AuthService);
  readonly theme = inject(ThemeService);
  readonly chrome = inject(EventChromeService);
  readonly navOpen = signal(false);
  private readonly router = inject(Router);
  private readonly catalog = inject(CatalogService);

  ngOnInit(): void {
    this.syncSection(this.router.url);
    this.router.events.pipe(filter((event) => event instanceof NavigationEnd)).subscribe((event) => {
      this.syncSection(event.urlAfterRedirects);
    });
    void this.loadEvents();
  }

  roleLabel(): string {
    const role = this.auth.user()?.role;
    return role ? ROLE_LABEL[role] : '';
  }

  homeLink(): string {
    return homeRouteFor(this.auth.user()?.role);
  }

  async changeEvent(id: string): Promise<void> {
    this.chrome.select(id);
    const url = this.router.url;
    if (url.includes('/audit')) {
      await this.router.navigate(['/events', id, 'audit']);
      return;
    }
    if (url.startsWith('/control') || url.includes('/live')) {
      await this.router.navigate(['/events', id, 'live']);
      return;
    }
    if (url.startsWith('/eventos/')) {
      await this.router.navigate(['/eventos', id]);
    }
  }

  async logout(): Promise<void> {
    this.chrome.clear();
    await this.auth.logout();
    await this.router.navigateByUrl('/login');
  }

  private async loadEvents(): Promise<void> {
    try {
      const events = await this.catalog.listEvents();
      if (this.chrome.events().length === 0) {
        const live = events.find((item) => item.status === 'live') ?? events[0];
        this.chrome.setContext(this.chrome.section(), events, live?.id ?? '', live?.status === 'live');
      }
    } catch {
      // El selector superior es auxiliar; cada vista sigue cargando su propio catálogo.
    }
  }

  private syncSection(url: string): void {
    if (url.startsWith('/control') || url.includes('/live')) {
      this.chrome.setSection('Sala de control', true);
      return;
    }
    if (url.startsWith('/demo-live')) {
      this.chrome.setSection('Modo Evento en Directo', true);
      return;
    }
    if (url.includes('/audit')) {
      this.chrome.setSection('Auditoría', false);
      return;
    }
    if (url.startsWith('/pass')) {
      this.chrome.setSection('Mi pase', false);
      return;
    }
    if (url.startsWith('/scanner')) {
      this.chrome.setSection('Escáner de puerta', false);
      return;
    }
    if (url.startsWith('/eventos/')) {
      this.chrome.setSection('Ficha del evento', false);
      return;
    }
    this.chrome.setSection('Eventos', false);
  }
}
