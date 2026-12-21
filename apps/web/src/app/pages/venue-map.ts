import { Component, computed, input, output, signal } from '@angular/core';
import { formatOccupancy, formatPct } from '../core/format';
import { GateBottleneck, VenueGateView, VenueZoneView, bottleneckForGate, zoneFill, zoneStroke } from '../core/venue-map';

interface GateAnchor {
  code: string;
  x: number;
  y: number;
}

const GATE_ANCHORS: GateAnchor[] = [
  { code: 'G-N', x: 250, y: 38 },
  { code: 'P-A', x: 42, y: 168 },
  { code: 'P-B', x: 168, y: 292 },
  { code: 'VIP-1', x: 458, y: 168 },
];

@Component({
  selector: 'app-venue-map',
  template: `
    <section class="venue-map" data-testid="venue-map">
      <div class="section-head">
        <div>
          <h2>Mapa del recinto</h2>
          <small class="muted">Recinto Ferial Sur · ocupación y pulsos de puerta en directo</small>
        </div>
        <div class="venue-legend">
          <span><i data-tone="normal"></i> Normal</span>
          <span><i data-tone="amber"></i> Aviso 85 %</span>
          <span><i data-tone="red"></i> Crítico ≥95 %</span>
        </div>
      </div>

      @if (bottlenecks().length > 0) {
        <div class="bottleneck-callout" data-testid="bottleneck-callout" role="status">
          <strong>Cuello de botella en puerta</strong>
          @for (item of bottlenecks(); track item.gate_id) {
            <p>{{ item.gate_name }} · {{ item.recommendation }}</p>
          }
        </div>
      }

      <div class="venue-map-stage">
        <svg viewBox="0 0 500 320" role="img" aria-label="Mapa arquitectónico del Recinto Ferial Sur">
          <rect x="8" y="8" width="484" height="304" rx="10" fill="#FFFFFF" stroke="#E4E4E7" stroke-width="1"></rect>
          <text x="24" y="28" class="venue-svg-kicker">RECINTO FERIAL SUR</text>

          <g class="venue-zone" [attr.data-tone]="zoneByCode('GRADA')?.tone || 'normal'" data-testid="zone-grada">
            <rect
              x="70" y="42" width="360" height="58" rx="6"
              [attr.fill]="fillFor('GRADA')"
              [attr.stroke]="strokeFor('GRADA')"
              stroke-width="1"
            ></rect>
            <text x="86" y="66" class="venue-zone-name">{{ zoneByCode('GRADA')?.name || 'Grada Norte' }}</text>
            <text x="86" y="84" class="venue-zone-meta">{{ occupancyLabel('GRADA') }}</text>
          </g>

          <g class="venue-zone" [attr.data-tone]="zoneByCode('PISTA')?.tone || 'normal'" data-testid="zone-pista">
            <rect
              x="70" y="112" width="268" height="168" rx="8"
              [attr.fill]="fillFor('PISTA')"
              [attr.stroke]="strokeFor('PISTA')"
              stroke-width="1"
            ></rect>
            <text x="86" y="140" class="venue-zone-name">{{ zoneByCode('PISTA')?.name || 'Pista General' }}</text>
            <text x="86" y="158" class="venue-zone-meta">{{ occupancyLabel('PISTA') }}</text>
            <rect x="118" y="176" width="172" height="72" rx="4" fill="none" stroke="#E4E4E7" stroke-width="1"></rect>
            <text x="204" y="216" text-anchor="middle" class="venue-svg-kicker">ESCENARIO</text>
          </g>

          <g class="venue-zone" [attr.data-tone]="zoneByCode('VIP')?.tone || 'normal'" data-testid="zone-vip">
            <rect
              x="350" y="112" width="112" height="168" rx="8"
              [attr.fill]="fillFor('VIP')"
              [attr.stroke]="strokeFor('VIP')"
              stroke-width="1"
            ></rect>
            <text x="362" y="140" class="venue-zone-name">{{ zoneByCode('VIP')?.name || 'VIP Backstage' }}</text>
            <text x="362" y="158" class="venue-zone-meta">{{ occupancyLabel('VIP') }}</text>
          </g>

          @for (gate of plottedGates(); track gate.id) {
            <g
              class="venue-gate"
              [attr.data-pulse]="gate.pulse"
              [attr.data-paused]="gate.paused"
              [attr.data-testid]="'map-gate-' + gate.code"
              (click)="selectGate(gate.id)"
              (keydown.enter)="selectGate(gate.id)"
              tabindex="0"
              role="button"
              [attr.aria-label]="gate.name"
            >
              <circle
                [attr.cx]="gate.x"
                [attr.cy]="gate.y"
                r="11"
                [attr.fill]="gate.paused ? '#fef2f2' : '#FFFFFF'"
                [attr.stroke]="gate.paused ? '#dc2626' : '#09090B'"
                stroke-width="1.25"
              ></circle>
              <circle
                class="venue-gate-pulse"
                [attr.cx]="gate.x"
                [attr.cy]="gate.y"
                r="11"
                fill="none"
                [attr.stroke]="gate.pulse === 'granted' ? '#16a34a' : gate.pulse === 'rejected' ? '#dc2626' : 'transparent'"
                stroke-width="2"
              ></circle>
              <text [attr.x]="gate.x" [attr.y]="gate.y + 3.5" text-anchor="middle" class="venue-gate-code">{{ gate.code }}</text>
            </g>
          }
        </svg>

        @if (selected(); as gate) {
          <aside class="gate-popover" data-testid="gate-popover">
            <p class="eyebrow">Inspección de puerta</p>
            <h3>{{ gate.name }}</h3>
            <p class="muted mono">{{ gate.code }}</p>
            <dl class="gate-inspect">
              <div>
                <dt>Estado</dt>
                <dd>{{ gate.paused ? 'Pausada' : 'Activa' }}</dd>
              </div>
              <div>
                <dt>Rendimiento</dt>
                <dd class="tabular">{{ gate.granted }} concedidas · {{ gate.total }} lecturas</dd>
              </div>
              <div>
                <dt>Tasa de rechazo</dt>
                <dd class="tabular">{{ formatPct(gate.rejectRatePct) }}</dd>
              </div>
            </dl>
            @if (selectedBottleneck(); as alert) {
              <p class="bottleneck-inline">{{ alert.recommendation }}</p>
            }
            @if (canControl()) {
              <button
                type="button"
                class="ghost-btn"
                data-testid="gate-popover-toggle"
                [disabled]="busy()"
                (click)="toggleSelected()"
              >
                {{ gate.paused ? 'Reanudar puerta' : 'Pausar puerta' }}
              </button>
            }
            <button type="button" class="ghost-btn" (click)="selectedId.set(null)">Cerrar</button>
          </aside>
        }
      </div>
    </section>
  `,
})
export class VenueMap {
  readonly zones = input<VenueZoneView[]>([]);
  readonly gates = input<VenueGateView[]>([]);
  readonly bottlenecks = input<GateBottleneck[]>([]);
  readonly canControl = input(false);
  readonly busy = input(false);
  readonly pauseGate = output<string>();
  readonly resumeGate = output<string>();

