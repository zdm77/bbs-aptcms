-- analytics: Эскалации руководителю подразделения при массовом игнорировании
-- Пункты ТЗ: 4.2.8 (параметры эскалации, порог, адресаты, периодичность, история изменений)

-- ============================================================
-- Параметры эскалации (на уровне предприятия)
-- ============================================================

CREATE TABLE analytics.escalation_settings (
    enterprise_id           UUID PRIMARY KEY REFERENCES enterprise.enterprises(id),
    threshold_pct           SMALLINT NOT NULL DEFAULT 30,       -- Доля игнорирующих, % (10–100)
    ignore_days             SMALLINT NOT NULL DEFAULT 3,        -- Дней для признания игнорирования (1–14)
    recipient_head          BOOLEAN NOT NULL DEFAULT TRUE,      -- Руководитель подразделения
    recipient_campaign_author BOOLEAN NOT NULL DEFAULT TRUE,    -- Кадровик-автор рассылки
    recipient_admin         BOOLEAN NOT NULL DEFAULT TRUE,      -- Администратор предприятия
    extra_email             VARCHAR(255),                       -- Доп. получатель по email
    check_time              TIME NOT NULL DEFAULT '09:00:00',   -- Ежедневное время проверки
    updated_by              UUID NOT NULL,                      -- auth.users.id (только enterprise_admin)
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_escalation_threshold CHECK (threshold_pct BETWEEN 10 AND 100),
    CONSTRAINT chk_escalation_ignore_days CHECK (ignore_days BETWEEN 1 AND 14)
);

COMMENT ON TABLE analytics.escalation_settings IS 'Параметры эскалации на уровне предприятия. Изменяет только администратор (п. 4.2.8).';
COMMENT ON COLUMN analytics.escalation_settings.threshold_pct IS 'Доля сотрудников подразделения, не открывших ссылку. По умолчанию 30% (п. 4.2.8).';
COMMENT ON COLUMN analytics.escalation_settings.ignore_days IS 'Число дней с момента назначения для признания игнорирования. По умолчанию 3 дня (п. 4.2.8).';
COMMENT ON COLUMN analytics.escalation_settings.check_time IS 'Ежедневное время проверки порога. Повторная эскалация по одной кампании ≤1 раза в сутки (п. 4.2.8).';

-- ============================================================
-- История изменений параметров эскалации
-- ============================================================

CREATE TABLE analytics.escalation_settings_history (
    id              BIGSERIAL PRIMARY KEY,
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    changed_by      UUID NOT NULL,                    -- auth.users.id
    field_name      VARCHAR(50) NOT NULL,
    old_value       TEXT,
    new_value       TEXT,
    changed_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_esc_settings_history_ent ON analytics.escalation_settings_history(enterprise_id, changed_at DESC);

COMMENT ON TABLE analytics.escalation_settings_history IS 'История изменений параметров эскалации. Каждое изменение фиксируется с указанием прежнего значения (п. 4.2.8, 4.2.13).';

-- ============================================================
-- Лог отправленных эскалаций
-- ============================================================

CREATE TABLE analytics.escalation_log (
    id              UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    enterprise_id   UUID NOT NULL REFERENCES enterprise.enterprises(id),
    campaign_id     UUID NOT NULL REFERENCES campaigns.campaigns(id),
    department_id   UUID NOT NULL REFERENCES hr.departments(id),
    total_assigned  INT NOT NULL,                     -- Всего назначено в подразделении
    total_ignoring  INT NOT NULL,                     -- Не открыли ссылку
    ignore_pct      NUMERIC(5,2) NOT NULL,            -- Процент игнорирующих
    threshold_pct   SMALLINT NOT NULL,                -- Порог на момент отправки
    sent_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    recipients      JSONB NOT NULL DEFAULT '[]',      -- [{role, user_id/email, channel}]

    CONSTRAINT chk_escalation_log_pct CHECK (ignore_pct >= 0 AND ignore_pct <= 100)
);

CREATE INDEX idx_esc_log_enterprise ON analytics.escalation_log(enterprise_id, sent_at DESC);
CREATE INDEX idx_esc_log_campaign ON analytics.escalation_log(campaign_id, sent_at DESC);
CREATE INDEX idx_esc_log_department ON analytics.escalation_log(department_id, sent_at DESC);

COMMENT ON TABLE analytics.escalation_log IS 'Лог отправленных эскалаций. Одна запись = одна эскалация по одному подразделению в одной кампании (п. 4.2.8).';
COMMENT ON COLUMN analytics.escalation_log.recipients IS 'JSONB-массив получателей: [{"role":"department_head","user_id":"...","channel":"email"}, ...]';
COMMENT ON COLUMN analytics.escalation_log.threshold_pct IS 'Порог на момент отправки. Фиксируется для аудита, даже если настройки позже изменены.';