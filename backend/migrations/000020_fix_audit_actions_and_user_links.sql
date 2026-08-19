-- Исправление расхождений между кодом и схемой БД.
-- Пункты ТЗ: 4.2.1 (профиль, пользователи и роли), 4.2.13 (журнал операций)
--
-- ВАЖНО: переименуйте файл на следующий свободный номер ПОСЛЕ миграций,
-- создающих hr.employees и hr.positions — здесь есть FK на hr.employees.
--
-- ВАЖНО: ALTER TYPE ... ADD VALUE требует PostgreSQL >= 12, так как весь
-- файл выполняется одним Exec (неявная транзакция). Новые значения ENUM
-- в этом же файле НЕ используются — это обязательное условие.

-- ============================================================
-- 1. Недостающие значения auth.audit_action_type
-- ============================================================
-- Сервис регистрации пишет 'enterprise_registered', которого нет в ENUM,
-- из-за чего INSERT в auth.audit_log падает и вся транзакция регистрации
-- предприятия откатывается.

ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'enterprise_registered';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'enterprise_profile_updated';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'enterprise_settings_updated';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'enterprise_logo_updated';
ALTER TYPE auth.audit_action_type ADD VALUE IF NOT EXISTS 'bank_details_created';

-- ============================================================
-- 2. Связь учётной записи с карточкой сотрудника
-- ============================================================
-- В auth.users нет поля с ФИО (и не должно быть — это ПДн, они живут
-- в hr.employees). Список «Пользователи и роли» показывает ФИО, поэтому
-- нужна явная связь. Для приглашённых пользователей карточки ещё нет —
-- поле nullable, в UI показывается email.

ALTER TABLE auth.users ADD COLUMN IF NOT EXISTS employee_id UUID;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_employee'
    ) THEN
        ALTER TABLE auth.users
            ADD CONSTRAINT fk_users_employee
            FOREIGN KEY (employee_id) REFERENCES hr.employees(id);
    END IF;
END $$;

-- Одна карточка сотрудника — не более одной учётной записи.
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_employee
    ON auth.users(employee_id) WHERE employee_id IS NOT NULL;

COMMENT ON COLUMN auth.users.employee_id IS
    'Карточка сотрудника (ФИО, телефон). NULL для приглашённых, у кого карточка ещё не заведена.';

-- ============================================================
-- 3. Отложенные внешние ключи
-- ============================================================
-- В 000003 и 000004 FK помечены как «добавится после создания таблиц»,
-- но добавлены так и не были — целостность не гарантируется.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_enterprise') THEN
        ALTER TABLE auth.users
            ADD CONSTRAINT fk_users_enterprise
            FOREIGN KEY (enterprise_id) REFERENCES enterprise.enterprises(id);
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_users_department') THEN
        ALTER TABLE auth.users
            ADD CONSTRAINT fk_users_department
            FOREIGN KEY (department_id) REFERENCES hr.departments(id);
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_otp_enterprise') THEN
        ALTER TABLE auth.otp_codes
            ADD CONSTRAINT fk_otp_enterprise
            FOREIGN KEY (enterprise_id) REFERENCES enterprise.enterprises(id);
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_departments_head_user') THEN
        ALTER TABLE hr.departments
            ADD CONSTRAINT fk_departments_head_user
            FOREIGN KEY (head_user_id) REFERENCES auth.users(id);
    END IF;
END $$;
