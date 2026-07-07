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

### Talablar
- **Servisni ishga tushirish uchun:** faqat **Docker** + **Docker Compose (v2)**.
  Go ham, Postgres ham o'rnatish shart emas.
- **Kod bilan ishlash/test uchun (ixtiyoriy):** Go 1.22+, lint uchun `golangci-lint`.

### Noldan, 2 qadam

```bash
cp .env.example .env        # 1) config — namuna qiymatlar shundoq ishlaydi
docker compose up --build   # 2) db + migratsiya + app ni ko'taradi
```

> `.env` nusxasi **majburiy** — Compose o'zgaruvchilarni aynan shu fayldan o'qiydi.
> Birinchi marta ~40–60 soniya ketadi (image yuklash + Go build).

Bitta buyruq uch narsani **to'g'ri tartibda** ko'taradi: `postgres` (`pg_isready`
healthcheck) → `migrate` (migratsiyalarni qo'llab chiqib ketadi) → `app` (faqat
migratsiya muvaffaqiyatli tugagach). Tayyor bo'lganda log shunday tugaydi:

```
migrate-1  | 1/u create_drivers ...
migrate-1  | 2/u create_idempotency_keys ...
app-1      | {"msg":"connected to database"}
app-1      | {"msg":"http server listening","port":"8080"}
```

Servis `http://localhost:8080` da. **Boshqa terminalda** tekshiring:

```bash
curl -s localhost:8080/healthz
# {"status":"ok"}
```

### Kundalik buyruqlar

```bash
docker compose up --build -d   # fon rejimida (terminalni band qilmaydi)
docker compose logs -f app     # app loglarini kuzatish
docker compose down            # to'xtatish
docker compose down -v         # to'xtatish + ma'lumotlarni butunlay o'chirish
```

Foreground (`-d`siz) ishlatilsa, **Ctrl+C** graceful shutdown'ni ishga tushiradi
(joriy so'rovlar tugatilib, DB pool yopiladi).

### Muammolar (troubleshooting)

- **`port is already allocated` — 5432.** Hostda allaqachon Postgres bor. `.env`
  dagi `DB_PORT` ni boshqa qiymatga o'zgartiring (masalan `5544`) va qayta `docker
  compose up`. App baribir compose ichidan ulanadi — bu faqat host tomon porti.
- **`port is already allocated` — 8080.** `.env` dagi `HTTP_PORT` ni o'zgartiring
  (masalan `8081`), so'ng `curl localhost:8081/...`.
- **Kodni o'zgartirdim, lekin eski xatti-harakat.** `docker compose up --build`
  bilan qayta quring (image kesh'lanadi).
- **Toza boshlash.** `docker compose down -v` — volume bilan o'chiradi; keyingi
  `up` migratsiyani noldan qo'llaydi.

### Lokal ishlab chiqish (Go bilan)

Talab: Go 1.22+ (lint uchun `golangci-lint`).

```bash
make help              # barcha target'lar
make test              # unit testlar (Docker kerak emas)
make test-integration  # + testcontainers integration testlar (Docker kerak)
make lint              # golangci-lint
make migrate-up        # migratsiyalarni qo'lda qo'llash (compose migrate servisi)
make run               # serverni lokal ishga tushirish (.env + ishlaydigan Postgres kerak)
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

> Quyidagi `<id>` — **yaratish javobidagi haqiqiy UUID** bilan almashtiriladi.

```bash
# Yaratish (javobda "id" qaytadi — uni nusxalab oling)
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
kalitisiz bu **ikkita bir xil haydovchi** (yoki telefon konflikti bilan 409)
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
