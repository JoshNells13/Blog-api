# Blog Management API

RESTful API untuk platform publikasi artikel/blog yang dibangun menggunakan **Golang**, **Gin**, **GORM**, dan **MySQL** sesuai spesifikasi *Product Requirements Document (PRD) v1.0.0*.

---

## Fitur Utama

- **Authentication & User Management:** Registrasi, login, password hashing (`bcrypt`), autentikasi berbasis **JWT**, dan endpoint profil pengguna (`/api/v1/auth/me`).
- **Role-Based Authorization & Ownership:** Tiga peran akses (*Guest*, *Registered User*, *Administrator*). Pengguna hanya dapat mengubah/menghapus artikel miliknya sendiri, sedangkan Administrator dapat mengelola kategori dan seluruh artikel.
- **Post Management:** CRUD artikel dengan status `draft` atau `published`, pembuatan `slug` unik otomatis (atau kustom), serta pembacaan detail berdasarkan **ID** maupun **slug**.
- **Category Management:** CRUD kategori oleh Administrator dengan proteksi relasi (menolak penghapusan kategori yang masih digunakan oleh artikel).
- **Search, Filtering & Pagination:** Pencarian judul artikel (`search`), filter kategori (`category_id`), filter status sesuai hak akses (`status`), serta pagination (`page`, `limit`).

---

## Struktur Direktori

```text
blog-api/
├── config/
│   └── database.go
├── models/
│   ├── user.go
│   ├── post.go
│   └── category.go
├── controllers/
│   ├── auth_controller.go
│   ├── post_controller.go
│   └── category_controller.go
├── middleware/
│   └── auth_middleware.go
├── routes/
│   └── routes.go
├── main.go
├── api_test.go
├── bruno_collection.json
├── bruno/
│   ├── bruno.json
│   ├── environments/
│   │   └── Local.bru
│   ├── 1. Authentication/
│   ├── 2. Categories/
│   └── 3. Posts/
├── .env.example
├── .gitignore
└── go.mod
```

---

## Prasyarat & Instalasi

1. **Go** versi `1.22+`
2. **MySQL** versi `8.0+` (atau MariaDB `10.5+`)

### 1. Buat Database MySQL

```sql
CREATE DATABASE blog_management_db CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
```

### 2. Konfigurasi Environment Variable

Salin `.env.example` menjadi `.env` dan sesuaikan kredensial MySQL serta `JWT_SECRET`:

```bash
cp .env.example .env
```

Isi `.env`:

```env
PORT=8081
GIN_MODE=debug

DB_HOST=127.0.0.1
DB_PORT=3306
DB_USER=root
DB_PASSWORD=
DB_NAME=blog_management_db
DB_CHARSET=utf8mb4

JWT_SECRET=ganti_dengan_secret_key_acak_yang_aman
JWT_EXPIRES_HOURS=24

# Opsional: akun Administrator awal yang di-seed otomatis saat startup
ADMIN_NAME=Administrator
ADMIN_EMAIL=admin@example.com
ADMIN_PASSWORD=admin12345
```

### 3. Jalankan Server

```bash
go mod tidy
go run main.go
```

Server akan berjalan di `http://localhost:8081` dan GORM akan menjalankan migrasi tabel (`users`, `categories`, `posts`) secara otomatis.

### 4. Jalankan Pengujian Otomatis

```bash
go test -v ./...
```

---

## Spesifikasi Endpoint API

Seluruh endpoint menggunakan prefix `/api/v1`. Endpoint yang memerlukan autentikasi wajib menyertakan header:

```http
Authorization: Bearer <JWT_TOKEN>
```

### 1. Authentication

| Method | Endpoint | Access | Deskripsi |
|---|---|---|---|
| `POST` | `/api/v1/auth/register` | Public | Registrasi pengguna baru (`role: user`) |
| `POST` | `/api/v1/auth/login` | Public | Login dan mendapatkan token JWT |
| `GET` | `/api/v1/auth/me` | Authenticated | Melihat profil pengguna yang sedang login |

