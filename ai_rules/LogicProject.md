# Логика проекта АСУОП (bbs-aptcms)

> Цель файла — быстро ввести агента ИИ в контекст структуры и логики без перечитывания кода.
> Все пути относительны корня `D:\project\bbs-aptcms`. ТЗ (бизнес-требования) — в `doc\ТЗ\instruction\0X_*.md` (входная точка `00_README.md`).

## 1. Что это
Веб-система управления обучением и аттестацией персонала (АСУОП), мульти-арендатор:
ЛК предприятия (регистрация, профиль, тарифы/биллинг, оргструктура, персонал) + служебный контур админки платформы. Работает с ПДн (152-ФЗ): пароли/токены/телефоны не логировать.

## 2. Стек (фактический код, НЕ как в AI_CONTEXT.md!)
- Backend: **Go 1.26.3**, роутер **Gin v1.12.0**, модуль `bbs-aptcms/backend` (go.mod).
  - БД: **`database/sql` + драйвер `pgx/v5/stdlib`** (НЕ чистый pgx, НЕ pgxpool). Транзакции — `*sql.Tx`.
  - JWT `golang-jwt/jwt/v5`, bcrypt, `google/uuid`, `gofpdf` (PDF-счета), `shopspring/decimal`.
  - Миграции: собственный раннер `internal/migration`.
- Frontend: **React 18 + TS + Vite 5 + MUI v9**, `react-router-dom` 6, axios.
- ⚠️ AI_CONTEXT.md описывает устаревшую «чистую архитектуру pgx/pgxpool» — доверяй ФАКТИЧЕСКОМУ коду (Gin + database/sql).

## 3. Структура Backend (паттерн: handler + service + repository + routes + model)
Точка входа: `backend/cmd/server/main.go`. Все маршруты собирает `internal/api/router.go`.
Домены в `backend/internal/`:
- `auth` — JWT, логин, регистрация, refresh, /me.
- `enterprise` — профиль, банк.реквизиты (история), пользователи/роли, тарифы, биллинг-документы, автосчета (autoinvoice.go), квоты хранилища.
- `hr` — оргструктура (дерево, path), сотрудники, должности, статусы.
- `platform` — контур операторов: bootstrap, вход, управление предприятиями/сотрудниками, product settings, server-config.
- `registry` — проверка реквизитов по Дадата (ЕГРЮЛ по ИНН, справочник БИК ЦБ).
- `audit` — shared-kernel записи журнала операций (`auth.audit_log`).
- `settings` — key-value настройки платформы (`platform.settings`), общий пакет для platform+registry (без цикл.импорта).
- `storage` — файлы (Provider-интерфейс + LocalFS), валидация (PDF, ≤20МБ).
- `pdfgen` — генерация PDF счетов на продление.
- `config`, `database`, `middleware`, `migration` — инфраструктура.

### Паттерн каждого домена
- `routes.go` → SetupXxx(db, jwtSecret, rg), выставляет `RequireDB`, `JWTAuth`, `RequireRole(...)`.
- `service.go` — бизнес-логика; использует `repo.BeginTx`, пишет в аудит (`logAudit(tx, actor, action, ...)`) ВНУТРИ tx.
- `repository.go` — SQL через `db.Pool()`/`tx`; NULL → указатели (`*string`, `*time.Time`).
- `handler.go` (в `platform/registry` — столбец обработчиков) — HTTP, валидация, `c.JSON`.

