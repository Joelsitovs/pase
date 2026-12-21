import { Gate, GateThroughput, LiveMetrics, ZoneOccupancy, occupancyTone } from './models';

export type GatePulse = 'granted' | 'rejected' | null;

export interface VenueGateView {
  id: string;
  name: string;
  code: string;
  zoneId: string;
  paused: boolean;
  granted: number;
  rejected: number;
  total: number;
  rejectRatePct: number;
  pulse: GatePulse;
}

export interface VenueZoneView {
  id: string;
  name: string;
  code: string;
  percent: number;
  inside: number;
  capacity: number;
  tone: 'normal' | 'amber' | 'red';
}

export interface GateBottleneck {
  gate_id: string;
  gate_name: string;
  gate_code: string;
  reason: string;
  scans: number;
  rejections: number;
  paused_attempts: number;
  alternative_gate_id?: string;
  alternative_gate_name?: string;
  alternative_gate_code?: string;
  recommendation: string;
}

export function zoneFill(percent: number): string {
  const tone = occupancyTone(percent);
  if (tone === 'red') {
    return '#fef2f2';
  }
  if (tone === 'amber') {
    return '#fffbeb';
  }
  const alpha = Math.min(0.18, 0.04 + percent / 700);
  return `rgba(9, 9, 11, ${alpha.toFixed(3)})`;
}

export function zoneStroke(percent: number): string {
  const tone = occupancyTone(percent);
  if (tone === 'red') {
    return '#dc2626';
  }
  if (tone === 'amber') {
    return '#d97706';
  }
  return '#e4e4e7';
}

export function rejectRatePct(granted: number, rejected: number): number {
  const total = granted + rejected;
  if (total <= 0) {
    return 0;
  }
  return (rejected / total) * 100;
}

export function buildVenueZones(metrics: LiveMetrics | null): VenueZoneView[] {
  return (metrics?.zones ?? []).map((zone: ZoneOccupancy) => ({
    id: zone.zone_id,
    name: zone.name,
    code: zone.code,
    percent: zone.percent,
    inside: zone.current_inside,
    capacity: zone.capacity,
    tone: occupancyTone(zone.percent),
  }));
}

export function buildVenueGates(
  gates: Gate[],
  metrics: LiveMetrics | null,
  pulses: Record<string, GatePulse>,
): VenueGateView[] {
  const throughput = new Map((metrics?.gates ?? []).map((item: GateThroughput) => [item.gate_id, item]));
  return gates.map((gate) => {
    const stats = throughput.get(gate.id);
    const granted = stats?.granted ?? 0;
    const rejected = stats?.rejected ?? 0;
    return {
      id: gate.id,
      name: gate.name,
      code: gate.code,
      zoneId: gate.zoneId,
      paused: gate.isPaused === true || gate.status === 'paused',
      granted,
      rejected,
      total: stats?.total ?? granted + rejected,
      rejectRatePct: rejectRatePct(granted, rejected),
      pulse: pulses[gate.id] ?? null,
    };
  });
}

export function bottleneckForGate(items: GateBottleneck[] | undefined, gateId: string): GateBottleneck | null {
  return (items ?? []).find((item) => item.gate_id === gateId) ?? null;
}
