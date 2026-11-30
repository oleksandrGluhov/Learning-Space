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

Тести ходять у справжній Postgres, тож потрібна **окрема** база `learnin_test` (перед кожним тестом її таблиці очищаються).
Її створює сервіс `db-test-init` у `docker-compose.yml` (одноразово, на наявному томі теж):

```
docker compose up -d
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
| `TESSERACT_PATH` | `tesseract` | шлях до `tesseract.exe`, якщо його немає в PATH (зі скісними рисками: `C:/Program Files/Tesseract-OCR/tesseract.exe`) |
| `POPPLER_PATH` | порожньо (PATH) | папка з `pdftoppm`, `pdftotext` і `pdfinfo` (наприклад, `C:/poppler/Library/bin`) |
| `TESSDATA_PREFIX` | папка `tessdata` поруч із tesseract | необов'язково: папка з `ukr.traineddata` і `eng.traineddata`; її читає сам tesseract |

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

## Розпізнавання тексту (Tesseract)

Скан без текстового шару можна розпізнати: у меню файлу з'являється «Розпізнати текст», і розпізнавання
йде локально у фоні (мови `ukr+eng`). Документи нікуди не надсилаються.

- Наявність тексту перевіряється по всьому документу під час завантаження: якщо текст є хоча б на одній
  сторінці, розпізнавання не пропонується.
- Файли, завантажені до появи цієї можливості, не перевірялись і розпізнавання не пропонують. Завантаж їх знову.
- Бекенд **не запускається** без `tesseract` (з мовами `ukr` і `eng`), `pdftoppm`, `pdftotext` і `pdfinfo`:
  замість тихої поломки він одразу друкує, чого бракує і яку змінну задати.

Встановлення на Windows:

1. Tesseract, збірка UB Mannheim (https://github.com/UB-Mannheim/tesseract/wiki, або
   `winget install --id UB-Mannheim.TesseractOCR`). В інсталяторі в додаткових мовних даних познач Ukrainian.
   Якщо `ukr` усе одно немає, поклади `ukr.traineddata` з https://github.com/tesseract-ocr/tessdata
   у папку `tessdata` поруч із `tesseract.exe` (або задай `TESSDATA_PREFIX` на папку з `ukr.traineddata` і `eng.traineddata`).
2. Poppler для Windows: архів із https://github.com/oschwartz10612/poppler-windows/releases розпакуй у
   постійну папку; `pdftoppm.exe`, `pdftotext.exe` і `pdfinfo.exe` лежать у `Library/bin`.
   `pdftotext`, що йде з Git Bash, це xpdf, а не Poppler, і не підходить.
3. У `.env` у корені проєкту вкажи шляхи зі скісними рисками (так не потрібно міняти PATH):

```
TESSERACT_PATH=C:/Program Files/Tesseract-OCR/tesseract.exe
POPPLER_PATH=C:/poppler/Library/bin
```

4. Перевір мови: `tesseract --list-langs` (повний шлях до `tesseract.exe`, якщо його немає в PATH) має показати `eng` і `ukr`.

Тест справжнього движка (пропускається, доки інструментів немає):

```
cd backend
go test ./internal/ocr -run TestTesseractIntegration -v
```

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
| POST | `/api/files/:id/ocr` | запустити розпізнавання файлу без текстового шару, відповідь 202; стан у полях файлу `ocrStatus` / `ocrError` з `GET /api/subjects` |
| POST | `/api/chat` | питання `{question, history?}` → `{answer}`; без `AI_API_KEY` — 503 |

Помилки повертаються як `{"error": "..."}`.
