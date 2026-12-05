# Go Fiber & PostgreSQL RESTful API with Clean Architecture

A production-ready, highly scalable RESTful API built using Go (Fiber framework) and PostgreSQL. This project adheres strictly to **Clean Architecture** principles and is fully containerized using Docker and Docker Compose for seamless deployment and development.

---

## 🏗️ Architecture Overview

The project is structured according to **Clean Architecture** to ensure low coupling and high maintainability:

```text
├── config/             # Database connection & AutoMigration configurations
├── domain/             # Entities, Models, DTOs, and Interfaces (Contracts)
├── repository/         # Data Access Layer (GORM / SQL queries)
├── service/            # Core Business Logic Layer
├── handler/            # Delivery Layer (HTTP Request/Response Controllers)
├── middleware/         # HTTP Interceptors (JWT Authentication)
├── utils/              # Helper utilities (Bcrypt, JWT Token generators)
├── Dockerfile          # Multi-Stage Build definition
├── docker-compose.yml  # Docker multi-container orchestration
└── main.go             # Application entry point & Dependency Injection
```

---

## 🚀 Features

- **Authentication & Authorization**: User registration and login using `bcrypt` password hashing and stateless **JWT** bearer tokens.
- **Product & Category Management**: Full CRUD capabilities with a **One-to-Many** relationship (Categories -> Products).
- **Advanced Querying**: Dynamic **Pagination** (`page`, `limit`), case-insensitive **Search** (`search`), and Category Filtering.
- **Nested JSON Responses**: Optimized database preloading (`Preload`) for relational data fetching.
- **Production Containerization**: Lightweight Docker container (~20-30MB) powered by Go **Multi-Stage Builds**.

---

## 🛠️ Tech Stack

