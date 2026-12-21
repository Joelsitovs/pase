import { ApplicationConfig, LOCALE_ID, provideBrowserGlobalErrorListeners } from '@angular/core';
import { registerLocaleData } from '@angular/common';
import { provideHttpClient, withFetch } from '@angular/common/http';
import { provideRouter, withViewTransitions } from '@angular/router';
import localeEs from '@angular/common/locales/es';
import {
  Activity,
  BookOpen,
  Calendar,
  ClipboardList,
  Database,
  LogOut,
  LucideIconProvider,
  LUCIDE_ICONS,
  Menu,
  Moon,
  Radio,
  ScanLine,
  Search,
  ShieldCheck,
  Sun,
  Ticket,
  Timer,
  X,
} from 'lucide-angular';
import { routes } from './app.routes';

registerLocaleData(localeEs);

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    { provide: LOCALE_ID, useValue: 'es' },
    provideHttpClient(withFetch()),
    provideRouter(routes, withViewTransitions()),
    {
      provide: LUCIDE_ICONS,
      multi: true,
      useValue: new LucideIconProvider({
        Activity,
        BookOpen,
        Calendar,
        ClipboardList,
        Database,
        LogOut,
        Menu,
        Moon,
        Radio,
        ScanLine,
        Search,
        ShieldCheck,
        Sun,
        Ticket,
        Timer,
        X,
      }),
    },
  ],
};
