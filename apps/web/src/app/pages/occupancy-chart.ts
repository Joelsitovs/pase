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
    const text = dark ? '#d6d3cd' : '#3f3f46';
    const split = dark ? '#292825' : '#eae7e0';
    const inside = dark ? '#ea580c' : '#c2410c';
    const capacity = dark ? '#292825' : '#e7e5e4';
    return {
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        backgroundColor: dark ? '#191918' : '#ffffff',
        borderColor: dark ? '#292825' : '#e6e3dc',
        textStyle: { color: text },
      },
      grid: { left: 36, right: 12, top: 24, bottom: 28 },
      xAxis: {
        type: 'category',
        data: zones.map((z) => z.name),
        axisLabel: { color: text },
      },
      yAxis: {
        type: 'value',
        axisLabel: { color: text },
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