- **Language**: Go (Golang) 1.23+
- **Web Framework**: [Fiber v2](https://gofiber.io/)
- **ORM**: [GORM](https://gorm.io/)
- **Database**: PostgreSQL 16
- **Authentication**: JWT (JSON Web Tokens)
- **Containerization**: Docker & Docker Compose

---

## 🚦 Getting Started

### Prerequisites

Ensure you have the following installed on your host machine:
- [Docker Engine](https://docs.docker.com/get-docker/)
- [Docker Compose](https://docs.docker.com/compose/install/)

### Running the Application

1. **Clone the Repository**
   ```bash
   git clone https://github.com/your-username/my-first-go-api.git
   cd my-first-go-api
   ```

2. **Start the Infrastructure and Application**
   Run the following command to build and start both the Go API and PostgreSQL containers:
   ```bash
   docker compose up --build -d
   ```

3. **Verify Execution**
   The API will be available at `http://localhost:8080`.

   ### Midtrans Snap

   Set `MIDTRANS_SERVER_KEY` to the Server Key from the Midtrans dashboard before creating an order. The API uses the sandbox Snap endpoint by default. Set `MIDTRANS_IS_PRODUCTION=true` to use the production endpoint. When using Docker Compose, these values are read from the host environment:

   ```bash
   export MIDTRANS_SERVER_KEY=your-sandbox-server-key
   export MIDTRANS_IS_PRODUCTION=false
   export MIDTRANS_FINISH_URL=https://your-storefront.example/checkout/success
   docker compose up --build -d
   ```

   `POST /api/v1/orders/checkout` creates a Snap transaction and returns `snapToken` and `snapRedirectUrl`. Send `customerName`, `customerEmail`, `customerPhone`, `shippingMethod` (`SHIPPING` or `PICKUP_STORE`), `items` (`productVariantId`, `quantity`, `priceAtPurchase`), and `shippingCost`. For shipping, include `shippingCourier` and `shippingAddress`; pickup must use a zero shipping cost and may include `storeLocation`. Shipping cost is included in both the order total and Midtrans item details. The frontend opens `snapRedirectUrl` in a new tab; set `MIDTRANS_FINISH_URL` to the storefront `/checkout/success` URL to return there after completing the Snap flow. The API appends the order `externalId` as the `orderNumber` query parameter. Configure the deployed value to the publicly reachable storefront URL.

   Configure the Midtrans Payment Notification URL to `https://<your-api-host>/api/v1/payment/midtrans/notification`. The API also supports the legacy path `/api/v1/webhooks/payment`. The webhook signature is verified using the Server Key for real transactions. Midtrans dashboard test notifications use a synthetic `payment_notif_test_...` order ID; these are acknowledged without signature verification or changing an order because they cannot affect payment state. Valid `pending` notifications are also acknowledged without a database update. For a real payment notification to update an order, its `order_id` must match the order's `externalId`. Inventory is decremented exactly once only after a `settlement`, a `success`, or an accepted `capture` notification; creating an order or receiving a pending/failed payment notification does not decrement stock.

   ### Fulfillment, tracking number, and shipping label

   Admin and superuser clients can insert a tracking number (resi) for a shipping order with `PATCH /api/v1/orders/:id/tracking-number` and body `{ "trackingNumber": "JX123456789ID" }`. The API trims the value, rejects values longer than 100 characters or pickup orders (`400`), rejects orders that already have a tracking number (`409`), and returns `404` for an unknown order. A successful update sets `fulfillmentStatus` to `SHIPPED`.

   `PATCH /api/v1/orders/:id/shipment` also requires ADMIN or SUPERUSER and accepts `{ "status": "...", "trackingNumber": "..." }`. Fulfillment transitions are strict and only allowed after payment is settled:

   - `SHIPPING`: `PROCESSING`/`NOT_APPLICABLE` → `SHIPPED` (tracking number required) → `DELIVERED`.
   - `PICKUP_STORE`: `PROCESSING`/`NOT_APPLICABLE` → `READY_TO_PICKUP` → `PICKED_UP`.

   Invalid or backward transitions return `409`, unpaid orders return `400`, and unknown orders return `404`.

   `GET /api/v1/orders/:id/shipping-label` returns a print-ready HTML label (ADMIN/SUPERUSER only). It is available only for shipping orders that already have a tracking number; pickup orders return `400` and missing tracking numbers return `409`. Open the URL in a browser and print it.

   ### Public guest order tracking

   Guests can track an order without a JWT using `GET /api/v1/orders/track?externalId=INV-...&email=buyer@example.com`. Both parameters are required. `externalId` is trimmed, and the email is compared case-insensitively against the order's `customerEmail`. A successful response returns the safe order status, fulfillment status, tracking number, courier, shipping address, total, line items, and a human-readable `statusLabel`; payment tokens and internal IDs are never exposed. A missing parameter returns `400`, while an unknown invoice or mismatched email both return the same generic `404` to prevent invoice enumeration.

   ### Order status emails

   Order status emails are sent asynchronously in the background so checkout, webhooks, and admin requests are not blocked by SMTP. Emails are sent to the `customerEmail` stored on the order (guest checkout included) when:

   - payment transitions to settled for the first time (duplicate webhooks do not resend);
   - a tracking number is issued for the first time; and
   - a shipping order is marked `DELIVERED` or a pickup order is marked `PICKED_UP`.

   Configure SMTP with `SMTP_HOST`, `SMTP_PORT` (default `587`), `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM`, and optional `SMTP_FROM_NAME`. For Gmail, `SMTP_HOST` defaults to `smtp.gmail.com` when `SMTP_USER` is a `@gmail.com` address, and `SMTP_FROM` defaults to `SMTP_USER`. Set `SMTP_TLS=true` for implicit TLS (normally port `465`). Set `APP_BASE_URL` to include an order link in the email. If SMTP is not configured, the API keeps running and logs that order emails are disabled.

### Admin image uploads

Admin and superuser clients can upload a JPEG, PNG, GIF, or WEBP image (maximum 5 MB) with `POST /api/v1/uploads` as multipart form data, field name `file`. When `SUPABASE_URL` is set, the API uploads the file to Supabase Storage and returns its public URL. Use `SUPABASE_BUCKET` to select the bucket (default: `product-images`) and `SUPABASE_SERVICE_ROLE_KEY` for server-side uploads; `SUPABASE_ANON_KEY` is used when no service role key is set and the bucket policy allows anonymous uploads. Without `SUPABASE_URL`, the API falls back to saving generated filenames in `UPLOAD_DIR` (default: `uploads/`) and serving them under `/uploads/`. Docker Compose mounts a persistent `api_uploads` volume at `/root/uploads` for the local fallback; keep that volume when redeploying. For the local fallback, set `PUBLIC_API_URL` to the externally reachable API origin and set `CORS_ALLOWED_ORIGINS` to the frontend origin(s), comma-separated. The local default allows both `http://localhost:3000` and `http://127.0.0.1:3000`.

At startup, GORM migrates the `image` text columns on `users`, `categories`, and `products`. Existing deployments must restart/rebuild the Go API against the intended database so the migration runs.

   ---

## 🐳 Docker Commands Reference

Here is a guide to the key Docker commands used in this project and their functions:

| Command | Description |
| :--- | :--- |
| `docker compose up --build -d` | **Builds/Rebuilds** the Docker image using the `Dockerfile`, starts both `api` and `postgres` containers, and runs them in **detached mode** (background). Use this every time you change Go source code. |
| `docker compose up -d` | Starts the existing containers in the background without rebuilding the application code. |
| `docker compose down` | Stops and removes all running containers, networks, and resources defined in `docker-compose.yml`. |
| `docker compose logs -f api` | Stream live console logs from the `go_fiber_api` container (replaces local `go run main.go` output). |
| `docker compose ps` | Displays the current running status and port mappings for all project containers. |
| `docker exec -it go_postgres_db psql -U postgres -d mygodb` | Accesses the interactive PostgreSQL CLI inside the database container directly. |

---

## 📑 API Endpoint Documentation

### Auth Endpoints
- `POST /api/v1/register` — Register a new user
- `POST /api/v1/login` — Login and receive a JWT Token

### Category Endpoints *(Protected)*
- `POST /api/v1/categories` — Create a new Category
- `GET /api/v1/categories` — Retrieve all Categories

### Product Endpoints *(Protected)*
- `POST /api/v1/products` — Create a new Product (Requires `category_id`)
- `GET /api/v1/products` — Retrieve Products with Pagination & Search

#### Query Parameters for `GET /api/v1/products`:
| Parameter | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `page` | `int` | `1` | Page number to fetch |
| `limit` | `int` | `10` | Number of items per page |
| `search` | `string` | `""` | Search products by name (case-insensitive) |
| `category_id` | `uint` | - | Filter products by specific Category ID |

**Example Search & Pagination URL:**
```text
http://localhost:8080/api/v1/products?search=keyboard&page=1&limit=5&category_id=1
```

---

## 🔐 Authorization Header Example

For protected endpoints, attach the JWT token in the request header:

```text
Authorization: Bearer <YOUR_JWT_TOKEN>
```