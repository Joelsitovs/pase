.PHONY: api-test web-install web-lint web-test web-build e2e k6 seed

api-test:
	cd apps/api && go test -race ./...

web-install:
	cd apps/web && npm ci --legacy-peer-deps

web-lint:
	cd apps/web && npm run lint

web-test:
	cd apps/web && npm test -- --watch=false

web-build:
	cd apps/web && npm run build

e2e:
	cd apps/web && npx playwright test

seed:
	cd apps/api && go run ./cmd/seed

# Requires a running API on :8080 with DEMO_MODE=true and a seeded database.
# Install k6 from https://grafana.com/docs/k6/latest/set-up/install-k6/ if needed.
k6:
	k6 run loadtest/k6-turnstiles.js
