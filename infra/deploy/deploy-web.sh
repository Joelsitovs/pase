#!/usr/bin/env bash
# Ensayo de publicación de la sala de control en Firebase Hosting (pase-web-demo).
# Por defecto solo imprime el plan. El despliegue real exige -Execute y confirmación explícita.
set -euo pipefail

EXECUTE=0
for arg in "$@"; do
  case "$arg" in
    -Execute|--execute) EXECUTE=1 ;;
    -h|--help)
      echo "Uso: $0 [-Execute]"
      echo "Sin -Execute muestra el plan y no publica nada."
      exit 0
      ;;
  esac
done

echo "Plan de publicación de pase-web-demo"
echo "  hosting: Firebase Hosting"
echo "  build:   apps/web (ng build de producción)"
echo "  rewrite: /api/**, /livez, /readyz, /docs y /openapi.yaml hacia Cloud Run pase-api"
echo "  cookie:  se conserva __session en el rewrite"
echo
echo "Comandos previstos:"
echo "  npm --prefix apps/web ci --legacy-peer-deps"
echo "  npm --prefix apps/web run build"
echo "  firebase deploy --only hosting:pase-web-demo"

if [[ "${EXECUTE}" -ne 1 ]]; then
  echo
  echo "Ensayo en seco. No se ha publicado nada. Pasa -Execute para continuar."
  exit 0
fi

read -r -p "Escribe PUBLICAR-PASE-WEB para confirmar la publicación real: " CONFIRM
if [[ "${CONFIRM}" != "PUBLICAR-PASE-WEB" ]]; then
  echo "Confirmación incorrecta. No se ha publicado nada."
  exit 1
fi

echo "Confirmación recibida. Este repositorio de demostración no ejecuta la publicación real."
echo "Revisa docs/despliegue.md y lanza los comandos a mano cuando el entorno esté listo."
exit 1
