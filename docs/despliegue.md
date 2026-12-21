# Despliegue previsto de Pase

Este documento describe el destino de producción de la demo. **No se ha desplegado nada** desde este repositorio: los scripts de `infra/deploy/` hacen un ensayo en seco salvo que se pase `-Execute` y se escriba la confirmación explícita. Incluso entonces se detienen antes de llamar a ningún proveedor.

## Piezas

| Pieza | Servicio | Nombre |
| --- | --- | --- |
| API Go | Cloud Run | `pase-api` |
| Sala de control Angular | Firebase Hosting | `pase-web-demo` |
| Base de datos | Neon PostgreSQL | host directo (sin `-pooler`) |

La cookie de sesión se llama `__session`. Firebase Hosting reenvía esa cookie en los rewrite hacia Cloud Run; no uses otro nombre.

## Variables de entorno de la API

- `DATABASE_URL`: cadena de Neon al **host directo**, no al pooler. El validador usa transacciones y `SELECT … FOR UPDATE`; el pooler en modo transacción rompería esos bloqueos.
- `COOKIE_SECURE=true`
- `WEB_ORIGIN`: origen HTTPS de `pase-web-demo`
- `DEMO_MODE=true` en la demo pública, para el Modo Evento en Directo, el reinicio de semilla y la simulación de webhooks firmados
- `WEBHOOK_SIGNING_SECRET`: secreto HMAC de las ticketeras. Vacío en producción real si no hay integración; nunca se guarda en git
- `WEBHOOK_SIGNING_SECRET_PREVIOUS`: secreto anterior durante la ventana de gracia de una rotación
- `WEBHOOK_SECRET_GRACE_SECONDS`: duración de esa ventana (3600 por defecto)
- `RATE_LIMIT_ENABLED`, `RATE_LIMIT_SCAN_RPS`, `RATE_LIMIT_SCAN_BURST`, `RATE_LIMIT_MAGIC_RPS`, `RATE_LIMIT_MAGIC_BURST`: cubo de tokens por puerta/IP y por IP del enlace mágico
- `MIGRATIONS_DIR` y `OPENAPI_PATH` ya van en la imagen

`GET /livez` y `GET /readyz` son las sondas de Cloud Run.

## Firebase Hosting

`firebase.json` publica `apps/web/dist/web/browser` en el sitio `pase-web-demo` y reescribe:

- `/api/**`
- `/livez`
- `/readyz`
- `/metrics`
- `/docs`
- `/openapi.yaml`

hacia el servicio Cloud Run `pase-api` en `europe-southwest1`. El resto de rutas cae en `index.html` para el enrutado de Angular.

## Neon

1. Crea un proyecto PostgreSQL 16.
2. Copia la URL del host **directo** (`ep-….neon.tech`), no la que termina en `-pooler`.
3. Guarda esa URL como secreto de Cloud Run.
4. Arranca la API: las migraciones se aplican al inicio.

## Ensayo en seco

```bash
./infra/deploy/deploy-api.sh
./infra/deploy/deploy-web.sh
```

Para pedir el flujo con confirmación (sigue sin desplegar en esta demo):

```bash
./infra/deploy/deploy-api.sh -Execute
./infra/deploy/deploy-web.sh -Execute
```

## Comprobaciones posteriores (cuando exista el entorno)

- `https://<pase-web-demo>/livez`
- `https://<pase-web-demo>/docs`
- Login de demostración y cookie `__session` en HTTPS
- Exportación CSV desde `/audit`