## 4. Роутинг API (Get: internal/api/router.go + каждая routes.go)
- `/health` — статус + доступность БД (503 если БД нет).
- `/api/auth` (public: check-user, login, register, refresh; protected JWT: me).
- `/api/enterprise` (JWT): profile/settings/departments — все роли; admin-only: PUT profile/settings, bank-details(+history), users, tariff/*, billing/documents* .
- `/api/hr` (JWT): read для admin/hr_specialist/department_head; write (structure, employees/status) — admin+hr.
- `/api/platform` (операторы): bootstrap/login public; protected (token оператора): me, enterprises/:id(+employees,departments), employees/:id, users/:id/password, settings, server-config.
- `/api/audit/logs` (+/export) — только enterprise_admin, фильтры+пагинация+summary.
- `/api/registry` (public, Дадата): status, party?inn=, bank?bic=.
- `/api/setup/database` (GET/POST/test) — hot-reload конфигурации БД.
- `/api/echo-text` — заглушка. Фронт SPA отдаётся через NoRoute → `frontend/dist/index.html`.

## 5. Аутентификация — ДВА изолированных контура (важно!)
1. **Арендаторы** (`middleware.JWTAuth`): claims = user_id/enterprise_id/role/token_type.
   - Пара access+refresh (TokenType "access"/"refresh"), TTL 15м/7д. Требует enterprise_id (иначе 401).
   - Пустой секрет → `DevJWTSecret` (fallback). Роли: `enterprise_admin`, `hr_specialist`, `department_head`.
2. **Операторы платформы** (`platform.TokenService`): TokenType "platform_access", секрет = baseSecret + `::platform` (не совпадает с арендаторским), TTL 8ч, свой middleware `tokens.Auth()`.
   - Токен оператора НЕ пройдёт на `JWT_Auth` (нет enterprise_id) и наоборот — изоляция контуров.

### Логика входа/регистрации (`auth/service.go`)
- Login: bcrypt-сравнение; при неудаче `IncrementFailedAttempts` (блокировка через BlockedUntil), при успехе reset. Выдаёт пару токенов + данные юзера/предприятия.
- Register (в одной транзакции): проверить ИНН уникален + email свободен → создать Enterprise + BankDetails → Subscription(пробный тариф) → Position «Администратор предприятия» → ROOT-подразделение (Code "ROOT") → Employee → User(enterprise_admin) → audit `enterprise_registered` → commit → выдать токены.
- ⚠️ `ValidatePassword` и `ValidateINN` в Register **закомментированы** — не включай их без ТЗ.

## 6. Ключевые домены и их логика

### HR — оргструктура (`hr/service.go`)
- Дерево через `path` (materialized path) + `enterprise_id`. Макс. глубина `MaxDepartmentDepth` (5), триггеры БД + ручные проверки.
- `ResolveScope`: руководитель подразделения видит ТОЛЬКО своё поддерево (PathPrefix); админ/кадровик — всё предприятие.
- MoveDepartment: защита от цикла (newParent не внутри перемещаемого поддерева) и от превышения глубины всего поддерева.
- DeleteDepartment: только пустой узел (нет сотрудников И детей, считая уволенных из-за FK).
- Сотрудники: таб.номер/телефон/email уникальны в рамках предприятия; статусы active/archived/dismissed; **увольнение необратимо** (`ErrAlreadyDismissed`). История смены статуса + audit.

### Enterprise (`enterprise/service.go`)
- Банк.реквизиты: валидация форматов (БИК 9, счёт 20, ИНН, КПП), история изменений (`AddBankHistory`), diff-аудит полей.
- UpdateUser: роль/статус; защита «последний активный администратор» (нельзя заблокировать/понизить → `ErrLastAdmin`). department_head требует department_id.
- Тарифы: active subscription → иначе пробный (fallback-поведение). Квоты хранилища по `MaxStorageMB` тарифа.
- Биллинг-документы: типы (счет/УПД/акт/договор/ДС), автонумерация, совместимость родителя (`isCompatibleParent`), файлы в storage по ключу `<ent>/billing/<doc>.pdf`. Нельзя менять/удалять автосгенерённые или оплаченные.
- `AutoInvoiceService` (`autoinvoice.go`): генерит счета продления за 7 дней до окончания подписки. **Вызов НЕ запущен** в main.go (закомментирован).

### Platform — операторы/админка (`platform/service.go`)
- `Bootstrap` создаёт ПЕРВОГО оператора (superadmin), работает пока `platform.operators` пуста. `Login` — bcrypt, блокировка.
- Пуринг/удаление предприятия или сотрудника (`PurgeEnterprise/PurgeEmployee`) — только superadmin; файлы удаляются `storage.DeleteDir(<ent_id>)` перед удалением записей; журнал пишется ДО удаления.
- Сброс пароля юзера: пароль не попадает в журнал.

### Registry — Дадата (`registry/service.go`)
- Публичные endpoint'ы; токен внешнего сервиса живёт на СЕРВЕРЕ (`platform.settings`: `dadata.token`, `dadata.enabled`). `block_inactive` — отклонять неактивные.
- Кэш в `platform.registry_cache` (схема `v2`, TTL `registry.cache_days`, по умолчанию 7д). IP-лимитер 20/мин.
- 503 = сервис не настроен (не ошибка формы); 404 = не найдено; 429 = rate limit; 502 = неверный токен/квота.

### Settings (`internal/settings/settings.go`)
- `platform.settings`: key, value, category, label, is_secret, value_type, sort_order. Секреты наружу НЕ уходят — только `Hint` (последние 4 симв.) и `IsSet`; `Set` пустым значением секрета = «не менять». Ключи: dadata.*, registry.*, storage.root, billing.supplier.*.

### Storage (`internal/storage`)
- Provider: Save/Open/Delete/Exists/Root/DeleteDir (LocalFS, root `~/BBS-APTCMS/storage`). Валидация: только PDF (магическое `%PDF`) и ≤20МБ (`ValidateFileType/ValidateFileSize` unused в текущих путях enterprise).

### Конфиг (`internal/config`)
- JSON в `~/BBS-APTCMS/config.json` (`configDirName = "BBS-APTCMS"`), автозагрузка дефолтов, миграция старого плоского формата. Секции Database/Server/SMTP/Auth. Умолчания: port 8080, postgres/postgres/bbs-aptcms, JWT 15м/7д.

### Database (`internal/database`)
- `DB` — атомарная обёртка над `*sql.DB` (unsafe.Pointer): `Init`, hot-`Reload` (старый пул = retired, закрывает вызывающий), `Available` (ping 2с), graceful degradation (сервер работает без БД). Deprecated-глобалки: `database.Init/Close/Available/DefaultDB`.

## 7. База данных (PostgreSQL, миграции)
- Схемы (000002): `auth`, `enterprise`, `hr`, `content`, `campaigns`, `analytics` + `platform` (из 000023). UUID PK (`uuid_generate_v4()`), TIMESTAMPTZ.
- Миграции `backend/migrations/000001..000030*.sql`: НЕ менять применённые. Раннер ключуется по ПОЛНОМУ имени файла (схема миграции `schema_migrations`: name unique), сортировка по имени, backfill старых префиксных записей.
- Состав миграций: auth(000003-000004), enterprise+биллинг+тарифы(000005-000006, 000018, 000025-000028), hr(000007-000009, 000030), content(000010-000012), campaigns(000013-000014), analytics(000015-000017, 000029), platform(000022-000024).
- ⚠️ Схемы `content/campaigns/analytics` и их таблицы ЕСТЬ в миграциях, но Go-доменов для них НЕТ (реализованы: auth, enterprise, hr, platform, registry, audit).

## 8. Frontend (React/TS/MUI v9)

### Два контура в `src/App.tsx` (по branch на pathname ДО роутеров)
- `pathname.startsWith('/admin')` → `AdminRouter` (операторская админка, СВОЙ AuthProvider+токен в localStorage, пути `/admin/*`).
- Иначе → `AuthProvider` + `SketchRouter` (кабинет предприятия, `/sketch/*`).
- Не оборачивать SketchRouter в `<Route path="/*">`: внутри абсолютные пути, R6 их запрещает во вложенных.

### SketchRouter (`src/sketch/SketchRouter.tsx`)
- Без user → только `/sketch/login`, всё остальное → redirect на логин. С user → `/sketch/dashboard`, `/structure`, `/employees`(new), `/instructions`, `/tests`, `/campaigns`, `/analytics`, `/notes`, `/journal`, `/billing`, `/pwa`, `/enterprise`; catch-all → dashboard. Порядок: `new` ДО `:id` (иначе "new" станет id).
- Многие экраны = `modulePlaceholders` (не реализованы).

### HTTP (`src/services/api.ts`)
- axios base `/api`; интерцептор добавляет `Authorization: Bearer <access_token>`; на 401 одной попыткой refresh (`POST /auth/refresh`, флаг `_retry`), при неудаче чистит storage и шлёт событие `bbs-aptcms:session-expired`.
- Нормализует ошибки в `ApiError` (читает поля `error`→`message`): get/post/put/del-обёртки.
- `src/sketch/services/registry.ts` — отдельный axios БЕЗ интерцептора авторизации (публичные endpoint'ы, чтобы просроченный токен не разлогинивал). Хуки `useRegistry.ts` с защитой от гонки (requestId) и режимом «не настроен = молча».

### AuthContext (`src/sketch/context/AuthContext.tsx`)
- Флоу: `check-user` → если email существует → `/auth/login`; нет → показать форму регистрации → `/auth/register`. Блокировка: 5 неудач → 15 мин (клиентская). Хранит `sketch_auth_user`/токены в localStorage.
- Роли на фронте: admin/hr/department_head/employee.

### Сервисы кабинета: `src/sketch/services/{enterprise,hr,structure,tariff,billing,journal,config}.ts`; админки: `src/admin/services/platform.ts`. Моки до готовности бэка: `src/sketch/mock/*`.

## 9. Критические нюансы для агентов
- Бэкенд реальный = **Gin + database/sql (pgx driver)** — не «чистый pgx/clean arch» из AI_CONTEXT.md.
- MUI v9 (AGENTS.md): запрещены прямые `textAlign/fontWeight/alignItems/justifyContent/display/color` — только `sx={{...}}`; нативные атрибуты TextField → `slotProps.htmlInput`; Grid → `size={{xs,md}}`; таймеры → `ReturnType<typeof setInterval>`.
- В `auth/service.go` Register валидации пароля/ИНН закомментированы — не «включай» без ТЗ.
- Аудит пишется внутри tx; при ошибке аудита транзакция в откате — Commit не выполнится (код это использует).
- Правила git: коммиты на русском, формат `type(scope): описание`.
- ПДн: не логируй пароли/токены/полные телефоны. Дадата-токен наружу НЕ отдавать.

## 10. Диаграмма контуров
```mermaid
flowchart LR
  subgraph Front
    U1[Кабинет /sketch] --> AUTH[AuthProvider]
    U2[Админка /admin] --> ADMIN[AdminRouter]
  end
  subgraph Back
    R[SetupRouter /api]
    AUTH --- R
    ADMIN --- R
  end
  R --> AUTH1[api/auth JWT]
  R --> E[api/enterprise]
  R --> HR[api/hr]
  R --> PL[api/platform tokens.Auth]
  R --> AD[api/audit admin-only]
  R --> RG[api/registry public Dadata]
  A[settings] -->|-shared| RG
  RG -->|platform.registry_cache| DB[(PostgreSQL)]
  E --> ST[(storage LocalFS)]
  HR --> DB
  E --> DB
  PL --> DB
  DB --- MIG[migration 000001..000030]