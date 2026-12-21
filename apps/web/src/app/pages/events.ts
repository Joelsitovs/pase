import { DatePipe } from '@angular/common';
import { Component, OnInit, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { BrnButton } from '@spartan-ng/brain/button';
import { BrnInput } from '@spartan-ng/brain/input';
import { toast } from 'ngx-sonner';
import { apiErrorMessage } from '../core/api';
import { AuthService } from '../core/auth.service';
import { CatalogService } from '../core/catalog.service';
import { EVENT_STATUS_LABEL, EventItem } from '../core/models';

@Component({
  selector: 'app-events',
  imports: [DatePipe, FormsModule, RouterLink, BrnButton, BrnInput],
  template: `
    <section class="page-head">
      <div>
        <p class="eyebrow">Programación</p>
        <h1>Eventos</h1>
        <p class="muted">Recintos, aforo y estado operativo de cada cita.</p>
      </div>
      @if (auth.isOrganizer()) {
        <button brnButton class="primary-btn" type="button" (click)="showForm.set(!showForm())">
          {{ showForm() ? 'Cerrar' : 'Nuevo evento' }}
        </button>
      }
    </section>

    @if (showForm()) {
      <form class="card form-grid" (ngSubmit)="create()">
        <label>Nombre <input brnInput name="name" [(ngModel)]="form.name" required /></label>
        <label>Slug <input brnInput name="slug" [(ngModel)]="form.slug" required /></label>
        <label>Recinto <input brnInput name="venue" [(ngModel)]="form.venueName" required /></label>
        <label>Ciudad <input brnInput name="city" [(ngModel)]="form.city" required /></label>
        <label>Inicio <input brnInput name="starts" type="datetime-local" [(ngModel)]="form.startsAt" required /></label>
        <label>Fin <input brnInput name="ends" type="datetime-local" [(ngModel)]="form.endsAt" required /></label>
        <label>Aforo <input brnInput name="cap" type="number" [(ngModel)]="form.totalCapacity" required /></label>
        <button brnButton class="primary-btn" type="submit">Crear evento</button>
      </form>
    }

    <div class="event-grid">
      @for (event of events(); track event.id) {
        <a class="event-card" [routerLink]="['/eventos', event.id]">
          <span class="status" [attr.data-status]="event.status">{{ statusLabel(event) }}</span>
          <h2>{{ event.name }}</h2>
          <p>{{ event.venueName }} · {{ event.city }}</p>
          <small>{{ event.startsAt | date: 'd MMM y, HH:mm' }} · aforo {{ event.totalCapacity }}</small>
        </a>
      } @empty {
        <p class="muted">No hay eventos visibles para tu cuenta.</p>
      }
    </div>
  `,
})
export class EventsPage implements OnInit {
  readonly auth = inject(AuthService);
  private readonly catalog = inject(CatalogService);
  readonly events = signal<EventItem[]>([]);
  readonly showForm = signal(false);
  form = {
    name: '',
    slug: '',
    venueName: '',
    city: '',
    startsAt: '',
    endsAt: '',
    totalCapacity: 500,
  };

  async ngOnInit(): Promise<void> {
    await this.reload();
  }

  statusLabel(event: EventItem): string {
    return EVENT_STATUS_LABEL[event.status];
  }

  async reload(): Promise<void> {
    try {
      this.events.set(await this.catalog.listEvents());
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }

  async create(): Promise<void> {
    try {
      await this.catalog.createEvent({
        name: this.form.name,
        slug: this.form.slug,
        venueName: this.form.venueName,
        city: this.form.city,
        startsAt: new Date(this.form.startsAt).toISOString(),
        endsAt: new Date(this.form.endsAt).toISOString(),
        totalCapacity: Number(this.form.totalCapacity),
        status: 'draft',
      });
      toast.success('Evento creado');
      this.showForm.set(false);
      await this.reload();
    } catch (err) {
      toast.error(apiErrorMessage(err));
    }
  }
}
