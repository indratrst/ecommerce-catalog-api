# REST API Specification — Fashion E-Commerce V1

Dokumen ini mendefinisikan *API Contract* antara **Backend Go (Fiber)** dan **Frontend Next.js (App Router)** untuk platform e-commerce fashion.

- **Base URL:** `/api/v1`
- **Content-Type:** `application/json`
- **Authentication:** `Bearer <JWT_TOKEN>` pada HTTP Header `Authorization`

---

## Standard Response Formats

### 1. Success Response
```json
{
  "success": true,
  "message": "Data retrieved successfully",
  "data": {}
}
```

### 2. Error Response
```json
{
  "success": false,
  "message": "Validation error occurred",
  "errors": [
    {
      "field": "email",
      "message": "must be a valid email address"
    }
  ]
}
```

### 3. Paginated Response Structure
```json
{
  "success": true,
  "message": "Products retrieved successfully",
  "data": {
    "items": [],
    "pagination": {
      "current_page": 1,
      "total_pages": 5,
      "total_items": 50,
      "limit": 10
    }
  }
}
```

## Detailed Endpoint Specifications

### Admin CMS routes implemented by the Go Fiber server

The Next.js storefront and admin CMS use `NEXT_PUBLIC_API_URL` (default
`http://localhost:8080/api/v1`) to communicate directly with the Go Fiber API and unwrap the standard `{ success, message, data }`
response envelope. Authenticated requests send `Authorization: Bearer <token>`.
For local development, keep this URL pointed at localhost. Configure the public API tunnel separately in Midtrans as the Payment Notification URL (for example, `https://<ngrok-host>/api/v1/payment/midtrans/notification`); the tunnel is not the CMS API base URL.

| Method | Path | Access | Purpose |
|---|---|---|---|
| GET | `/products?page=1&limit=100` | Public | Paginated product list, including category and variants |
| GET | `/products/:id` | Public | Product detail, including category and variants |
| POST | `/products` | JWT | Create product fields (`categoryId`, `title`, `price`, `description`, optional `originalPrice`, `image`, `variants`) |
| PUT | `/products/:id` | JWT | Update product fields |
| DELETE | `/products/:id` | JWT | Delete product |
| GET | `/products/:productId/variants` | Public | List product variants |
| POST | `/products/:productId/variants` | JWT | Create a variant (`size`, `stock`, optional `color`, `isActive`) |
| PUT | `/product-variants/:id` | JWT | Update a variant |
| DELETE | `/product-variants/:id` | JWT | Delete a variant |
| GET | `/categories` and `/categories/:id` | Public | List category records and get category detail |
| POST | `/categories` | JWT | Create category (`name`, optional `slug`, `description`, `image`) |
| PUT | `/categories/:id` | JWT | Update category |
| DELETE | `/categories/:id` | JWT | Delete category |
| GET | `/users` | SUPERUSER JWT | List users (password hashes are never returned) |
| POST | `/users` | SUPERUSER JWT | Create a user (`name`, `email`, `password`, `role`) |
| PUT | `/users/:id` | SUPERUSER JWT | Update user; omit `password` to keep the current password |
| DELETE | `/users/:id` | SUPERUSER JWT | Delete a user; the active account cannot delete itself |

Product image values are URLs. Binary image upload is not provided by the API.

### 1. Authentication & Users
POST /auth/register
Public — Registrasi akun customer baru.

Request Body:

```JSON
{
  "full_name": "Indra Tristia",
  "email": "indra@example.com",
  "password": "Password123!",
  "phone_number": "081234567890"
}
```
Response Success (201 Created):

```JSON
{
  "success": true,
  "message": "Registration successful",
  "data": {
    "user_id": "e9b1a8d0-2f3c-4e5a-8b1c-3d2e1f0a9b8c",
    "email": "indra@example.com"
  }
}
```

POST /auth/login
Public — Login dan mendapatkan JWT Token.

Request Body:

```JSON
{
  "email": "indra@example.com",
  "password": "Password123!"
}


Response Success (200 OK):

```JSON
{
  "success": true,
  "message": "Login successful",
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
    "user": {
      "id": "e9b1a8d0-2f3c-4e5a-8b1c-3d2e1f0a9b8c",
      "full_name": "Indra Tristia",
      "email": "indra@example.com",
      "role": "customer"
    }
  }
}
```

## 2. Catalog & Discovery
GET /products
Public — Mengambil daftar katalog produk dengan opsi pencarian, pemfilteran, dan pengurutan.

Query Parameters:

```text

