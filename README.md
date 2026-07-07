# Driver Registry Service

Taksi kompaniyasi uchun haydovchilarni ro'yxatga olish va boshqarish bo'yicha
kichik backend servis. REST API orqali haydovchilar ustida CRUD amallarini
bajaradi, ma'lumotlarni PostgreSQL'da saqlaydi.

## Texnologiyalar

| Qatlam | Tanlov | Sabab (qisqa) |
|---|---|---|
| Router | [chi/v5](https://github.com/go-chi/chi) | 100% `net/http`-mos: handler va middleware standart signaturada qoladi, chi faqat route guruhlash va `URLParam`ni qulaylashtiradi |
| DB drayveri | [pgx/v5](https://github.com/jackc/pgx) (`pgxpool`) + xom SQL | `lib/pq` maintenance rejimida; pgx conflict uchun typed `*pgconn.PgError` beradi; query builder faqat bitta endpointga foyda qilardi |
| Migratsiya | [golang-migrate](https://github.com/golang-migrate/migrate) (`.sql` fayllar) | oddiy, versiyalangan, tildan mustaqil |
| Log | `log/slog` (JSON) | standart kutubxona, strukturali |
| Testlar | standart `testing` + [testcontainers-go](https://github.com/testcontainers/testcontainers-go) | unit'lar Docker'siz, integration real Postgres'da |

## Ishga tushirish

Talab: **Docker** va **Docker Compose**. Boshqa hech narsa shart emas.

```bash
cp .env.example .env      # namuna qiymatlar yetarli, o'zgartirish shart emas
docker compose up --build
```

Bitta buyruq uch narsani ketma-ket ko'taradi:

1. **postgres** — `pg_isready` healthcheck bilan;
2. **migrate** — DB sog'lom bo'lgach migratsiyalarni qo'llaydi va chiqib ketadi;
3. **app** — migratsiya muvaffaqiyatli tugagachgina ishga tushadi.

Servis `http://localhost:8080` da. Tekshirish:

```bash
curl -s localhost:8080/healthz
# {"status":"ok"}
```

Tozalash: `docker compose down -v` (volume bilan).

### Lokal ishlab chiqish (Docker'siz app)

```bash
make help              # barcha target'lar
make test              # unit testlar (Docker kerak emas)
make test-integration  # + testcontainers integration testlar (Docker kerak)
make lint              # golangci-lint
make migrate-up        # migratsiyalarni qo'lda qo'llash (dockerized migrate)
make run               # serverni lokal ishga tushirish (.env kerak)
```

## API

Barcha yo'llar `/api/v1` prefiksi bilan. Xatolar yagona formatda:

```json
{ "error": { "code": "DRIVER_NOT_FOUND", "message": "driver not found" } }
```

| Metod | Yo'l | Status |
|---|---|---|
| `POST` | `/api/v1/drivers` | 201 (yoki 200 — idempotent replay) |
| `GET` | `/api/v1/drivers/{id}` | 200 / 404 |
| `GET` | `/api/v1/drivers` | 200 (`{data, meta}`) |
| `PATCH` | `/api/v1/drivers/{id}` | 200 |
| `DELETE` | `/api/v1/drivers/{id}` | 204 (soft delete) |
| `PATCH` | `/api/v1/drivers/{id}/status` | 200 |
| `GET` | `/healthz` | 200 / 503 |
| `GET` | `/metrics` | 200 (Prometheus) |

To'liq misollar: [`requests.http`](./requests.http). Spetsifikatsiya:
[`docs/openapi.yaml`](./docs/openapi.yaml).

### Curl misollari

```bash
# Yaratish
curl -s -X POST localhost:8080/api/v1/drivers \
  -H 'Content-Type: application/json' \
  -d '{"full_name":"Ali Valiyev","phone":"+998901234567","license_number":"AB1234567","car_model":"Cobalt","car_plate":"01A123BC"}'

# Ro'yxat (pagination + filtr + qidiruv)
curl -s 'localhost:8080/api/v1/drivers?page=1&limit=20&status=active&search=Ali'

# Bitta haydovchi
curl -s localhost:8080/api/v1/drivers/<id>

# Qisman yangilash
curl -s -X PATCH localhost:8080/api/v1/drivers/<id> \
  -H 'Content-Type: application/json' -d '{"car_model":"Malibu"}'

# Status o'zgartirish
curl -s -X PATCH localhost:8080/api/v1/drivers/<id>/status \
  -H 'Content-Type: application/json' -d '{"status":"blocked"}'

# O'chirish (soft delete)
curl -s -X DELETE localhost:8080/api/v1/drivers/<id>

# Idempotent yaratish — bir xil kalit bilan qayta yuborsangiz dublikat bo'lmaydi
curl -s -X POST localhost:8080/api/v1/drivers \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: signup-0001' \
  -d '{"full_name":"Vali Aliyev","phone":"+998907654321","license_number":"CD765","car_model":"Malibu","car_plate":"01B456CD"}'
```

### Query parametrlar (`GET /api/v1/drivers`)

- `page` (default 1), `limit` (default 20, maksimal 100 — oshig'i clamp qilinadi);
- `status` — `active` / `inactive` / `blocked`;
- `search` — `full_name` yoki `phone` bo'yicha qisman moslik (ILIKE).

## Loyiha strukturasi

```
cmd/server        — main: config, wiring, graceful shutdown
internal/api      — HTTP handlerlar, DTO/validatsiya, error envelope, middleware, metrics
internal/service  — biznes logika (UUID, default status, paging clamp), repo interfeysi
internal/repository — pgx + xom SQL, sentinel xatolarga mapping
internal/models   — domen tiplari va sentinel xatolar
internal/config   — env'dan konfiguratsiya
migrations        — golang-migrate .sql fayllar
docs/openapi.yaml — API spetsifikatsiyasi
```

Uch qatlam: `handler → service → repository`. Yagona interfeys —
`DriverRepository` — **service** paketida (iste'molchi tomonida) e'lon qilinadi
("accept interfaces, return structs"), shuning uchun service DB'siz, qo'lda
yozilgan in-memory fake bilan test qilinadi.

## Qarorlar va trade-off'lar

- **Soft delete + partial unique index.** `deleted_at` bilan o'chiraman, har o'qish
  `deleted_at IS NULL` bilan filtrlanadi. `phone`/`license_number`/`car_plate`
  uchun oddiy UNIQUE emas, balki `WHERE deleted_at IS NULL` sharti bilan uch
  **alohida nomlangan** partial unique index qo'ydim — o'chirilgan haydovchi
  telefonini yangi haydovchi qayta ishlata oladi, aktiv dublikat esa 23505
  beradi. 409 mapping aynan shu index nomlariga tayanadi.
- **Konflikt: SELECT-oldin-INSERT emas.** Dublikatni oldindan tekshirmayman
  (race bo'lardi) — to'g'ridan-to'g'ri INSERT qilaman va `*pgconn.PgError`
  kodini (`23505`) constraint nomi bo'yicha tegishli sentinel xatoga o'giraman.
- **PATCH — pointer maydonli DTO.** `*string` bilan "yuborilmagan" (nil) va
  "bo'sh yuborilgan" farqlanadi. `encoding/json` yo'q maydonni nil qoldiradi.
- **Status ikki yo'ldan o'zgarmaydi.** Umumiy `PATCH` faqat profil maydonlarini
  yangilaydi; status alohida `PATCH .../status` endpointi orqali — ikki yo'lni
  ataylab ajratdim.
- **Validatsiya rune bilan.** `full_name` uzunligi bayt emas, **rune** bilan
  sanaladi (kirill/lotin ismlar chegarada to'g'ri ishlashi uchun).
- **Xatolar sirt chiqmaydi.** Ichki xatolar to'liq faqat logga yoziladi, mijozga
  generic `500` matn qaytadi — DB xabari/stack trace hech qachon oshkor bo'lmaydi.
- **Observability endpointlari middleware'siz.** `/healthz` va `/metrics`
  rate-limit va request-log'dan tashqarida (monitoring shovqin qilmasin va
  bloklanmasin).
- **Metrics label — route pattern.** Metrikada raw path emas, chi route pattern
  (`/api/v1/drivers/{id}`) ishlatiladi — aks holda har `id` alohida label bo'lib
  cardinality portlardi.
- **Nimani soddalashtirdim:** rate limiter IP'ni `RemoteAddr`dan oladi (proxy
  ortida ishonchli `X-Forwarded-For` kerak bo'lardi); idempotency kalitlariga
  hozircha TTL/tozalash yo'q (kelajakda — pastga qarang); autentifikatsiya yo'q
  (topshiriq talab qilmaydi).

## Mening g'oyam — Idempotency-Key

**Nima.** `POST /api/v1/drivers` endpointi ixtiyoriy `Idempotency-Key` header'ini
qo'llab-quvvatlaydi. Mijoz tarmoq uzilishi tufayli so'rovni qayta yuborsa, xuddi
shu kalit bilan **dublikat haydovchi yaratilmaydi** — birinchi marta yaratilgan
haydovchi qaytadi (`200`, `Idempotent-Replayed: true` header'i bilan). Xuddi shu
kalit **boshqa body** bilan kelsa — bu mijoz xatosi, `409`
(`IDEMPOTENCY_KEY_CONFLICT`). Body'ning sha256 barmoq izi shu tekshiruvni beradi.

**Nega foydali.** Real taksi tizimida mobil ilova yoki tashqi servis yomon
tarmoqda ishlaydi: so'rov yuborilib, javob yo'qolsa, mijoz qayta uradi. Idempotency
kalitisiz bu **ikkита bir xil haydovchi** (yoki telefon konflikti bilan 409)
degani. Bu — to'lov tizimlaridagi (Stripe) standart, ishonchli yaratish uchun
production-darajali yechim.

**Qanday ishlaydi (muhandislik nuqtai nazari).** Kalit **transaksiya ichida
birinchi** INSERT qilinadi. Uning PRIMARY KEY'i bir vaqtda kelgan retry'larni
serializatsiya qiladi: ikkinchi so'rov birinchisining commit'ini kutadi, so'ng
23505 oladi va tayyor natijani replay qiladi. Agar haydovchi INSERT'i unique
konfliktga uchrasa, butun transaksiya (kalit bilan birga) rollback bo'ladi.

**Kelajakda qanday rivojlantirish mumkin.**
- Kalitlarga **TTL** (masalan, 24 soatdan eski yozuvlarni davriy tozalash yoki
  `created_at` bo'yicha partial cleanup) — jadval cheksiz o'smasligi uchun.
- Kalitni faqat `POST` emas, barcha mutatsion (`PATCH`/`DELETE`) endpointlarga
  yoyish.
- Javob body'sini ham saqlab, aynan bir xil javobni (status kodi bilan) qaytarish.

## Sarflangan taxminiy vaqt

~10–12 soat (majburiy qism + barcha 7 bonus + idempotency g'oyasi).

<!-- Eslatma: bu raqamni o'zingizning haqiqiy vaqtingizga moslang; halol yozing. -->
