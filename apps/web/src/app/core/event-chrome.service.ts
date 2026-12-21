import { Injectable, signal } from '@angular/core';
import { EventItem } from './models';

@Injectable({ providedIn: 'root' })
export class EventChromeService {
  readonly events = signal<EventItem[]>([]);
  readonly selectedId = signal('');
  readonly live = signal(false);
  readonly section = signal('Eventos');

  setContext(section: string, events: EventItem[], selectedId: string, live = false): void {
    this.section.set(section);
    this.events.set(events);
    this.selectedId.set(selectedId);
    this.live.set(live);
  }

  setSection(section: string, live = false): void {
    this.section.set(section);
    this.live.set(live);
  }

  select(id: string): void {
    this.selectedId.set(id);
  }

  clear(): void {
    this.events.set([]);
    this.selectedId.set('');
    this.live.set(false);
  }
}
