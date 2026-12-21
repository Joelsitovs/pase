# Pase

Pase es una plataforma de ticketing y control de accesos en directo. Cada billete lleva un **QR rotativo anti-clonado**: el código cambia cada 15 segundos y una lectura simultánea del mismo billete nunca concede dos entradas.

Esta entrega cierra el **Sprint 4**: observabilidad Prometheus, telemetría de latencia en la sala de control, prueba de carga `k6` reproducible y documentación final. Encima del **Sprint 3** (salidas, reentrada por zona, enlace mágico y PDF), el **Sprint 2** (alertas de fraude y bloqueo en directo), el **Sprint 1** (cesión segura con rotación del secreto TOTP) y el MVP de las fases 1–4 (API Go, pase móvil, sala SSE, webhooks HMAC, auditoría CSV y Playwright).

Todos los eventos, recintos y personas de la semilla son ficticios.

## Qué cubre cada entrega

| Entrega | Capacidad |
| --- | --- |
| Fase 1 | API Go, PostgreSQL, QR TOTP de 15 s y validación atómica `SELECT … FOR UPDATE` |
| Fase 2 | Pase móvil, escáner PWA y cola offline |
| Fase 3 | Sala de control SSE, aforo en directo y avalancha de 50 accesos |
| Fase 4 | Webhooks HMAC-SHA256, auditoría CSV, OpenAPI + Scalar y Playwright |
| Sprint 1 | Cesión anti-estafa: al aceptar se rota el secreto y el QR anterior deja de abrir |
| Sprint 2 | Alertas `repeated_expired_qr`, `repeated_duplicate_attempt` y `gate_rejection_burst`; pausa de puerta y revocación |
| Sprint 3 | Salidas, políticas de reentrada `none` / `limited` / `unlimited`, enlace mágico y comprobante PDF |
| Sprint 4 | `/metrics` Prometheus, resumen JSON de latencia, indicador en `/control` y `/demo-live`, carga `k6` |

## Arquitectura

```
apps/api          API Go 1.24 (chi, pgx, Clean Architecture)
apps/web          Sala de control Angular 21
apps/web/e2e      Playwright
loadtest          Script k6 de tornos y doble acceso
compose.yaml      PostgreSQL 16 + API + Web
docs/despliegue.md  Cloud Run + Firebase Hosting + Neon (ensayo)
```

```mermaid
flowchart LR
  subgraph web["Angular 21"]
    Control["Sala de control /control"]
    Demo["Modo Evento en Directo"]
    Pass["Pase rotativo"]
    Scanner["Escáner PWA"]
  end

  subgraph api["Go 1.24 · Clean Architecture"]
    HTTP["chi HTTP"]
    App["application"]
    Domain["domain"]
    Crypto["TOTP / HMAC / magic link"]
    Hub["Hub SSE"]
    Obs["Prometheus /metrics"]
  end

  PG[("PostgreSQL 16<br/>SELECT … FOR UPDATE")]
  Ticketera["Ticketera externa<br/>HMAC-SHA256"]

  Control -->|cookie __session| HTTP
  Demo --> HTTP
  Pass --> HTTP
  Scanner --> HTTP
  HTTP --> App --> Domain
  App --> Crypto
  App --> PG
  App --> Hub
  Hub -->|SSE| Control
  Hub -->|SSE| Demo
  HTTP --> Obs
  Ticketera -->|POST /integrations/webhooks/tickets| HTTP
```

La API sigue Clean Architecture:

- `cmd/api` y `cmd/seed`
- `internal/domain`
- `internal/application`
- `internal/infrastructure/postgres`
- `internal/infrastructure/http`
- `internal/infrastructure/crypto`
- `internal/observability`

