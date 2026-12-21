import { Component, computed, inject, input } from '@angular/core';
import { NgxEchartsDirective, provideEchartsCore } from 'ngx-echarts';
import type { EChartsCoreOption } from 'echarts/core';
import { Ticket, Zone } from '../core/models';
import { ThemeService } from '../core/theme.service';

@Component({
  selector: 'app-occupancy-chart',
  imports: [NgxEchartsDirective],
  providers: [provideEchartsCore({ echarts: () => import('echarts') })],
  template: `<div echarts [options]="options()" class="chart"></div>`,
})
export class OccupancyChart {
  readonly zones = input.required<Zone[]>();
  readonly tickets = input.required<Ticket[]>();
  private readonly theme = inject(ThemeService);

  readonly options = computed<EChartsCoreOption>(() => {
    const zones = this.zones();
    const tickets = this.tickets();
    const dark = this.theme.theme() === 'dark';
    const text = dark ? '#a1a1aa' : '#52525b';
    const split = dark ? '#18181b' : '#f4f4f5';
    const inside = dark ? '#fafafa' : '#09090b';
    const capacity = dark ? '#27272a' : '#e4e4e7';
    return {
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        backgroundColor: dark ? '#fafafa' : '#09090b',
        borderWidth: 0,
        textStyle: { color: dark ? '#09090b' : '#fafafa', fontFamily: 'Geist' },
      },
      grid: { left: 36, right: 12, top: 16, bottom: 28 },
      xAxis: {
        type: 'category',
        data: zones.map((z) => z.name),
        axisLabel: { color: text, fontFamily: 'Geist' },
        axisLine: { show: false },
        axisTick: { show: false },
      },
      yAxis: {
        type: 'value',
        axisLabel: { color: text, fontFamily: 'Geist Mono' },
        splitLine: { lineStyle: { color: split, type: 'dashed' } },
      },
      series: [
        {
          type: 'bar',
          name: 'Dentro',
          data: zones.map((z) => tickets.filter((t) => t.zoneId === z.id && t.status === 'checked_in').length),
          itemStyle: { color: inside },
        },
        {
          type: 'bar',
          name: 'Aforo',
          data: zones.map((z) => z.capacity),
          itemStyle: { color: capacity },
        },
      ],
    };
  });
}
