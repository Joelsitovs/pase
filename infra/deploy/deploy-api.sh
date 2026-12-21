#!/usr/bin/env bash
# Ensayo de despliegue de la API Pase en Cloud Run (pase-api).
# Por defecto solo imprime el plan. El despliegue real exige -Execute y confirmación explícita.
set -euo pipefail

EXECUTE=0
for arg in "$@"; do
  case "$arg" in
    -Execute|--execute) EXECUTE=1 ;;
    -h|--help)
      echo "Uso: $0 [-Execute]"
      echo "Sin -Execute muestra el plan y no despliega nada."
      exit 0
      ;;
  esac
done

PROJECT_ID="${PROJECT_ID:-pase-demo}"
REGION="${REGION:-europe-southwest1}"
SERVICE="pase-api"
IMAGE="${IMAGE:-${REGION}-docker.pkg.dev/${PROJECT_ID}/pase/pase-api:dry-run}"

echo "Plan de despliegue de ${SERVICE}"
echo "  proyecto: ${PROJECT_ID}"
echo "  región:   ${REGION}"
echo "  imagen:   ${IMAGE}"
echo "  runtime:  Cloud Run, DEMO_MODE=true, cookie __session"
echo "  secretos: DATABASE_URL y WEBHOOK_SIGNING_SECRET desde el gestor de secretos (nunca en git)"
echo
echo "Comandos previstos:"
echo "  gcloud builds submit --tag ${IMAGE} apps/api"
echo "  gcloud run deploy ${SERVICE} --image ${IMAGE} --region ${REGION} --allow-unauthenticated"
echo "  gcloud run services update ${SERVICE} --region ${REGION} --set-env-vars DEMO_MODE=true,COOKIE_SECURE=true"

if [[ "${EXECUTE}" -ne 1 ]]; then
  echo
  echo "Ensayo en seco. No se ha desplegado nada. Pasa -Execute para continuar."
  exit 0
fi

read -r -p "Escribe DESPLEGAR-PASE-API para confirmar el despliegue real: " CONFIRM
if [[ "${CONFIRM}" != "DESPLEGAR-PASE-API" ]]; then
  echo "Confirmación incorrecta. No se ha desplegado nada."
  exit 1
fi

echo "Confirmación recibida. Este repositorio de demostración no ejecuta el despliegue real."
echo "Revisa docs/despliegue.md y lanza los comandos a mano cuando el entorno esté listo."
exit 1