La cookie de sesión se llama `__session` (HttpOnly, SameSite=Lax; Secure en TLS/producción). Los chequeos de vida están en `GET /livez` y `GET /readyz`. Las métricas Prometheus viven en `GET /metrics`. La referencia interactiva está en [`/docs`](http://localhost:8080/docs).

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

```mermaid
sequenceDiagram
  participant A as Titular original
  participant API as API Go
  participant PG as PostgreSQL 16
  participant B as Nuevo titular
  participant T1 as Torno 1
  participant T2 as Torno 2

  A->>API: POST /tickets/{id}/transfers
  API->>PG: guarda hash del token CSPRNG
  B->>API: POST /transfers/{token}/accept
  API->>PG: SELECT … FOR UPDATE billete + cesión
  API->>PG: rota totp_secret y confirma cesión
  Note over API,PG: El QR anterior queda inválido en todas las puertas
  A--xT1: QR capturado antes de la cesión
  T1->>API: validate(payload antiguo)
  API->>PG: bloqueo atómico + firma
  API-->>T1: rejected_invalid_qr
  B->>API: GET /tickets/{id}/qr-token
  API-->>B: payload vigente
  T1->>API: validate(mismo QR vivo)
  T2->>API: validate(mismo QR vivo)
  API->>PG: SELECT … FOR UPDATE
  API-->>T1: granted
  API-->>T2: rejected_already_used
```

`POST /api/v1/gates/{gateId}/sync-offline` reconcilia un lote `{ client_scan_id, qr_payload, action, scanned_at }` con la misma regla, evita dobles concesiones y deja rastro en auditoría.

## Observabilidad

`GET /metrics` responde `text/plain; version=0.0.4; charset=utf-8` con:

- `pase_gate_validation_duration_seconds` — histograma de 0,25 ms a 1 s
- `pase_gate_validations_total{action,result}` — concesiones y rechazos
- `pase_sse_active_connections` — altas al suscribir SSE y bajas al desconectar
- `pase_http_requests_total{method,route,status}` — contador HTTP de baja cardinalidad

`GET /api/v1/observability/summary` (organización o puerta) devuelve `validationLatencyMs.{p50,p95,p99,lastMs}`, `validationsTotal`, `rejectionsTotal`, `rejectionRatePct`, `sseActiveConnections` y `uptimeSeconds`. La sala `/control` y el torno de `/demo-live` leen ese resumen en directo.

## Stack

- Go 1.24, chi, pgx/v5, PostgreSQL 16, Prometheus client
- Angular 21 (standalone, Signals), Tailwind CSS v4, ECharts, Fuse.js
- Playwright para el recorrido de demostración
- k6 para la avalancha de tornos y el ataque de doble acceso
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
- Métricas: [http://localhost:8080/metrics](http://localhost:8080/metrics)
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

La aplicación de desarrollo queda en [http://localhost:4200](http://localhost:4200) y redirige `/api`, `/metrics`, `/docs` y `/openapi.yaml` hacia la API.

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
- `/control` y `/events/:id/live`: sala de control en directo, con latencia p50/p95/p99, tasa de rechazos, conexiones SSE, alertas de fraude, pausa de puertas y revocación en un clic
- `/demo-live`: Modo Evento en Directo a pantalla partida, con latencia real del validador Go + PostgreSQL
- `/audit` y `/events/:id/audit`: **Auditoría e Integraciones**, con **Exportar CSV**, **Cesiones de titularidad** y **Probar sincronización firmada (demo)**
- `/transfer/:token`: aceptación pública de una cesión; al confirmar se rota el secreto y se muestra la huella anterior → nueva

## Prueba de carga k6

Con la API en `:8080`, `DEMO_MODE=true` y la semilla aplicada:

```bash
# Instala k6 si hace falta: https://grafana.com/docs/k6/latest/set-up/install-k6/
make k6
# equivalente:
k6 run loadtest/k6-turnstiles.js
```

El script autentica a `organizador@pase.example.test`, reinicia la demo, descubre el evento en directo, emite billetes de carga, pide QR vivos y lanza dos escenarios:

1. **Avalancha de tornos:** 16 VUs × 4 iteraciones sobre billetes distintos; mide la latencia HTTP de `POST /validate`.
2. **Ataque de doble acceso simultáneo:** 8 VUs envían el **mismo QR vivo** en el mismo milisegundo. Los umbrales exigen `pase_double_granted == 1` y `double_entries == 0`.

### Resultado medido

Medición real ejecutada el **21 de diciembre de 2026** en este entorno: Ubuntu 24.04, kernel `6.12.120+`, 4 vCPU Intel Xeon, 15 GiB RAM, Go 1.24.5, PostgreSQL 16.16, k6 v0.57.0, API y k6 en loopback (`127.0.0.1`). No es un banco de laboratorio aislado.

| Métrica | Valor medido |
| --- | --- |
| Peticiones HTTP k6 | 214, 0 fallidas |
| Validaciones de puerta | 72 (8 del doble acceso + 64 de la avalancha) |
| Avalancha concedida | 64 / 64 billetes distintos |
| Doble acceso | 1 `granted`, 7 `rejected_already_used`, `double_entries = 0` |
| Latencia HTTP k6 p50 / p95 / p99 | 9,5 ms / 25,9 ms / 28,9 ms |
| Latencia HTTP k6 media | 11,7 ms |
| Latencia del validador (resumen API) p50 / p95 / p99 | 6,859 ms / 24,371 ms / 26,491 ms |
| Última validación al cerrar | 0,854 ms |
| Tasa de rechazos del proceso | 9,72 % (7 / 72) |

La latencia k6 incluye el viaje HTTP local. El resumen de la API mide solo `ValidateAction` en Go + PostgreSQL.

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

Las pruebas de Go cubren el motor de 15 segundos, 20 goroutines sobre el mismo billete, SSE, métricas Prometheus, percentiles de latencia, tasa de rechazos, el gauge SSE, la avalancha de 50 accesos, la firma HMAC, el rechazo de firmas inválidas, la idempotencia del webhook, la exportación CSV, la rotación atómica del secreto al aceptar una cesión, el rechazo del QR anterior, la carrera de doble aceptación, las alertas `repeated_expired_qr`, `repeated_duplicate_attempt` y `gate_rejection_burst`, la pausa inmediata de puerta, la revocación con evento SSE, la salida que baja el aforo, las políticas de reentrada `none` / `limited` / `unlimited`, el enlace mágico HMAC (incluida manipulación y caducidad) y el comprobante `%PDF-`.

Playwright comprueba también que `GET /metrics` publica las series Prometheus y que `/control` y `/demo-live` muestran la latencia real.

## Despliegue previsto

Lee [docs/despliegue.md](docs/despliegue.md). El destino es Cloud Run (`pase-api`), Firebase Hosting (`pase-web-demo`) y Neon PostgreSQL con el host directo. `firebase.json` reescribe `/api/**`, `/livez`, `/readyz`, `/metrics`, `/docs` y `/openapi.yaml` y conserva la cookie `__session`. Los scripts de `infra/deploy/` no despliegan nada salvo ensayo; esta entrega no publica ningún entorno.
