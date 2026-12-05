# AGENTS.md

- Go 1.26 module `ecommerce-catalog-api`: Fiber v2 + GORM/PostgreSQL REST API. `main.go` is the single entrypoint and wires every layer manually; there is no `cmd/`, `internal/`, monorepo, Makefile, CI, lint, or codegen config despite what `Ecommerce_docs/Structure_FolderBE.MD` describes.
- `main.go` is the route source of truth. `README.md` and `Ecommerce_docs/Api_contract.MD` are stale: the real auth routes are `/api/v1/auth/register` and `/api/v1/auth/login`, and the documented cart/coupon endpoints are not implemented (only domain models exist).
- Keep `handler/` → `service/` → `repository/` separation with contracts in `domain/`; return all HTTP responses through `pkg/response.Success/Error` (`success`, `message`, `data`/`errors`). Also follow `.opencode/skills/go-fiber-api/SKILL.md` for GORM transaction and webhook rules.

## Verify

- `go build ./...` and `go test ./...` pass. The invalid-signature webhook test stubs `httpClient` with a failing transport so the Midtrans status-API fallback fails without real network access.
- `docker compose up --build -d` is required after Go changes (the image does not hot-reload); logs: `docker compose logs -f api`. Host PostgreSQL port is 5433; inside Compose the DB host is `postgres`.

## Runtime gotchas

- `config.ConnectDB()` creates the `pgcrypto` extension, enum types, runs GORM `AutoMigrate`, and adds `image` columns on every startup. There are no migration files; restart the API against the intended DB to apply schema changes.
- Compose loads `.env` via `env_file`, but its `environment:` block overrides DB/JWT/UPLOAD values and the `MIDTRANS_*` passthrough lines are commented out. Host-exported Midtrans variables do not reach the API; edit `.env` instead. No `.env.example` is tracked.
- `.ignore` hides `.env` and `go.sum` from ripgrep; read them explicitly when needed.
- Uploads: `POST /api/v1/uploads` (ADMIN/SUPERUSER) takes multipart `file`, max 5 MB JPEG/PNG/GIF/WEBP. When `SUPABASE_URL` is set the API uploads to Supabase Storage (`SUPABASE_BUCKET`, default `product-images`) using `SUPABASE_SERVICE_ROLE_KEY` or `SUPABASE_ANON_KEY`; otherwise it saves to `UPLOAD_DIR` (Compose mounts `api_uploads`) and builds URLs from `PUBLIC_API_URL`.
- Roles are uppercase `SUPERUSER`, `ADMIN`, `USER`. User management requires `SUPERUSER`; uploads and shipment updates require ADMIN or SUPERUSER.
- Checkout uses `OptionalProtected()` so guests are allowed. Midtrans item total including shipping must equal `order.TotalAmount`; stock decrements only on settled/success/captured-with-accept webhooks, and `payment_notif_test_*` IDs are acknowledged without changing orders.
- Order emails are sent by an async SMTP worker (`service/email_serv.go`) to `order.CustomerEmail`. `SMTP_USER`/`SMTP_PASSWORD` live in `.env`; Gmail defaults host to `smtp.gmail.com`, strips spaces from the app password, and uses `SMTP_USER` as the sender. Missing SMTP config disables email without stopping the API.
- Shipment transitions are strict and require `paymentStatus=SETTLEMENT`: SHIPPING `PROCESSING→SHIPPED→DELIVERED`, PICKUP `READY_TO_PICKUP→PICKED_UP`. `GET /api/v1/orders/:id/shipping-label` returns printable HTML for shipped shipping orders.
- `GET /api/v1/orders/track?externalId=...&email=...` is public (no JWT), matches email case-insensitively, returns safe tracking data only, and uses a generic `404` for both unknown invoices and email mismatches. Keep its route registration before the protected `/orders/:id` route.
