import { Injectable, signal } from '@angular/core';

const STORAGE_KEY = 'pase-theme';

@Injectable({ providedIn: 'root' })
export class ThemeService {
  readonly theme = signal<'dark' | 'light'>('light');

  constructor() {
    const stored = localStorage.getItem(STORAGE_KEY);
    const next = stored === 'dark' ? 'dark' : 'light';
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
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
      meta.setAttribute('content', theme === 'dark' ? '#09090B' : '#FFFFFF');
    }
  }
}