**Contoh Request `POST /api/v1/auth/register`:**
```json
{
  "name": "Budi Santoso",
  "email": "budi@example.com",
  "password": "password123"
}
```

**Contoh Request `POST /api/v1/auth/login`:**
```json
{
  "email": "budi@example.com",
  "password": "password123"
}
```

---

### 2. Categories

| Method | Endpoint | Access | Deskripsi |
|---|---|---|---|
| `GET` | `/api/v1/categories` | Public | Daftar seluruh kategori |
| `GET` | `/api/v1/categories/:id` | Public | Detail kategori berdasarkan ID |
| `POST` | `/api/v1/categories` | Admin | Membuat kategori baru |
| `PUT` | `/api/v1/categories/:id` | Admin | Memperbarui kategori |
| `DELETE` | `/api/v1/categories/:id` | Admin | Menghapus kategori (ditolak jika masih dipakai artikel) |

**Contoh Request `POST /api/v1/categories`:**
```json
{
  "name": "Golang",
  "description": "Artikel seputar pemrograman Go dan backend"
}
```

---

### 3. Posts

| Method | Endpoint | Access | Deskripsi |
|---|---|---|---|
| `GET` | `/api/v1/posts` | Public* | Daftar artikel dengan search, filter, & pagination |
| `GET` | `/api/v1/posts/:id` | Public* | Detail artikel berdasarkan **ID** atau **slug** |
| `POST` | `/api/v1/posts` | Authenticated | Membuat artikel baru |
| `PUT` | `/api/v1/posts/:id` | Post Owner / Admin | Memperbarui artikel |
| `DELETE` | `/api/v1/posts/:id` | Post Owner / Admin | Menghapus artikel |

*\*Catatan Akses Draft:*
- **Guest** hanya dapat melihat artikel berstatus `published` (meminta `?status=draft` atau membuka detail artikel `draft` akan menghasilkan `403 Forbidden`).
- **Registered User** dapat melihat seluruh artikel `published` serta artikel `draft` miliknya sendiri.
- **Administrator** dapat melihat dan memfilter seluruh artikel `published` maupun `draft`.

**Contoh Request `POST /api/v1/posts`:**
```json
{
  "title": "Membangun REST API dengan Gin dan GORM",
  "content": "Pembahasan lengkap arsitektur REST API menggunakan Golang...",
  "category_id": 1,
  "status": "published"
}
```

**Query Parameters `GET /api/v1/posts`:**
- `page` (default `1`): Nomor halaman
- `limit` (default `10`, maks `100`): Jumlah artikel per halaman
- `search`: Pencarian berdasarkan judul artikel (case-insensitive)
- `category_id`: Filter berdasarkan ID kategori
- `status`: Filter status (`published` atau `draft`, dibatasi sesuai hak akses)

Contoh:
```http
GET /api/v1/posts?page=1&limit=10&search=gin&category_id=1&status=published
```

---

## Pengujian dengan Bruno

Tersedia dua opsi yang keduanya sudah divalidasi penuh untuk **Bruno (v4.4+)**:

1. **Via Import JSON (`Import Collection`):**
   - Buka **Bruno** → klik **Import Collection** → pilih **Bruno Collection** → pilih file `bruno_collection.json`.
2. **Via Open Folder (`Open Collection`):**
   - Buka **Bruno** → klik **Open Collection** → pilih folder `bruno/` di dalam direktori project ini (jangan pilih file `bruno/bruno.json` lewat menu *Import*, karena `bruno/bruno.json` adalah manifest folder `.bru`).

Setelah koleksi terbuka:
- Pastikan environment **Local** aktif di pojok kanan atas (`base_url`: `http://localhost:8081/api/v1`).
- Jalankan request **Login User** atau **Login Admin** pada folder `1. Authentication` — script *post-response* akan menyimpan JWT otomatis ke `{{user_token}}` dan `{{admin_token}}`.