  readonly selectedId = signal<string | null>(null);
  readonly formatPct = formatPct;

  readonly selected = computed(() => this.gates().find((gate) => gate.id === this.selectedId()) ?? null);
  readonly selectedBottleneck = computed(() => {
    const gate = this.selected();
    return gate ? bottleneckForGate(this.bottlenecks(), gate.id) : null;
  });
  readonly plottedGates = computed(() =>
    this.gates()
      .map((gate) => {
        const anchor = GATE_ANCHORS.find((item) => item.code === gate.code) ?? fallbackAnchor(gate.code);
        return { ...gate, ...anchor };
      })
      .filter((gate) => GATE_ANCHORS.some((item) => item.code === gate.code) || this.gates().length <= 4),
  );

  zoneByCode(code: string): VenueZoneView | undefined {
    return this.zones().find((zone) => zone.code === code);
  }

  fillFor(code: string): string {
    return zoneFill(this.zoneByCode(code)?.percent ?? 0);
  }

  strokeFor(code: string): string {
    return zoneStroke(this.zoneByCode(code)?.percent ?? 0);
  }

  occupancyLabel(code: string): string {
    const zone = this.zoneByCode(code);
    if (!zone) {
      return 'Sin datos';
    }
    return `${formatOccupancy(zone.inside, zone.capacity)} · ${zone.percent.toFixed(1)} %`;
  }

  selectGate(id: string): void {
    this.selectedId.set(this.selectedId() === id ? null : id);
  }

  toggleSelected(): void {
    const gate = this.selected();
    if (!gate) {
      return;
    }
    if (gate.paused) {
      this.resumeGate.emit(gate.id);
    } else {
      this.pauseGate.emit(gate.id);
    }
  }
}

function fallbackAnchor(code: string): GateAnchor {
  return { code, x: 250, y: 300 };
}
