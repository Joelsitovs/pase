# Pase

Pase es una plataforma de ticketing y control de accesos en directo. Cada billete lleva un **QR rotativo anti-clonado**: el código cambia cada 15 segundos y una lectura simultánea del mismo billete nunca concede dos entradas.

Esta entrega cierra el **MVP (fase 4)**: integración de ticketeras externas con HMAC-SHA256, auditoría CSV, documentación OpenAPI con Scalar, pruebas E2E y preparación de despliegue. Encima de la fase 3 (sala SSE), la fase 2 (pase móvil y escáner offline) y la fase 1 (API Go y motor TOTP). El **Sprint 1** añade la cesión segura de entradas: al aceptar se rota el secreto TOTP y el QR anterior deja de abrir cualquier puerta. El **Sprint 2** detecta patrones de fraude en puerta, publica alertas por SSE y permite pausar un torno o revocar un billete con efecto inmediato en el pase y el escáner. El **Sprint 3** registra salidas, aplica políticas de reentrada por zona, abre el pase con un enlace mágico firmado y genera un comprobante PDF.

Todos los eventos, recintos y personas de la semilla son ficticios.

## Arquitectura

```
apps/api          API Go 1.24 (chi, pgx, Clean Architecture)
apps/web          Sala de control Angular 21
apps/web/e2e      Playwright
compose.yaml      PostgreSQL 16 + API + Web
docs/despliegue.md  Cloud Run + Firebase Hosting + Neon (ensayo)
```

La API sigue Clean Architecture:

- `cmd/api` y `cmd/seed`
- `internal/domain`
- `internal/application`
- `internal/infrastructure/postgres`
- `internal/infrastructure/http`
- `internal/infrastructure/crypto`

