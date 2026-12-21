import { Component, computed, inject, input } from '@angular/core';
import { NgxEchartsDirective, provideEchartsCore } from 'ngx-echarts';
import type { EChartsCoreOption } from 'echarts/core';
import { LiveMetrics, REJECTION_LABEL, ZoneOccupancy } from '../core/models';
import { ThemeService } from '../core/theme.service';

@Component({
  selector: 'app-live-charts',
  imports: [NgxEchartsDirective],
  providers: [provideEchartsCore({ echarts: () => import('echarts') })],
  template: `
    <div class="chart-grid">
      <section class="card">
        <h2>Ritmo de accesos por minuto</h2>
        <div echarts [options]="paceOptions()" class="chart chart-lg"></div>
      </section>
      <section class="card">
        <h2>Ocupación por zona</h2>
        <div echarts [options]="zoneOptions()" class="chart chart-lg"></div>
      </section>
      <section class="card">
        <h2>Desglose de rechazos</h2>
        <div echarts [options]="rejectOptions()" class="chart chart-lg"></div>
      </section>
    </div>
  `,
})
export class LiveCharts {
  readonly metrics = input.required<LiveMetrics | null>();
  private readonly theme = inject(ThemeService);

  private palette() {
    const dark = this.theme.theme() === 'dark';
    return {
      text: dark ? '#d6d3cd' : '#3f3f46',
      split: dark ? '#292825' : '#eae7e0',
      granted: dark ? '#10b981' : '#047857',
      rejected: dark ? '#fb7185' : '#be123c',
      inside: dark ? '#ea580c' : '#c2410c',
      capacity: dark ? '#292825' : '#e7e5e4',
      tooltipBg: dark ? '#191918' : '#ffffff',
      tooltipBorder: dark ? '#292825' : '#e6e3dc',
      donut: dark
        ? ['#ea580c', '#f59e0b', '#c4c1b8', '#fb7185', '#9a968c']
        : ['#c2410c', '#d97706', '#52525b', '#be123c', '#78716c'],
    };
  }

  private tooltip(colors: ReturnType<LiveCharts['palette']>) {
    return {
      backgroundColor: colors.tooltipBg,
      borderColor: colors.tooltipBorder,
      borderWidth: 1,
      textStyle: { color: colors.text, fontFamily: 'Inter, sans-serif' },
    };
  }

  readonly paceOptions = computed<EChartsCoreOption>(() => {
    const metrics = this.metrics();
    const colors = this.palette();
    const timeline = metrics?.timeline ?? [];
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis', ...this.tooltip(colors) },
      legend: { data: ['Concedidos', 'Rechazos'], top: 0, textStyle: { color: colors.text } },
      grid: { left: 40, right: 16, top: 42, bottom: 58 },
      dataZoom: [{ type: 'inside' }, { type: 'slider', height: 16, bottom: 6 }],
      xAxis: {
        type: 'category',
        data: timeline.map((item) =>
          new Date(item.bucket).toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' }),
        ),
        axisLabel: { color: colors.text },
        axisLine: { lineStyle: { color: colors.split } },
      },
      yAxis: {
        type: 'value',
        axisLabel: { color: colors.text },
        splitLine: { lineStyle: { color: colors.split, type: 'dashed' } },
      },
      series: [
        {
          type: 'line',
          name: 'Concedidos',
          smooth: true,
          areaStyle: { opacity: 0.16, color: colors.granted },
          data: timeline.map((item) => item.granted),
          itemStyle: { color: colors.granted },
          lineStyle: { width: 2 },
        },
        {
          type: 'line',
          name: 'Rechazos',
          smooth: true,
          areaStyle: { opacity: 0.1, color: colors.rejected },
          data: timeline.map((item) => item.rejected),
          itemStyle: { color: colors.rejected },
          lineStyle: { width: 2 },
        },
      ],
    };
  });

  readonly zoneOptions = computed<EChartsCoreOption>(() => {
    const zones: ZoneOccupancy[] = this.metrics()?.zones ?? [];
    const colors = this.palette();
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis', ...this.tooltip(colors) },
      legend: { data: ['Ocupación', 'Libre'], top: 0, textStyle: { color: colors.text } },
      grid: { left: 110, right: 28, top: 42, bottom: 24 },
      xAxis: {
        type: 'value',
        max: 100,
        axisLabel: { color: colors.text, formatter: '{value}%' },
        splitLine: { lineStyle: { color: colors.split, type: 'dashed' } },
      },
      yAxis: { type: 'category', data: zones.map((z) => z.name), axisLabel: { color: colors.text } },
      series: [
        {
          type: 'bar',
          name: 'Ocupación',
          stack: 'occ',
          data: zones.map((z) => Number(z.percent.toFixed(1))),
          itemStyle: { color: colors.inside, borderRadius: [0, 0, 0, 0] },
        },
        {
          type: 'bar',
          name: 'Libre',
          stack: 'occ',
          data: zones.map((z) => Number(Math.max(100 - z.percent, 0).toFixed(1))),
          itemStyle: { color: colors.capacity },
        },
      ],
    };
  });

  readonly rejectOptions = computed<EChartsCoreOption>(() => {
    const rejections = this.metrics()?.rejections ?? {};
    const colors = this.palette();
    const keys = [
      'rejected_expired_qr',
      'rejected_already_used',
      'rejected_wrong_zone',
      'rejected_revoked',
      'rejected_invalid_qr',
      'rejected_capacity_full',
    ];
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'item', ...this.tooltip(colors) },
      color: colors.donut,
      series: [
        {
          type: 'pie',
          radius: ['48%', '72%'],
          data: keys.map((key) => ({ name: REJECTION_LABEL[key] ?? key, value: rejections[key] ?? 0 })),
          label: { color: colors.text },
        },
      ],
    };
  });
}
