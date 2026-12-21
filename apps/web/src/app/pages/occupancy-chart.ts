import { Component, computed, input } from '@angular/core';
import { NgxEchartsDirective, provideEchartsCore } from 'ngx-echarts';
import type { EChartsCoreOption } from 'echarts/core';
import { Ticket, Zone } from '../core/models';

@Component({
  selector: 'app-occupancy-chart',
  imports: [NgxEchartsDirective],
  providers: [provideEchartsCore({ echarts: () => import('echarts') })],
  template: `<div echarts [options]="options()" class="chart"></div>`,
})
export class OccupancyChart {
  readonly zones = input.required<Zone[]>();
  readonly tickets = input.required<Ticket[]>();

  readonly options = computed<EChartsCoreOption>(() => {
    const zones = this.zones();
    const tickets = this.tickets();
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis' },
      grid: { left: 36, right: 12, top: 24, bottom: 28 },
      xAxis: {
        type: 'category',
        data: zones.map((z) => z.name),
        axisLabel: { color: '#94a3b8' },
      },
      yAxis: { type: 'value', axisLabel: { color: '#94a3b8' }, splitLine: { lineStyle: { color: '#1e293b' } } },
      series: [
        {
          type: 'bar',
          name: 'Dentro',
          data: zones.map((z) => tickets.filter((t) => t.zoneId === z.id && t.status === 'checked_in').length),
          itemStyle: { color: '#22d3ee' },
        },
        {
          type: 'bar',
          name: 'Aforo',
          data: zones.map((z) => z.capacity),
          itemStyle: { color: '#334155' },
        },
      ],
    };
  });
}
