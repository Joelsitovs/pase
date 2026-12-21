import { Injectable, computed, inject, signal } from '@angular/core';
import { ApiClient } from './api';
import { User } from './models';

@Injectable({ providedIn: 'root' })
export class AuthService {
  private readonly api = inject(ApiClient);
  readonly user = signal<User | null>(null);
  readonly ready = signal(false);
  readonly isOrganizer = computed(() => this.user()?.role === 'organizador');
  readonly isOperator = computed(() => this.user()?.role === 'operario_puerta');
  readonly isAttendee = computed(() => this.user()?.role === 'asistente');

  async restore(): Promise<void> {
    try {
      const me = await this.api.get<User>('/api/v1/auth/me');
      this.user.set(me);
    } catch {
      this.user.set(null);
    } finally {
      this.ready.set(true);
    }
  }

  async login(email: string, password: string): Promise<User> {
    const user = await this.api.post<User>('/api/v1/auth/login', { email, password });
    this.user.set(user);
    return user;
  }

  async logout(): Promise<void> {
    try {
      await this.api.post('/api/v1/auth/logout');
    } finally {
      this.user.set(null);
    }
  }
}
