# Driver Registry Service

Taksi kompaniyasi uchun haydovchilarni ro'yxatga olish servisi. REST API orqali
CRUD amallarini bajaradi, ma'lumotlarni PostgreSQL'da saqlaydi.

## Texnologiyalar

| Qatlam | Tanlov | Sabab |
|---|---|---|
| Router | [chi/v5](https://github.com/go-chi/chi) | 100% `net/http`-mos; faqat route guruhlash va param olishni qulaylashtiradi |
| DB | [pgx/v5](https://github.com/jackc/pgx) + xom SQL | conflict uchun typed `*pgconn.PgError`; `lib/pq` maintenance'da |
| Migratsiya | [golang-migrate](https://github.com/golang-migrate/migrate) | oddiy, versiyalangan `.sql` fayllar |
| Log | `log/slog` (JSON) | standart, strukturali |
| Testlar | `testing` + [testcontainers-go](https://github.com/testcontainers/testcontainers-go) | unit Docker'siz, integration real Postgres'da |

## Ishga tushirish

Talab: **Docker** + **Docker Compose**. Boshqa hech narsa shart emas.

```bash
cp .env.example .env        # majburiy — Compose o'zgaruvchilarni shundan o'qiydi
docker compose up --build   # db + migratsiya + app ni ketma-ket ko'taradi
```

Servis `http://localhost:8080` da. Tekshirish (boshqa terminalda):

```bash
curl -s localhost:8080/healthz     # {"status":"ok"}
```

Fon rejimida: `docker compose up -d`. To'xtatish: `docker compose down -v`.
Agar `5432`/`8080` band bo'lsa — `.env` dagi `DB_PORT`/`HTTP_PORT` ni o'zgartiring.

Lokal ishlab chiqish uchun (Go 1.22+): `make test`, `make test-integration`,
`make lint`, `make run`. Barcha target'lar: `make help`.

## API

Barcha yo'llar `/api/v1` prefiksi bilan. Xatolar yagona formatda:
`{"error":{"code":"...","message":"..."}}`.

| Metod | Yo'l | Tavsif |
|---|---|---|
| `POST` | `/api/v1/drivers` | Yaratish (201; `Idempotency-Key` bilan retry-xavfsiz) |
| `GET` | `/api/v1/drivers/{id}` | Bitta haydovchi (200 / 404) |
| `GET` | `/api/v1/drivers` | Ro'yxat — `page`, `limit`, `status`, `search` (`{data, meta}`) |
| `PATCH` | `/api/v1/drivers/{id}` | Qisman yangilash |
| `DELETE` | `/api/v1/drivers/{id}` | O'chirish (soft delete, 204) |
| `PATCH` | `/api/v1/drivers/{id}/status` | Statusni o'zgartirish |
| `GET` | `/healthz` | Health check (DB bilan, 200 / 503) |
| `GET` | `/metrics` | Prometheus metrikalar |
| `GET` | `/docs` | Interaktiv Swagger UI |
| `GET` | `/openapi.yaml` | Xom OpenAPI spetsifikatsiyasi |

Misol:

```bash
curl -s -X POST localhost:8080/api/v1/drivers -H 'Content-Type: application/json' \
  -d '{"full_name":"Ali Valiyev","phone":"+998901234567","license_number":"AB1234567","car_model":"Cobalt","car_plate":"01A123BC"}'

curl -s 'localhost:8080/api/v1/drivers?status=active&search=Ali'
```

To'liq misollar: [`requests.http`](./requests.http). Servis ishlab turganda
interaktiv **Swagger UI**: <http://localhost:8080/docs> (spec manbasi:
[`docs/openapi.yaml`](./docs/openapi.yaml)).

## Loyiha strukturasi

```
cmd/server          — main: config, wiring, graceful shutdown
internal/api        — handlerlar, DTO/validatsiya, error envelope, middleware, metrics
internal/service    — biznes logika (UUID, default status, paging clamp) + repo interfeysi
internal/repository — pgx + xom SQL, sentinel xatolarga mapping
internal/models     — domen tiplari va sentinel xatolar
internal/config     — env'dan konfiguratsiya
migrations          — golang-migrate .sql fayllar
docs/openapi.yaml   — API spetsifikatsiyasi
```

Uch qatlam: `handler → service → repository`. Yagona interfeys —
`DriverRepository` — service paketida (iste'molchi tomonida) e'lon qilinadi, shuning
uchun service DB'siz, qo'lda yozilgan in-memory fake bilan test qilinadi.

## Bajarilgan qismlar

**Majburiy (§3):** REST CRUD, PostgreSQL + pgx (xom SQL), migratsiyalar, env-config,
Docker Compose, strukturali log, graceful shutdown, context uzatish, testlar
(unit + httptest + table-driven), README — ✅ hammasi.

**Bonus (§3, ixtiyoriy — 7/7):**

- ✅ testcontainers integratsion testlar
- ✅ Makefile (run / test / lint / migrate)
- ✅ golangci-lint — 0 issues
- ✅ Rate limiting middleware (IP bo'yicha)
- ✅ OpenAPI/Swagger — spec + **jonli Swagger UI** (`/docs`)
- ✅ Prometheus metrikalar (`/metrics`)
- ✅ Soft delete + o'chirilganlarni filtrdan chiqarish

**Challenge (§3.1):** ✅ Idempotency-Key — pastda "Mening g'oyam" bo'limi.

## Qarorlar va trade-off'lar

- **Soft delete + partial unique index.** `deleted_at` bilan o'chiraman; `phone`/
  `license_number`/`car_plate` uchun `WHERE deleted_at IS NULL` sharti bilan unique
  index — o'chirilgan haydovchi telefonini qayta ishlatish mumkin, aktiv dublikat
  esa 409 beradi.
- **Konflikt oldindan tekshirilmaydi.** SELECT-oldin-INSERT o'rniga to'g'ridan-to'g'ri
  INSERT; `23505` xatosi constraint nomi bo'yicha aniq sentinel xatoga o'giriladi
  (race yo'q).
- **PATCH — pointer DTO.** `*string` bilan "yuborilmagan" (nil) va "bo'sh" farqlanadi.
- **Validatsiya rune bilan.** `full_name` uzunligi bayt emas, rune bilan sanaladi.
- **Xatolar sirt chiqmaydi.** Ichki xatolar faqat logga; mijozga generic `500`.
- **Observability endpointlari** (`/healthz`, `/metrics`) rate-limit va log'dan tashqarida.
- **Ataylab soddalashtirdim:** IP `RemoteAddr`dan olinadi (proxy ortida
  `X-Forwarded-For` kerak bo'lardi); idempotency kalitlariga TTL yo'q; autentifikatsiya yo'q.

## Mening g'oyam — Idempotency-Key

`POST /api/v1/drivers` ixtiyoriy `Idempotency-Key` header'ini qo'llab-quvvatlaydi:
mijoz tarmoq uzilishida so'rovni qayta yuborsa, xuddi shu kalit bilan **dublikat
haydovchi yaratilmaydi** — birinchi natija qaytadi (`200`); boshqa body bilan kelsa
`409`. Muhandislik tomoni: kalit transaksiya ichida **birinchi** INSERT qilinadi va
uning PRIMARY KEY'i bir vaqtdagi retry'larni serializatsiya qiladi. Real taksi
tizimida yomon tarmoqdagi retry'lar uchun bu — Stripe uslubidagi production yechim.
Kelajakda: kalitlarga TTL/tozalash va boshqa mutatsion endpointlarga yoyish.