search (string, optional): Kata kunci judul produk.

category_id (int, optional): ID kategori produk.

price_min (number, optional): Filter harga minimum.

price_max (number, optional): Filter harga maksimum.

sort (string, optional): price_asc, price_desc, newest (default: newest).

page (int, default: 1): Nomor halaman.

limit (int, default: 10): Jumlah item per halaman.

```

Response Success (200 OK):

```JSON
{
  "success": true,
  "message": "Products retrieved successfully",
  "data": {
    "items": [
      {
        "id": "e9b1a8d0-2f3c-4e5a-8b1c-3d2e1f0a9b8c",
        "title": "Kemeja Casual Slimfit Navy",
        "slug": "kemeja-casual-slimfit-navy",
        "base_price": 249000,
        "rating_avg": 4.8,
        "review_count": 24,
        "primary_image": "[https://storage.example.com/products/kemeja-navy-1.jpg](https://storage.example.com/products/kemeja-navy-1.jpg)",
        "category": {
          "id": 2,
          "name": "Kemeja Pria"
        }
      }
    ],
    "pagination": {
      "current_page": 1,
      "total_pages": 5,
      "total_items": 48,
      "limit": 10
    }
  }
}
```

GET /products/:slug
Public — Mengambil detail lengkap produk untuk halaman PDP (Product Detail Page).

Response Success (200 OK):

``` JSON
{
  "success": true,
  "message": "Product detail retrieved successfully",
  "data": {
    "id": "e9b1a8d0-2f3c-4e5a-8b1c-3d2e1f0a9b8c",
    "title": "Kemeja Casual Slimfit Navy",
    "slug": "kemeja-casual-slimfit-navy",
    "description": "Kemeja berbahan katun poplin premium yang adem dan nyaman digunakan sehari-hari.",
    "base_price": 249000,
    "rating_avg": 4.8,
    "review_count": 24,
    "category": {
      "id": 2,
      "name": "Kemeja Pria"
    },
    "images": [
      {
        "id": 101,
        "image_url": "[https://storage.example.com/products/kemeja-navy-1.jpg](https://storage.example.com/products/kemeja-navy-1.jpg)",
        "is_primary": true
      },
      {
        "id": 102,
        "image_url": "[https://storage.example.com/products/kemeja-navy-2.jpg](https://storage.example.com/products/kemeja-navy-2.jpg)",
        "is_primary": false
      }
    ],
    "variants": [
      {
        "id": "c1f2e3d4-5a6b-7c8d-9e0f-1a2b3c4d5e6f",
        "sku": "KMJ-NVY-M",
        "price_override": null,
        "effective_price": 249000,
        "stock_quantity": 15,
        "size": { "id": 1, "name": "M" },
        "color": { "id": 5, "name": "Navy Blue", "hex_code": "#000080" }
      },
      {
        "id": "d2f3e4d5-6a7b-8c9d-0e1f-2a3b4c5d6e7f",
        "sku": "KMJ-NVY-L",
        "price_override": 259000,
        "effective_price": 259000,
        "stock_quantity": 8,
        "size": { "id": 2, "name": "L" },
        "color": { "id": 5, "name": "Navy Blue", "hex_code": "#000080" }
      }
    ]
  }
}
```

GET /categories

```json
{
  "success": true,
  "message": "Categories retrieved successfully",
  "data": [
    {
      "id": 1,
      "name": "Pakaian Pria",
      "slug": "pakaian-pria",
      "image_url": "https://storage.example.com/categories/pakaian-pria.jpg",
      "children": [
        {
          "id": 2,
          "name": "Kemeja",
          "slug": "kemeja-pria",
          "image_url": "https://storage.example.com/categories/kemeja.jpg"
        }
      ]
    }
  ]
}
```


## 3. Cart & Coupon
POST /cart
JWT Required — Menambahkan varian produk ke keranjang belanja.

Request Body:

```JSON
{
  "variant_id": "c1f2e3d4-5a6b-7c8d-9e0f-1a2b3c4d5e6f",
  "quantity": 2
}

