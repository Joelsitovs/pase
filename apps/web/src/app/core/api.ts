import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

@Injectable({ providedIn: 'root' })
export class ApiClient {
  private readonly http = inject(HttpClient);

  get<T>(path: string): Promise<T> {
    return firstValueFrom(this.http.get<T>(path, { withCredentials: true }));
  }

  post<T>(path: string, body?: unknown): Promise<T> {
    return firstValueFrom(this.http.post<T>(path, body ?? {}, { withCredentials: true }));
  }

  patch<T>(path: string, body: unknown): Promise<T> {
    return firstValueFrom(this.http.patch<T>(path, body, { withCredentials: true }));
  }

  delete(path: string): Promise<void> {
    return firstValueFrom(this.http.delete<void>(path, { withCredentials: true }));
  }
}

export function apiErrorMessage(err: unknown): string {
  if (err instanceof HttpErrorResponse) {
    const body = err.error as { error?: string } | null;
    if (body?.error) {
      return body.error;
    }
    if (err.status === 0) {
      return 'No hay conexión con el servidor.';
    }
  }
  return 'Ha ocurrido un error inesperado.';
}
