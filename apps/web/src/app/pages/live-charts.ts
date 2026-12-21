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
      text: dark ? '#a1a1aa' : '#52525b',
      axis: dark ? '#71717a' : '#71717a',
      split: dark ? '#18181b' : '#f4f4f5',
      granted: dark ? '#fafafa' : '#09090b',
      rejected: '#dc2626',
      inside: dark ? '#fafafa' : '#09090b',
      capacity: dark ? '#27272a' : '#e4e4e7',
      tooltipBg: dark ? '#fafafa' : '#09090b',
      tooltipText: dark ? '#09090b' : '#fafafa',
      donut: dark
        ? ['#fafafa', '#a1a1aa', '#71717a', '#ef4444', '#f59e0b']
        : ['#09090b', '#52525b', '#a1a1aa', '#dc2626', '#d97706'],
    };
  }

  private tooltip(colors: ReturnType<LiveCharts['palette']>) {
    return {
      backgroundColor: colors.tooltipBg,
      borderWidth: 0,
      textStyle: { color: colors.tooltipText, fontFamily: 'Geist, sans-serif', fontSize: 12 },
    };
  }

  readonly paceOptions = computed<EChartsCoreOption>(() => {
    const metrics = this.metrics();
    const colors = this.palette();
    const timeline = metrics?.timeline ?? [];
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis', ...this.tooltip(colors) },
      legend: { data: ['Concedidos', 'Rechazos'], top: 0, textStyle: { color: colors.text, fontFamily: 'Geist' } },
      grid: { left: 36, right: 12, top: 36, bottom: 28 },
      xAxis: {
        type: 'category',
        data: timeline.map((item) =>
          new Date(item.bucket).toLocaleTimeString('es-ES', { hour: '2-digit', minute: '2-digit' }),
        ),
        axisLabel: { color: colors.axis, fontFamily: 'Geist Mono', fontSize: 11 },
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { show: false },
      },
      yAxis: {
        type: 'value',
        axisLabel: { color: colors.axis, fontFamily: 'Geist Mono', fontSize: 11 },
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { lineStyle: { color: colors.split, type: 'dashed' } },
      },
      series: [
        {
          type: 'line',
          name: 'Concedidos',
          smooth: true,
          showSymbol: false,
          symbol: 'circle',
          symbolSize: 6,
          areaStyle: { opacity: 0.06, color: colors.granted },
          data: timeline.map((item) => item.granted),
          itemStyle: { color: colors.granted },
          lineStyle: { width: 1.5, color: colors.granted },
          emphasis: { scale: false },
        },
        {
          type: 'line',
          name: 'Rechazos',
          smooth: true,
          showSymbol: false,
          symbol: 'circle',
          symbolSize: 6,
          areaStyle: { opacity: 0.06, color: colors.rejected },
          data: timeline.map((item) => item.rejected),
          itemStyle: { color: colors.rejected },
          lineStyle: { width: 1.5, color: colors.rejected },
          emphasis: { scale: false },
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
      legend: { show: false },
      grid: { left: 100, right: 16, top: 12, bottom: 24 },
      xAxis: {
        type: 'value',
        max: 100,
        axisLabel: { color: colors.axis, formatter: '{value}%', fontFamily: 'Geist Mono', fontSize: 11 },
        axisLine: { show: false },
        splitLine: { lineStyle: { color: colors.split, type: 'dashed' } },
      },
      yAxis: {
        type: 'category',
        data: zones.map((z) => z.name),
        axisLabel: { color: colors.text, fontFamily: 'Geist', fontSize: 12 },
        axisLine: { show: false },
        axisTick: { show: false },
      },
      series: [
        {
          type: 'bar',
          name: 'Ocupación',
          data: zones.map((z) => Number(z.percent.toFixed(1))),
          barWidth: 8,
          showBackground: true,
          backgroundStyle: { color: colors.capacity },
          itemStyle: { color: colors.inside },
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
          radius: ['52%', '72%'],
          data: keys.map((key) => ({ name: REJECTION_LABEL[key] ?? key, value: rejections[key] ?? 0 })),
          label: { color: colors.text, fontFamily: 'Geist', fontSize: 12 },
          itemStyle: { borderColor: 'transparent', borderWidth: 0 },
        },
      ],
    };
  });
}