La cookie de sesión se llama `__session` (HttpOnly, SameSite=Lax; Secure en TLS/producción). Los chequeos de vida están en `GET /livez` y `GET /readyz`. La referencia interactiva vive en [`/docs`](http://localhost:8080/docs).

## Modelo de seguridad del QR rotativo

Formato compacto:

```
PASE1.<ticket_id>.<step>.<code_hex>
```

- Ventana TOTP / HMAC-SHA256 de **15 segundos**
- Desfase configurable: ±1 paso
- Un código capturado y ya caducado responde `rejected_expired_qr`
- El secreto TOTP nunca sale de la API; el móvil solo recibe el payload vigente

`GET /api/v1/tickets/{ticketId}/qr-token` devuelve `{ payload, step, valid_until, step_seconds: 15, server_time }` para el titular y para organización.

## Concurrencia atómica en puerta

`POST /api/v1/gates/{gateId}/validate` abre una transacción, bloquea el billete con `SELECT … FOR UPDATE` y comprueba zona, revocación, caducidad, firma, aforo y reentrada. Dos tornos que leen el mismo QR a la vez serializan en PostgreSQL: uno obtiene `granted` y el otro `rejected_already_used`.

`POST /api/v1/gates/{gateId}/sync-offline` reconcilia un lote `{ client_scan_id, qr_payload, action, scanned_at }` con la misma regla, evita dobles concesiones y deja rastro en auditoría.

## Stack

- Go 1.24, chi, pgx/v5, PostgreSQL 16
- Angular 21 (standalone, Signals), Tailwind CSS v4, ECharts, Fuse.js
- Playwright para el recorrido de demostración
- OpenAPI 3.1 + Scalar
- Docker Compose para el arranque local

## Arranque rápido con Docker

```bash
cp .env.example .env
# Edita .env y asigna POSTGRES_PASSWORD para el entorno local.
docker compose up --build
docker compose exec api seed
```

- Sala de control: [http://localhost:4200](http://localhost:4200)
- API: [http://localhost:8080](http://localhost:8080)
- Documentación: [http://localhost:8080/docs](http://localhost:8080/docs)
- Salud: [http://localhost:8080/livez](http://localhost:8080/livez) y [http://localhost:8080/readyz](http://localhost:8080/readyz)

## Arranque local

1. Crea la base:

```bash
createdb pase
```

2. API:

```bash
cd apps/api
export DATABASE_URL='postgres://pase@localhost:5432/pase?sslmode=disable'
export DEMO_MODE=true
go run ./cmd/api
go run ./cmd/seed
```

3. Web:

```bash
cd apps/web
npm ci --legacy-peer-deps
npm start
```

La aplicación de desarrollo queda en [http://localhost:4200](http://localhost:4200) y redirige `/api`, `/docs` y `/openapi.yaml` hacia la API.

## Cuentas de demostración

Contraseña común: `demo-1234`

| Rol | Nombre | Correo |
| --- | --- | --- |
| Organización | Lucía Méndez | `organizador@pase.example.test` |
| Puerta | Carlos Vega | `puerta@pase.example.test` |
| Asistente | Sofía Ruiz | `asistente@pase.example.test` |

La semilla es idempotente. Incluye «Noche Sonora Madrid 2026» en Recinto Ferial Sur (Pista General, Grada Norte, VIP Backstage y 4 puertas) y «Festival Costa Sur 2026» en Málaga, con unos 40 billetes y lecturas iniciales.

## Integraciones, auditoría y demo

`POST /api/v1/integrations/webhooks/tickets` acepta un lote de una ticketera externa. Comprueba `X-Pase-Signature: sha256=<hex>` (HMAC-SHA256 con `WEBHOOK_SIGNING_SECRET`) y `X-Idempotency-Key`. Reenviar la misma clave responde 200 con el resultado anterior y no duplica billetes.

Organización consulta `GET /api/v1/events/{eventId}/webhooks` y, con `DEMO_MODE=true`, puede lanzar `POST /api/v1/events/{eventId}/webhooks/simulate`.

`GET /api/v1/events/{eventId}/audit/export.csv` descarga un CSV UTF-8 con BOM, titular, zona, puerta, operario, acción, resultado, motivo y marca ISO en Europe/Madrid. Admite `result` y `gate_id`.

Con `DEMO_MODE=true`, organización puede lanzar `POST /api/v1/events/{eventId}/simulate-rush` (50 goroutines contra el validador atómico) y `POST /api/v1/demo/reset`.

## Interfaz

La sala de control arranca en modo claro monocromo, permite cambiar a un modo oscuro obsidiana y abre la paleta de comandos con `Cmd+K` / `Ctrl+K`. La navegación vive en un raíl lateral.

- `/pass` y `/pass/:ticketId`: pase tipo cartera con QR SVG rotativo, enlace mágico y comprobante PDF
- `/pass/magic/:token`: pase público sin contraseña, con QR rotativo de 15 segundos
- `/scanner` y `/scanner/:gateId`: escáner PWA con cola IndexedDB
- `/control` y `/events/:id/live`: sala de control en directo, con alertas de fraude, pausa de puertas y revocación en un clic
- `/demo-live`: Modo Evento en Directo a pantalla partida
- `/audit` y `/events/:id/audit`: **Auditoría e Integraciones**, con **Exportar CSV**, **Cesiones de titularidad** y **Probar sincronización firmada (demo)**
- `/transfer/:token`: aceptación pública de una cesión; al confirmar se rota el secreto y se muestra la huella anterior → nueva

## Pruebas

```bash
cd apps/api
go vet ./...
go test -race ./...

cd ../web
npm run lint
npm test -- --watch=false
npm run build
npx playwright test
```

Las pruebas de Go cubren el motor de 15 segundos, 20 goroutines sobre el mismo billete, SSE, métricas, la avalancha de 50 accesos, la firma HMAC, el rechazo de firmas inválidas, la idempotencia del webhook, la exportación CSV, la rotación atómica del secreto al aceptar una cesión, el rechazo del QR anterior, la carrera de doble aceptación, las alertas `repeated_expired_qr`, `repeated_duplicate_attempt` y `gate_rejection_burst`, la pausa inmediata de puerta, la revocación con evento SSE, la salida que baja el aforo, las políticas de reentrada `none` / `limited` / `unlimited`, el enlace mágico HMAC (incluida manipulación y caducidad) y el comprobante `%PDF-`.

## Despliegue previsto

Lee [docs/despliegue.md](docs/despliegue.md). El destino es Cloud Run (`pase-api`), Firebase Hosting (`pase-web-demo`) y Neon PostgreSQL con el host directo. `firebase.json` reescribe `/api/**`, `/livez`, `/readyz`, `/docs` y `/openapi.yaml` y conserva la cookie `__session`. Los scripts de `infra/deploy/` no despliegan nada salvo ensayo; esta entrega no publica ningún entorno.
