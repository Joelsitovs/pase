import { Injectable, signal } from '@angular/core';

const STORAGE_KEY = 'pase-theme';

@Injectable({ providedIn: 'root' })
export class ThemeService {
  readonly theme = signal<'dark' | 'light'>('dark');

  constructor() {
    const stored = localStorage.getItem(STORAGE_KEY);
    const next = stored === 'light' ? 'light' : 'dark';
    this.apply(next);
  }

  toggle(): void {
    this.apply(this.theme() === 'dark' ? 'light' : 'dark');
  }

  apply(theme: 'dark' | 'light'): void {
    this.theme.set(theme);
    document.documentElement.classList.toggle('dark', theme === 'dark');
    document.documentElement.classList.toggle('light', theme === 'light');
    localStorage.setItem(STORAGE_KEY, theme);
  }
}
