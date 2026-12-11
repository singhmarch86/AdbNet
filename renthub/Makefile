# RentHub developer tasks.
.PHONY: dev backend web stop build-go build-web up down

# Run the four Go services locally with in-memory stores (zero external deps).
backend:
	@echo "Starting auth, listing, booking, gateway (in-memory)…"
	@mkdir -p .run
	@(cd backend && ENV=dev go run ./services/auth > ../.run/auth.log 2>&1 &) ; \
	 (cd backend && ENV=dev go run ./services/listing > ../.run/listing.log 2>&1 &) ; \
	 (cd backend && ENV=dev LISTING_URL=http://localhost:8002 go run ./services/booking > ../.run/booking.log 2>&1 &) ; \
	 (cd backend && go run ./services/gateway > ../.run/gateway.log 2>&1 &) ; \
	 sleep 2 ; curl -s localhost:8080/healthz ; echo "  gateway on :8080"

web:
	cd web && npm install && npm run dev

stop:
	-@pkill -f 'go run ./services' 2>/dev/null; pkill -f 'exe/auth\|exe/listing\|exe/booking\|exe/gateway' 2>/dev/null; echo stopped

build-go:
	cd backend && go build ./...

build-web:
	cd web && npm install && npm run build

# Full stack with PostgreSQL + MongoDB.
up:
	docker compose up --build

down:
	docker compose down