```

Response Success (200 OK / 201 Created):

```JSON
{
  "success": true,
  "message": "Item added to cart successfully",
  "data": {
    "cart_item_id": 15,
    "variant_id": "c1f2e3d4-5a6b-7c8d-9e0f-1a2b3c4d5e6f",
    "quantity": 2
  }
}
```

POST /coupons/validate
JWT Required — Memverifikasi dan menghitung besaran diskon kode kupon.

Request Body:

```JSON
{
  "code": "DISMARET10",
  "subtotal": 498000
}
```

Response Success (200 OK):

```JSON
{
  "success": true,
  "message": "Coupon applied successfully",
  "data": {
    "coupon_id": 3,
    "code": "DISMARET10",
    "discount_type": "percentage",
    "discount_amount": 49800
  }
}
```

## 4. Orders & Checkout
POST /orders/checkout
JWT Required — Membuat pesanan baru, memesan stok, dan mendapatkan token Payment Gateway (Midtrans/Xendit).

Scenario 1: Pengiriman via Kurir 
Request Body:

```JSON
{
  "delivery_type": "courier",
  "address_id": 12,
  "courier": "jne",
  "courier_service": "REG",
  "coupon_code": "DISMARET10",
  "items": [
    {
      "variant_id": "c1f2e3d4-5a6b-7c8d-9e0f-1a2b3c4d5e6f",
      "quantity": 2
    }
  ]
}
```

Scenario 2: Pickup in Store
```JSON
{
  "delivery_type": "pickup",
  "store_location": "Store Flagship Bandung - Jl. Riau No. 123",
  "coupon_code": "DISMARET10",
  "items": [
    {
      "variant_id": "c1f2e3d4-5a6b-7c8d-9e0f-1a2b3c4d5e6f",
      "quantity": 2
    }
  ]
}
```

Response Success (201 Created):

```JSON
{
  "success": true,
  "message": "Order created successfully",
  "data": {
    "order_id": "f47ac10b-58cc-4372-a567-0e02b2c3d479",
    "order_number": "INV-20260923-f47ac10b-58cc-4372-a567-0e02b2c3d479",
    "delivery_type": "pickup",
    "pickup_code": "PK-77182",
    "subtotal": 498000,
    "discount_amount": 49800,
    "shipping_cost": 0,
    "total_amount": 448200,
    "payment_token": "SNAP-TOKEN-MIDTRANS-998877",
    "payment_url": "https://app.sandbox.midtrans.com/snap/v2/vtweb/SNAP-TOKEN-MIDTRANS-998877"
  }
}
```
### Guest order tracking (public)

`GET /orders/track?externalId=INV-...&email=buyer@example.com`

Tidak memerlukan JWT. `externalId` dan `email` wajib diisi. `externalId` di-trim dan `email` dibandingkan tanpa membedakan huruf besar/kecil dengan `customerEmail` order. Parameter yang kurang menghasilkan `400`; invoice tidak ditemukan dan email yang tidak cocok sama-sama menghasilkan `404` generik agar invoice tidak dapat dienumerasi.

Response Success (200 OK):

```JSON
{
  "success": true,
  "message": "Order tracked successfully",
  "data": {
    "externalId": "INV-20261205-610fb874-23ea-492d-8031-742a2dc0f119",
    "customerName": "Try Just",
    "shippingMethod": "PICKUP_STORE",
    "shippingAddress": "Toko Utama Bandung",
    "trackingNumber": "PICK-12345",
    "totalAmount": 350000,
    "paymentStatus": "SETTLEMENT",
    "fulfillmentStatus": "READY_TO_PICKUP",
    "statusLabel": "Pesanan siap diambil di toko",
    "createdAt": "2026-12-05T05:53:19Z",
    "updatedAt": "2026-12-05T05:53:25Z",
    "items": [
      {
        "name": "Jaket Outdoor Waterproof",
        "size": "L",
        "color": "Black",
        "quantity": 1,
        "price": 350000
      }
    ]
  }
}
```

Response tracking tidak menyertakan `snapToken`, `snapRedirectUrl`, `userId`, maupun `customerEmail`.

## 5. Webhooks
POST /api/v1/payment/midtrans/notification (legacy alias: `POST /api/v1/webhooks/payment`)
Signature Verified — Menerima notifikasi server-to-server dari Midtrans. Signature dihitung dari `order_id + status_code + gross_amount + MIDTRANS_SERVER_KEY` menggunakan SHA-512. Stok baru dikurangi satu kali saat `transaction_status` adalah `settlement`/`success` atau `capture` dengan `fraud_status` `accept`; status pembayaran lain tidak mengurangi stok.

Notifikasi uji dari dashboard Midtrans menggunakan `order_id` sintetis berawalan `payment_notif_test_`. Notifikasi tersebut akan langsung diakui tanpa verifikasi signature atau perubahan order karena tidak dapat mengubah status pembayaran. Notifikasi `pending` transaksi nyata tetap memerlukan signature valid dan diakui tanpa mengakses database. Untuk memperbarui order, gunakan notifikasi transaksi nyata dengan `order_id` yang sama dengan `externalId` order.

Request Body (Midtrans Payload Example):

```JSON
{
  "transaction_time": "2026-09-22 15:30:00",
  "transaction_status": "settlement",
  "transaction_id": "827364-abcd-1234",
  "status_message": "midtrans payment status is settlement",
  "order_id": "INV-20260922-f47ac10b-58cc-4372-a567-0e02b2c3d479",
  "status_code": "200",
  "gross_amount": "470200.00",
  "signature_key": "a1b2c3d4e5f6..."
}
```

### Midtrans configuration

- `MIDTRANS_SERVER_KEY` (required): Server Key from the Midtrans dashboard. Used for Snap API authorization and webhook signature verification.
- `MIDTRANS_IS_PRODUCTION` (optional, defaults to `false`): Set to `true` to use the production Snap API; otherwise sandbox is used.
- Configure the Midtrans Payment Notification URL as `https://<your-api-host>/api/v1/payment/midtrans/notification`. The legacy path `https://<your-api-host>/api/v1/webhooks/payment` is also supported.

