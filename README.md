# Learnin Space

Навчальний застосунок: Go + Gin (бекенд), PostgreSQL (Docker), React/Vite (фронтенд).

```
backend/    Go API (Gin), порт 8081
frontend/   React + Vite, порт 5173 (проксує /api -> :8081)
docker-compose.yml   PostgreSQL 17
```

## Налаштування (один раз)

Скопіюй `.env.example` у `.env` у корені проєкту і заміни `change_me` на свій пароль
(в обох місцях: `POSTGRES_PASSWORD` і `DATABASE_URL`):

```
cp .env.example .env
```

## Запуск

База даних (потрібен запущений Docker Desktop):

```
docker compose up -d db
```

Бекенд (міграції застосовуються самі при старті):

```
cd backend
go run .
```

Фронтенд (в іншому терміналі):

```
cd frontend
npm install
npm run dev
```

Відкрий http://localhost:5173 — там має показатись `Статус бекенду: ok`.

## База даних

| Команда | Що робить |
|---|---|
| `docker compose up -d db` | запустити Postgres |
| `docker compose down` | зупинити (дані зберігаються) |
| `docker compose down -v` | зупинити і **стерти всі дані** |
| `docker compose exec db psql -U learnin -d learnin` | відкрити psql |

PDF-файли лежать на диску в `backend/uploads/<id предмета>/`, у БД — тільки метадані.

## Тести бекенду

Тести ходять у справжній Postgres, тож потрібна **окрема** база (перед кожним тестом її таблиці очищаються):

```
docker compose exec db psql -U learnin -d postgres -c "CREATE DATABASE learnin_test"
```

Потім запуск (рядок підключення — як `DATABASE_URL`, але з `/learnin_test`):

```
cd backend
$env:TEST_DATABASE_URL = "postgres://learnin:ПАРОЛЬ@localhost:5432/learnin_test?sslmode=disable"
go test ./...
```

Без `TEST_DATABASE_URL` тести пропускаються.

## Змінні оточення бекенду

| Змінна | За замовчуванням | Опис |
|---|---|---|
| `DATABASE_URL` | — (обов'язкова) | рядок підключення до Postgres |
| `PORT` | `8081` | порт API (8080 часто зайнятий; якщо змінюєш, онови проксі в `frontend/vite.config.js`) |
| `UPLOAD_DIR` | `./uploads` | куди зберігати PDF |
| `MAX_UPLOAD_MB` | `50` | максимальний розмір файлу |
| `GIN_MODE` | debug | `release` вимикає debug-логи Gin |
| `AI_API_KEY` | — | ключ API (NVIDIA NIM: `nvapi-...`); без нього чат ШІ вимкнений, решта працює |
| `AI_MODEL` | `meta/llama-3.3-70b-instruct` | ID моделі (див. build.nvidia.com) |
| `AI_BASE_URL` | `https://integrate.api.nvidia.com/v1` | адреса OpenAI-сумісного API |

## ШІ (чат у правій колонці)

Використовується NVIDIA NIM (build.nvidia.com): безкоштовний тріал для розробки й прототипів.
Налаштування:

1. Зайди на https://build.nvidia.com, увійди й створи API-ключ (починається з `nvapi-`).
2. Впиши його в `.env` як `AI_API_KEY=...` і перезапусти бекенд.
3. Якщо моделі за замовчуванням немає у твоєму акаунті, обери іншу на build.nvidia.com і
   впиши її ID в `AI_MODEL`. Reasoning-моделі (Nemotron, DeepSeek-R1) краще не брати:
   вони віддають «роздуми» разом з відповіддю.

Запити йдуть у форматі OpenAI chat completions, тож через `AI_BASE_URL` можна підключити й інший
сервіс (Groq, локальний Ollama `http://localhost:11434/v1`), змінивши також `AI_MODEL` і ключ.

Це звичайний чат із моделлю, не пов'язаний із предметами та файлами: модель не бачить твоїх PDF,
і вони нікуди не надсилаються. До NVIDIA йдуть лише текст питань і попередні репліки розмови.
Історія зберігається в `localStorage` браузера (одна на весь застосунок), кнопка «Очистити» стирає її.

Ліміти тріалу NVIDIA не публікує (за повідомленнями користувачів, близько 40 запитів на хвилину;
твій ліміт видно у правому верхньому куті build.nvidia.com). При перевищенні чат покаже
повідомлення про ліміт. Тріал не призначений для продакшену, і не пиши в чат конфіденційного.

## API

| Метод | Шлях | Опис |
|---|---|---|
| GET | `/api/health` | статус бекенду та БД |
| GET | `/api/subjects` | предмети разом з файлами |
| POST | `/api/subjects` | створити `{name, color?}` |
| PATCH | `/api/subjects/:id` | змінити `{name?, color?, position?}` |
| DELETE | `/api/subjects/:id` | видалити предмет і його файли |
| POST | `/api/subjects/:id/files` | завантажити PDF (multipart, поле `file`) |
| PATCH | `/api/files/:id` | перейменувати `{name}` |
| DELETE | `/api/files/:id` | видалити файл |
| GET | `/api/files/:id/content` | віддати PDF (підтримує Range) |
| POST | `/api/chat` | питання `{question, history?}` → `{answer}`; без `AI_API_KEY` — 503 |

Помилки повертаються як `{"error": "..."}`.
