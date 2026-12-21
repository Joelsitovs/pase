import { Routes } from '@angular/router';
import { authGuard, guestGuard } from './core/auth.guard';

export const routes: Routes = [
  {
    path: 'login',
    canActivate: [guestGuard],
    loadComponent: () => import('./pages/login').then((m) => m.LoginPage),
  },
  {
    path: 'transfer/:token',
    loadComponent: () => import('./pages/transfer').then((m) => m.TransferPage),
  },
  {
    path: 'pass/magic/:token',
    loadComponent: () => import('./pages/magic-pass').then((m) => m.MagicPassPage),
  },
  {
    path: '',
    canActivate: [authGuard],
    loadComponent: () => import('./layout/shell').then((m) => m.Shell),
    children: [
      { path: '', pathMatch: 'full', redirectTo: 'eventos' },
      {
        path: 'eventos',
        loadComponent: () => import('./pages/events').then((m) => m.EventsPage),
      },
      {
        path: 'eventos/:id',
        loadComponent: () => import('./pages/event-detail').then((m) => m.EventDetailPage),
      },
      {
        path: 'pass',
        loadComponent: () => import('./pages/pass').then((m) => m.PassPage),
      },
      {
        path: 'pass/:ticketId',
        loadComponent: () => import('./pages/pass').then((m) => m.PassPage),
      },
      {
        path: 'scanner',
        loadComponent: () => import('./pages/scanner').then((m) => m.ScannerPage),
      },
      {
        path: 'scanner/:gateId',
        loadComponent: () => import('./pages/scanner').then((m) => m.ScannerPage),
      },
      {
        path: 'control',
        loadComponent: () => import('./pages/control').then((m) => m.ControlPage),
      },
      {
        path: 'events/:id/live',
        loadComponent: () => import('./pages/control').then((m) => m.ControlPage),
      },
      {
        path: 'demo-live',
        loadComponent: () => import('./pages/demo-live').then((m) => m.DemoLivePage),
      },
      {
        path: 'audit',
        loadComponent: () => import('./pages/audit').then((m) => m.AuditPage),
      },
      {
        path: 'events/:id/audit',
        loadComponent: () => import('./pages/audit').then((m) => m.AuditPage),
      },
    ],
  },
  { path: '**', redirectTo: 'eventos' },
];
