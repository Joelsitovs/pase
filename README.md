# Pase

Pase es una plataforma de ticketing y control de accesos en directo. Cada billete lleva un QR rotativo anti-clonado: el código cambia cada 15 segundos y una lectura simultánea del mismo billete nunca concede dos entradas.

Esta entrega cubre la **fase 2**: pase móvil rotativo, escáner de puerta PWA, cola sin conexión y reconciliación, sobre la base de la fase 1 (API Go, PostgreSQL, autenticación por cookie, motor TOTP y sala de control Angular 21).

Todos los eventos, recintos y personas de la semilla son ficticios.

## Arquitectura

```
apps/api     API Go (chi, pgx, Clean Architecture)
apps/web     Sala de control Angular 21
compose.yaml PostgreSQL 16 + API + Web
```

La API sigue Clean Architecture:

- `cmd/api` y `cmd/seed`
- `internal/domain`
- `internal/application`
- `internal/infrastructure/postgres`
- `internal/infrastructure/http`
- `internal/infrastructure/crypto`

La cookie de sesión se llama `__session` (HttpOnly, SameSite=Lax; Secure en TLS/producción). Los chequeos de vida están en `GET /livez` y `GET /readyz`.

## Requisitos

- Go 1.24
- Node.js 22
- Docker y Docker Compose
- PostgreSQL 16 (si no usas Compose)

## Arranque rápido con Docker

```bash
cp .env.example .env
# Edita .env y asigna POSTGRES_PASSWORD para el entorno local.
docker compose up --build
docker compose exec api seed
```

- Sala de control: [http://localhost:4200](http://localhost:4200)
- API: [http://localhost:8080](http://localhost:8080)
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
go run ./cmd/api
go run ./cmd/seed
```

3. Web:

```bash
cd apps/web
npm ci --legacy-peer-deps
npm start
```

La aplicación de desarrollo queda en [http://localhost:4200](http://localhost:4200) y redirige `/api` hacia la API.

## Cuentas de demostración

Contraseña común: `demo-1234`

| Rol | Nombre | Correo |
| --- | --- | --- |
| Organización | Lucía Méndez | `organizador@pase.example.test` |
| Puerta | Carlos Vega | `puerta@pase.example.test` |
| Asistente | Sofía Ruiz | `asistente@pase.example.test` |

La semilla es idempotente. Incluye «Noche Sonora Madrid 2026» en Recinto Ferial Sur (Pista General, Grada Norte, VIP Backstage y 4 puertas) y «Festival Costa Sur 2026» en Málaga, con unos 40 billetes y lecturas iniciales.

## QR rotativo

Formato compacto:

```
PASE1.<ticket_id>.<step>.<code_hex>
```

- Ventana: 15 segundos (TOTP / HMAC-SHA256)
- Desfase configurable: ±1 paso
- Un código capturado y ya caducado responde `rejected_expired_qr`

`GET /api/v1/tickets/{ticketId}/qr-token` devuelve `{ payload, step, valid_until, step_seconds: 15, server_time }` para el titular y para organización.

`GET /api/v1/tickets/mine` lista los pases del asistente autenticado, con evento, zona, asiento y estado.

## Validación en puerta

`POST /api/v1/gates/{gateId}/validate` abre una transacción, bloquea el billete con `SELECT … FOR UPDATE` y comprueba zona, revocación, caducidad, firma, aforo y reentrada. Acepta `action: "entry" | "exit"` cuando la zona permite reentrada.

`POST /api/v1/gates/{gateId}/sync-offline` reconcilia un lote de lecturas `{ client_scan_id, qr_payload, action, scanned_at }` en una transacción, evita dobles concesiones y devuelve el estado de cada elemento.

Resultados posibles: `granted`, `rejected_expired_qr`, `rejected_already_used`, `rejected_wrong_zone`, `rejected_revoked`, `rejected_invalid_qr`, `rejected_capacity_full`.

## API principal

- `POST /api/v1/auth/login`
- `POST /api/v1/auth/logout`
- `GET /api/v1/auth/me`
- CRUD de eventos, zonas, puertas y billetes bajo `/api/v1`
- `GET /api/v1/tickets/mine`
- `POST /api/v1/tickets/{ticketId}/revoke`
- `POST /api/v1/gates/{gateId}/sync-offline`

Roles:

- `organizador`: gestión completa
- `operario_puerta`: consulta operativa y validación
- `asistente`: sus billetes y su QR

## Pruebas

```bash
cd apps/api
go vet ./...
go test -race ./...

cd ../web
npm run lint
npm test -- --watch=false
npm run build
```

Las pruebas de Go incluyen el motor de 15 segundos y un caso concurrente con 20 goroutines sobre el mismo billete.

## Interfaz

La sala de control arranca en modo oscuro, permite cambiar a claro (se guarda en `localStorage`) y abre la paleta de comandos con `Cmd+K` / `Ctrl+K`. Desde ahí se buscan eventos, zonas, puertas y acciones rápidas.

- `/pass` y `/pass/:ticketId`: pase tipo cartera con QR SVG rotativo, cuenta atrás y copia o congelado del código.
- `/scanner` y `/scanner/:gateId`: escáner de puerta con cámara, lectura manual, modos entrada/salida, aviso visual y cola IndexedDB. El manifiesto PWA está en `manifest.webmanifest`.

## Despliegue previsto

La API está pensada para un contenedor con `livez`/`readyz`. La web estática puede servirse detrás de un hosting de ficheros con reescritura a `index.html` y proxy de `/api`. La cookie `__session` es compatible con ese modelo.
