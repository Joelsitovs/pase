import { Component, HostListener, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { CatalogService } from '../core/catalog.service';
import { CommandItem, searchCommands } from '../core/command-search';
import { ThemeService } from '../core/theme.service';
import { AuthService } from '../core/auth.service';

@Component({
  selector: 'app-command-palette',
  template: `
    @if (open()) {
      <div class="palette-overlay">
        <button class="palette-backdrop" type="button" aria-label="Cerrar paleta" (click)="open.set(false)"></button>
        <div class="palette-panel" role="dialog" aria-label="Paleta de comandos">
          <input
            class="palette-input"
            type="search"
            placeholder="Buscar eventos, zonas, puertas o acciones…"
            [value]="query()"
            (input)="onQuery($event)"
          />
          <ul class="palette-list">
            @for (item of results(); track item.id; let i = $index) {
              <li>
                <button type="button" [class.active]="i === cursor()" (click)="run(item)">
                  <span class="kind">{{ item.kind }}</span>
                  <span>
                    <strong>{{ item.title }}</strong>
                    <small>{{ item.subtitle }}</small>
                  </span>
                </button>
              </li>
            } @empty {
              <li class="empty">Sin coincidencias</li>
            }
          </ul>
          <p class="palette-hint">Usa ↑ ↓ y Enter · Esc para cerrar</p>
        </div>
      </div>
    }
  `,
})
export class CommandPalette {
  private readonly catalog = inject(CatalogService);
  private readonly router = inject(Router);
  private readonly theme = inject(ThemeService);
  private readonly auth = inject(AuthService);

  readonly open = signal(false);
  readonly query = signal('');
  readonly cursor = signal(0);
  readonly items = signal<CommandItem[]>([]);
  readonly results = computed(() => searchCommands(this.items(), this.query()));

  @HostListener('window:keydown', ['$event'])
  onKey(event: KeyboardEvent): void {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
      event.preventDefault();
      void this.toggle();
      return;
    }
    if (!this.open()) {
      return;
    }
    if (event.key === 'Escape') {
      this.open.set(false);
    }
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      this.cursor.update((n) => Math.min(n + 1, Math.max(this.results().length - 1, 0)));
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      this.cursor.update((n) => Math.max(n - 1, 0));
    }
    if (event.key === 'Enter') {
      const item = this.results()[this.cursor()];
      if (item) {
        void this.run(item);
      }
    }
  }

  onQuery(event: Event): void {
    this.query.set((event.target as HTMLInputElement).value);
    this.cursor.set(0);
  }

  async toggle(): Promise<void> {
    if (this.open()) {
      this.open.set(false);
      return;
    }
    await this.load();
    this.query.set('');
    this.cursor.set(0);
    this.open.set(true);
    window.setTimeout(() => document.querySelector<HTMLInputElement>('.palette-input')?.focus(), 0);
  }

  async run(item: CommandItem): Promise<void> {
    this.open.set(false);
    if (item.action === 'theme') {
      this.theme.toggle();
      return;
    }
    if (item.action === 'logout') {
      await this.auth.logout();
      await this.router.navigateByUrl('/login');
      return;
    }
    if (item.route) {
      await this.router.navigateByUrl(item.route);
    }
  }

  private async load(): Promise<void> {
    const role = this.auth.user()?.role;
    const actions: CommandItem[] = [
      { id: 'go-events', kind: 'acción', title: 'Ir a eventos', subtitle: 'Panel principal', route: '/eventos' },
      { id: 'theme', kind: 'acción', title: 'Cambiar tema', subtitle: 'Claro / oscuro', action: 'theme' },
      { id: 'logout', kind: 'acción', title: 'Cerrar sesión', subtitle: 'Salir de Pase', action: 'logout' },
    ];
    if (role === 'asistente' || role === 'organizador') {
      actions.unshift({ id: 'go-pass', kind: 'acción', title: 'Abrir mi pase', subtitle: 'QR rotativo de 15 segundos', route: '/pass' });
    }
    if (role === 'operario_puerta' || role === 'organizador') {
      actions.unshift({
        id: 'go-scanner',
        kind: 'acción',
        title: 'Abrir escáner de puerta',
        subtitle: 'Validar entradas, salidas y cola sin conexión',
        route: '/scanner',
      });
      actions.unshift({
        id: 'go-control',
        kind: 'acción',
        title: 'Abrir sala de control en directo',
        subtitle: 'Aforo, gráficas y alertas SSE',
        route: '/control',
      });
    }
    if (role === 'organizador') {
      actions.unshift({
        id: 'go-audit',
        kind: 'acción',
        title: 'Auditoría e Integraciones',
        subtitle: 'CSV de accesos y webhooks HMAC de ticketeras',
        route: '/audit',
      });
      actions.unshift({
        id: 'go-demo-live',
        kind: 'acción',
        title: 'Modo Evento en Directo',
        subtitle: 'Pase rotativo, torno y avalancha de 50 accesos',
        route: '/demo-live',
      });
    }
    try {
      const data = await this.catalog.search();
      const events = data.events.map((e) => ({
        id: e.id,
        kind: 'evento' as const,
        title: e.name,
        subtitle: `${e.city} · ${e.venueName}`,
        route: `/eventos/${e.id}`,
      }));
      const zones = data.zones.map((z) => ({
        id: z.id,
        kind: 'zona' as const,
        title: z.name,
        subtitle: z.code,
        route: `/eventos/${z.eventId}`,
      }));
      const gates = data.gates.map((g) => ({
        id: g.id,
        kind: 'puerta' as const,
        title: g.name,
        subtitle: g.code,
        route: `/scanner/${g.id}`,
      }));
      this.items.set([...actions, ...events, ...zones, ...gates]);
    } catch {
      this.items.set(actions);
    }
  }
}
