# Simple Order Service API

Backend REST API untuk manajemen **Users**, **Products**, dan **Orders** menggunakan **Go**, **Gin**, dan **PostgreSQL** (`pgxpool`), dengan fokus pada integritas data transaksional dan penanganan race condition / deadlock pada skenario pemesanan maupun pembatalan order secara bersamaan.

## Tech Stack

- **Bahasa Pemrograman**: Go (`go 1.27.4`)
- **HTTP Framework**: [`github.com/gin-gonic/gin`](https://github.com/gin-gonic/gin)
- **Database**: PostgreSQL
- **Database Driver & Pool**: [`github.com/jackc/pgx/v5/pgxpool`](https://github.com/jackc/pgx/v5) (raw SQL)
- **Konfigurasi Environment**: [`github.com/joho/godotenv`](https://github.com/joho/godotenv)

---

## Struktur Proyek & Arsitektur

Proyek ini menerapkan pendekatan **Layered Architecture** agar pemisahan tanggung jawab antara transport HTTP, logika bisnis, akses database, dan model data tetap bersih dan mudah diuji:

```text
.
├── cmd/
│   └── api/
│       └── main.go                  # Entrypoint aplikasi, setup pool DB, DI, dan routing Gin
├── internal/
│   ├── config/
│   │   └── config.go                # Loader konfigurasi .env & environment variable
│   ├── database/
│   │   └── postgres.go              # Inisialisasi pgxpool beserta Ping verifikasi saat startup
│   ├── model/
│   │   ├── errors.go                # Sentinel errors (ErrNotFound, ErrInsufficientStock, dll.)
│   │   ├── user.go                  # Entity & request DTO untuk User
│   │   ├── product.go               # Entity & request DTO untuk Product
│   │   └── order.go                 # Entity, status constant, & request DTO untuk Order
│   ├── repository/
│   │   ├── user_repository.go       # Raw SQL CRUD User via pgxpool
│   │   ├── product_repository.go    # Raw SQL CRUD Product via pgxpool
│   │   └── order_repository.go      # Transaksi pgx.Tx untuk Create Order & Cancel Order + Query
│   ├── service/
│   │   ├── user_service.go          # Validasi & business logic User
│   │   ├── product_service.go       # Validasi & business logic Product
│   │   ├── order_service.go         # Normalisasi duplikat item, sort product_id, & business logic Order
│   │   ├── *_test.go                # Unit test service (mock repository)
│   │   └── order_integration_test.go# Integration & concurrency test langsung ke PostgreSQL
│   └── handler/
│       ├── response.go              # Helper JSON konsisten {"data": ...} / {"error": ...}
│       ├── user_handler.go          # HTTP handler endpoint Users
│       ├── product_handler.go       # HTTP handler endpoint Products
│       ├── order_handler.go         # HTTP handler endpoint Orders
│       └── handler_test.go          # Unit test HTTP endpoint via httptest
├── migrations/
│   ├── 001_init_schema.sql          # Skema awal tabel users, products, orders, order_items
│   └── 002_rename_order_items_product_id.sql # Perbaikan nama kolom proudct_id -> product_id
├── JPT_backend_test.postman_collection.json # Postman collection untuk uji endpoint manual
├── .env.example                     # Template variabel environment
├── go.mod
└── go.sum
```

---

## Desain Skema Database

Skema didefinisikan pada `migrations/001_init_schema.sql` dan `migrations/002_rename_order_items_product_id.sql`:

1. **`users`**
   - `id` (`SERIAL PRIMARY KEY`), `name` (`VARCHAR(100) NOT NULL`), `email` (`VARCHAR(100) UNIQUE NOT NULL`), `created_at` (`TIMESTAMPTZ`).
2. **`products`**
   - `id` (`SERIAL PRIMARY KEY`), `name` (`VARCHAR(100) NOT NULL`), `description` (`TEXT`), `price` (`NUMERIC(12,2) CHECK (price >= 0)`), `stocks` (`INT CHECK (stocks >= 0)`), `created_at`, `updated_at`.
3. **`orders`**
   - `id` (`SERIAL PRIMARY KEY`), `user_id` (`INT REFERENCES users(id)`), `status` (`VARCHAR(20)` — bernilai `'CONFIRMED'` saat dibuat dan `'CANCELLED'` saat dibatalkan), `total_amount` (`NUMERIC(12,2)`), `created_at`, `updated_at`.
   - Indeks: `idx_orders_user_id` pada `orders(user_id)`.
4. **`order_items`**
   - `id` (`SERIAL PRIMARY KEY`), `order_id` (`INT REFERENCES orders(id) ON DELETE CASCADE`), `product_id` (`INT REFERENCES products(id)` — di-rename dari `proudct_id` melalui migrasi `002`), `quantity` (`INT CHECK (quantity > 0)`), `price` (`NUMERIC(12,2) CHECK (price >= 0)`).
   - Indeks: `idx_order_items_order_id` pada `order_items(order_id)`.

---

## Strategi Transaksi, Concurrency & Anti-Deadlock

1. **Transaksi Atomik (`pgx.Tx`)**
   - Proses `CreateOrder` dan `CancelOrder` dibungkus dalam satu transaksi database (`BeginTx` + `defer tx.Rollback(ctx)` + `tx.Commit(ctx)`).
   - Jika salah satu produk tidak ditemukan atau stoknya tidak mencukupi saat membuat order, seluruh transaksi di-rollback sehingga tidak ada stok produk lain yang berubah maupun record `orders` yatim yang tersimpan.

2. **Row-Level Locking (`SELECT ... FOR UPDATE`)**
   - **Saat Create Order**: setiap baris produk dikunci dengan `SELECT id, name, price, stocks FROM products WHERE id = $1 FOR UPDATE`. Transaksi lain yang mencoba membeli produk yang sama akan menunggu hingga transaksi pertama selesai (`Commit` atau `Rollback`), sehingga mencegah *race condition* dan *overselling* (stok menjadi negatif).
   - **Saat Cancel Order**: baris order dikunci lebih dahulu dengan `SELECT id, status FROM orders WHERE id = $1 FOR UPDATE`. Jika dua request cancel masuk bersamaan untuk order yang sama, request kedua akan membaca status `'CANCELLED'` setelah request pertama commit dan langsung ditolak (`400 Bad Request`) tanpa mengembalikan stok dua kali (*double-restock*).

3. **Penggabungan Duplikat & Pengurutan `product_id` Ascending (Pencegahan Deadlock)**
   - Payload dengan `product_id` duplikat digabungkan `quantity`-nya terlebih dahulu, lalu daftar `product_id` diurutkan secara **ascending** baik di `OrderService` maupun di `OrderRepository` (saat `CreateOrder` dan `CancelOrder`).
   - Dengan menjamin urutan akuisisi row lock yang selalu konsisten (`product_id` kecil ke besar), siklus tunggu antar dua transaksi (*circular wait* / deadlock seperti Transaksi A mengunci Produk 1→2 sementara Transaksi B mengunci Produk 2→1) dapat dicegah.

---

## Daftar Endpoint API

Semua response menggunakan format JSON yang konsisten:
- Sukses: `{"data": ...}`
- Error: `{"error": "<pesan error>"}`

| Method | Endpoint | Deskripsi | Status Code |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Cek status server dan koneksi PostgreSQL (`Ping`) | `200`, `503` |
| `POST` | `/api/v1/users` | Membuat user baru (validasi email unik) | `201`, `400`, `409` |
| `GET` | `/api/v1/users` | Menampilkan daftar seluruh user | `200` |
| `POST` | `/api/v1/products` | Membuat produk baru (`price >= 0`, `stocks >= 0`) | `201`, `400` |
| `GET` | `/api/v1/products` | Menampilkan daftar seluruh produk | `200` |
| `GET` | `/api/v1/products/:id` | Menampilkan detail produk berdasarkan ID | `200`, `400`, `404` |
| `PUT` | `/api/v1/products/:id` | Memperbarui data produk berdasarkan ID | `200`, `400`, `404` |
| `POST` | `/api/v1/orders` | Membuat order baru (atomik + row locking) | `201`, `400`, `404` |
| `GET` | `/api/v1/orders` | Daftar semua order (mendukung filter `?user_id=...`) | `200`, `400` |
| `GET` | `/api/v1/orders/:id` | Detail order beserta array `items` | `200`, `400`, `404` |
| `POST` | `/api/v1/orders/:id/cancel` | Membatalkan order `CONFIRMED` & mengembalikan stok | `200`, `400`, `404` |

---

## Panduan Setup & Menjalankan Proyek

### 1. Konfigurasi `.env`

Salin template `.env.example` menjadi `.env`, lalu sesuaikan nilai `PORT` dan `DATABASE_URL`:

```bash
cp .env.example .env
```

Contoh isi `.env`:

```env
PORT=8080
DATABASE_URL=postgres://postgres:your_password@localhost:5432/jpt_project?sslmode=disable
```

### 2. Buat Database & Jalankan Migrasi SQL

Pastikan PostgreSQL berjalan dan database target (misalnya `jpt_project`) sudah dibuat, lalu jalankan file migrasi secara berurutan:

```bash
psql "$DATABASE_URL" -f migrations/001_init_schema.sql
psql "$DATABASE_URL" -f migrations/002_rename_order_items_product_id.sql
```

*(Jika belum meng-export `DATABASE_URL` di shell, ganti `"$DATABASE_URL"` dengan connection string PostgreSQL Anda.)*

### 3. Menjalankan Server

```bash
go mod tidy
go run ./cmd/api
```

Verifikasi health check:

```bash
curl http://localhost:8080/health
# Output: {"database":"connected","status":"ok"}
```

### 4. Menjalankan Automated Tests (Unit, Integration & Concurrency)

```bash
go test -v ./...
```

> **Perhatian:** `internal/service/order_integration_test.go` terhubung langsung ke database PostgreSQL yang dikonfigurasi pada `DATABASE_URL` di `.env` dan menjalankan `TRUNCATE TABLE order_items, orders, products, users RESTART IDENTITY CASCADE` sebelum setiap test. Gunakan database khusus development/testing agar data produksi tidak terhapus.

### 5. Mengimpor Postman Collection

File Postman Collection sudah tersedia di root folder: **`JPT_backend_test.postman_collection.json`**.

1. Buka aplikasi **Postman**.
2. Klik tombol **Import** di sudut kiri atas.
3. Pilih atau seret file `JPT_backend_test.postman_collection.json` ke dialog Import.
4. Pastikan server API sedang berjalan (`http://localhost:8080`) sebelum menjalankan request dari collection tersebut.