Response Success (200 OK):

```JSON
{
  "success": true,
  "message": "Webhook processed successfully"
}
```

## 6. Admin Operations

### Image uploads

`POST /uploads` requires an ADMIN or SUPERUSER JWT and accepts multipart form data with a `file` field. JPEG, PNG, GIF, and WEBP are accepted, up to 5 MB. The response data contains `publicUrl`; submit that URL as the `image` value when creating or updating a product, category, or user.

Uploaded files are stored in the API's configured `UPLOAD_DIR` (default: `uploads/`) and served from `/uploads/:filename`.

### Orders

`GET /orders` requires JWT. Admin and superuser receive all orders; other roles receive only their own orders.

`GET /orders/:id` requires JWT. Admin and superuser can read any order, while other roles can read only their own order.

`PATCH /orders/:id/shipment` requires an ADMIN or SUPERUSER JWT. It updates fulfillment status. `READY_TO_PICKUP` and `PICKED_UP` apply only to pickup orders; `SHIPPED` requires a tracking number.

Request Body:

```JSON
{
  "trackingNumber": "JX123456789ID",
  "status": "SHIPPED"
}
```

Supported `status` values: `READY_TO_PICKUP`, `PICKED_UP`, `SHIPPED`, and `DELIVERED`.

Transitions are strict and only allowed after `paymentStatus` is `SETTLEMENT`:

- `SHIPPING`: `PROCESSING`/`NOT_APPLICABLE` → `SHIPPED` (requires `trackingNumber`) → `DELIVERED`.
- `PICKUP_STORE`: `PROCESSING`/`NOT_APPLICABLE` → `READY_TO_PICKUP` → `PICKED_UP`.

Invalid or backward transitions return `409`, unpaid orders return `400`, and unknown orders return `404`.

`PATCH /orders/:id/tracking-number` requires an ADMIN or SUPERUSER JWT. It inserts the tracking number for a shipping order and sets `fulfillmentStatus` to `SHIPPED`.

Request Body:

```JSON
{
  "trackingNumber": "JX123456789ID"
}
```

The tracking number is trimmed and must be at most 100 characters. Pickup orders are rejected (`400`), an order that already has a tracking number is rejected (`409`), and an unknown order returns `404`.

`GET /orders/:id/shipping-label` requires an ADMIN or SUPERUSER JWT and returns an HTML page that is ready to print. It is available only for shipping orders with a tracking number. Pickup orders return `400`, missing tracking numbers return `409`, and unknown orders return `404`.

### Order status emails

The API sends order status emails asynchronously through SMTP so HTTP requests are not blocked. Emails go to the order's `customerEmail` (including guest checkout) when payment first becomes `SETTLEMENT`, when a tracking number is first issued, and when an order becomes `DELIVERED` or `PICKED_UP`. Duplicate payment webhooks do not resend the settled email.

Configure `SMTP_HOST`, `SMTP_PORT` (default `587`), `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM`, `SMTP_FROM_NAME` (optional), `SMTP_TLS` (optional, for implicit TLS/465), and `APP_BASE_URL` (optional, for order links). When `SMTP_USER` is a Gmail address, `SMTP_HOST` defaults to `smtp.gmail.com` and `SMTP_FROM` defaults to `SMTP_USER`.

### Users

`GET /users`, `POST /users`, `PUT /users/:id`, and `DELETE /users/:id` require a SUPERUSER JWT. User responses never include passwords.