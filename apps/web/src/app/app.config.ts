import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideHttpClient, withFetch } from '@angular/common/http';
import { provideRouter, withViewTransitions } from '@angular/router';
import {
  Calendar,
  LucideIconProvider,
  LUCIDE_ICONS,
  Moon,
  Radio,
  ShieldCheck,
  Sun,
  Ticket,
} from 'lucide-angular';
import { routes } from './app.routes';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideHttpClient(withFetch()),
    provideRouter(routes, withViewTransitions()),
    {
      provide: LUCIDE_ICONS,
      multi: true,
      useValue: new LucideIconProvider({ Calendar, Moon, Radio, ShieldCheck, Sun, Ticket }),
    },
  ],
};
