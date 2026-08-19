// Package audit — repository слой для домена аудита.
package audit

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// EntryFilter — параметры фильтрации записей журнала.
type EntryFilter struct {
	EnterpriseID string
	FromDate     *time.Time
	ToDate       *time.Time
	UserEmail    *string // поиск по email пользователя (п. 4.2.14: фильтрация по пользователю)
	UserRole     *string
	ActionType   *string
	EntityType   *string
	Result       *string // 'success' | 'rejected'
	SearchTerm   *string
	Sort         string // 'asc' | 'desc' (по умолчанию 'desc')
	Page         int
	Limit        int
}

// Entry — запись журнала аудита для возврата клиенту.
// JSON-имена полей соответствуют контракту фронтенда (snake_case):
// без тегов Go сериализует поля в PascalCase и фронтенд не находит данные.
type Entry struct {
	ID            string    `json:"id"`
	Timestamp     time.Time `json:"timestamp"`
	UserEmail     *string   `json:"user_email"`
	UserName      *string   `json:"user_name"`
	UserRole      *string   `json:"user_role"`
	Action        string    `json:"action"`
	EntityType    *string   `json:"entity_type"`
	EntityID      *string   `json:"entity_id"`
	EntityName    *string   `json:"entity_name"`
	TabNumber     *string   `json:"tab_number"`
	OldValue      *string   `json:"old_value"`
	NewValue      *string   `json:"new_value"`
	Result        string    `json:"result"`
	Reason        *string   `json:"reason"`
	IPAddress     *string   `json:"ip_address"`
	InterfaceType *string   `json:"interface_type"`
}

// Summary — сводные показатели за период для карточек над таблицей (макет А.12).
// Считаются по периоду без учёта остальных фильтров.
type Summary struct {
	Total         int `json:"total"`
	PdOperations  int `json:"pd_operations"`
	Denied        int `json:"denied"`
	ReportExports int `json:"report_exports"`
}

// Repository предоставляет доступ к данным аудита.
type Repository struct {
	db *sql.DB
}

// NewRepository создаёт Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// rejectedCond — SQL-условие операций с результатом «отказано».
// Неуспешные попытки входа и OTP — отказы в доступе (п. 4.6 ТЗ).
const rejectedCond = `(al.action IN ('login_failed','otp_failed') OR al.details->>'result' = 'rejected')`

// Выражения для извлечения значений из details с учётом ключей, которые
// реально пишут сервисы: 'old'/'new'/'name' (а не 'old_value'/'new_value'/'entity_name').
const (
	entityNameExpr = `COALESCE(NULLIF(al.details->>'entity_name', ''), NULLIF(al.details->>'name', ''))`
	oldValueExpr   = `COALESCE(NULLIF(al.details->>'old_value', ''), NULLIF(al.details->>'old', ''))`
	newValueExpr   = `COALESCE(NULLIF(al.details->>'new_value', ''), NULLIF(al.details->>'new', ''))`
	resultExpr     = `CASE WHEN ` + rejectedCond + ` THEN 'rejected' ELSE 'success' END`
)

// fromClause — общая часть FROM для запросов журнала.
// auth.users — email и роль; hr.employees — ФИО (п. 4.2.14: пользователь
// и его ФИО; связь users.employee_id добавлена миграцией 000020).
const fromClause = `
	FROM auth.audit_log al
	LEFT JOIN auth.users u ON al.actor_user_id = u.id
	LEFT JOIN hr.employees e ON u.employee_id = e.id
`

// buildConditions собирает условия WHERE и параметры.
// startIndex — индекс следующего $-параметра ($1 занят enterprise_id).
func buildConditions(f EntryFilter, startIndex int) ([]string, []interface{}, int) {
	conditions := []string{}
	params := []interface{}{}
	idx := startIndex

	if f.FromDate != nil {
		from := time.Date(f.FromDate.Year(), f.FromDate.Month(), f.FromDate.Day(), 0, 0, 0, 0, time.UTC)
		conditions = append(conditions, fmt.Sprintf("al.created_at >= $%d", idx))
		params = append(params, from)
		idx++
	}
	if f.ToDate != nil {
		// Включая весь день до 23:59:59.999
		to := time.Date(f.ToDate.Year(), f.ToDate.Month(), f.ToDate.Day(), 23, 59, 59, 999999999, time.UTC)
		conditions = append(conditions, fmt.Sprintf("al.created_at <= $%d", idx))
		params = append(params, to)
		idx++
	}
	if f.UserEmail != nil && *f.UserEmail != "" {
		conditions = append(conditions, fmt.Sprintf("LOWER(u.email) LIKE $%d", idx))
		params = append(params, "%"+strings.ToLower(strings.TrimSpace(*f.UserEmail))+"%")
		idx++
	}
	if f.UserRole != nil && *f.UserRole != "" {
		conditions = append(conditions, fmt.Sprintf("al.actor_role = $%d", idx))
		params = append(params, *f.UserRole)
		idx++
	}
	if f.ActionType != nil && *f.ActionType != "" {
		conditions = append(conditions, fmt.Sprintf("al.action = $%d", idx))
		params = append(params, *f.ActionType)
		idx++
	}
	if f.EntityType != nil && *f.EntityType != "" {
		conditions = append(conditions, fmt.Sprintf("al.entity_type = $%d", idx))
		params = append(params, *f.EntityType)
		idx++
	}
	if f.Result != nil {
		switch *f.Result {
		case "rejected":
			conditions = append(conditions, rejectedCond)
		case "success":
			conditions = append(conditions, "NOT "+rejectedCond)
		}
	}
	if f.SearchTerm != nil && strings.TrimSpace(*f.SearchTerm) != "" {
		// п. 4.2.14: поиск по наименованию или идентификатору объекта,
		// включая табельный номер сотрудника.
		searchParam := "%" + strings.ToLower(strings.TrimSpace(*f.SearchTerm)) + "%"
		fields := []string{
			"LOWER(COALESCE(u.email, ''))",
			"LOWER(al.action)",
			"LOWER(COALESCE(al.entity_type, ''))",
			"LOWER(" + entityNameExpr + ")",
			"LOWER(" + oldValueExpr + ")",
			"LOWER(" + newValueExpr + ")",
			"LOWER(COALESCE(al.details->>'tab_number', ''))",
			"LOWER(COALESCE(al.entity_id::text, ''))",
		}
		for _, field := range fields {
			conditions = append(conditions, fmt.Sprintf("%s LIKE $%d", field, idx))
			params = append(params, searchParam)
			idx++
		}
	}
	return conditions, params, idx
}

// whereClause формирует хвост WHERE из списка условий.
func whereClause(conditions []string) string {
	if len(conditions) == 0 {
		return ""
	}
	return " AND " + strings.Join(conditions, " AND ")
}

// GetEntries возвращает записи журнала с фильтрацией и пагинацией.
func (r *Repository) GetEntries(ctx context.Context, filter EntryFilter) ([]Entry, int, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 {
		filter.Limit = 20
	}
	offset := (filter.Page - 1) * filter.Limit

	conditions, condParams, nextIdx := buildConditions(filter, 2)

	// Количество записей: те же JOIN и условия, что и в основном запросе.
	// Ранее count-запрос ссылался на несуществующий алиас u2 и считал
	// диапазон дат иначе основного запроса.
	countQuery := "SELECT COUNT(*)" + fromClause +
		" WHERE al.enterprise_id = $1" + whereClause(conditions)
	countParams := append([]interface{}{filter.EnterpriseID}, condParams...)

	var total int
	if err := r.db.QueryRowContext(ctx, countQuery, countParams...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count audit log entries: %w", err)
	}

	// Направление сортировки берём из белого списка: значение приходит от клиента.
	direction := "DESC"
	if strings.EqualFold(filter.Sort, "asc") {
		direction = "ASC"
	}

	mainQuery := `
		SELECT
			al.id,
			al.created_at,
			u.email,
			al.actor_role,
			e.full_name,
			al.action,
			al.entity_type,
			al.entity_id,
			` + entityNameExpr + ` AS entity_name,
			` + oldValueExpr + ` AS old_value,
			` + newValueExpr + ` AS new_value,
			` + resultExpr + ` AS result,
			NULLIF(al.details->>'reason', '') AS reason,
			al.ip_address,
			COALESCE(NULLIF(al.details->>'interface_type', ''), 'web') AS interface_type,
			NULLIF(al.details->>'tab_number', '') AS tab_number
	` + fromClause +
		" WHERE al.enterprise_id = $1" + whereClause(conditions) +
		fmt.Sprintf(" ORDER BY al.created_at %s, al.id %s LIMIT $%d OFFSET $%d",
			direction, direction, nextIdx, nextIdx+1)

	params := append([]interface{}{filter.EnterpriseID}, condParams...)
	params = append(params, filter.Limit, offset)

	rows, err := r.db.QueryContext(ctx, mainQuery, params...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query audit log entries: %w", err)
	}
	defer rows.Close()

	entries := []Entry{}
	for rows.Next() {
		var e Entry
		var userName, entityType, entityName, oldValue, newValue, reason, ipAddress, interfaceType, tabNumber sql.NullString
		var userEmail, userRole, entityID sql.NullString

		if err := rows.Scan(
			&e.ID,
			&e.Timestamp,
			&userEmail,
			&userRole,
			&userName,
			&e.Action,
			&entityType,
			&entityID,
			&entityName,
			&oldValue,
			&newValue,
			&e.Result,
			&reason,
			&ipAddress,
			&interfaceType,
			&tabNumber,
		); err != nil {
			return nil, 0, fmt.Errorf("failed to scan audit log entry: %w", err)
		}

		if userEmail.Valid && userEmail.String != "" {
			e.UserEmail = &userEmail.String
		}
		if userName.Valid && userName.String != "" {
			e.UserName = &userName.String
		}
		if userRole.Valid && userRole.String != "" {
			e.UserRole = &userRole.String
		}
		if entityType.Valid && entityType.String != "" {
			e.EntityType = &entityType.String
		}
		if entityID.Valid && entityID.String != "" {
			e.EntityID = &entityID.String
		}
		if entityName.Valid && entityName.String != "" {
			e.EntityName = &entityName.String
		}
		if oldValue.Valid && oldValue.String != "" {
			e.OldValue = &oldValue.String
		}
		if newValue.Valid && newValue.String != "" {
			e.NewValue = &newValue.String
		}
		if reason.Valid && reason.String != "" {
			e.Reason = &reason.String
		}
		if ipAddress.Valid && ipAddress.String != "" {
			e.IPAddress = &ipAddress.String
		}
		if interfaceType.Valid && interfaceType.String != "" {
			e.InterfaceType = &interfaceType.String
		}
		if tabNumber.Valid && tabNumber.String != "" {
			e.TabNumber = &tabNumber.String
		}

		entries = append(entries, e)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("rows error while scanning audit log: %w", err)
	}

	return entries, total, nil
}

// GetSummary возвращает сводные показатели за период (карточки макета А.12):
// всего записей, операции с ПДн сотрудников, отказы в доступе, выгрузки отчётов.
func (r *Repository) GetSummary(ctx context.Context, enterpriseID string, fromDate, toDate *time.Time) (Summary, error) {
	f := EntryFilter{FromDate: fromDate, ToDate: toDate}
	conditions, condParams, _ := buildConditions(f, 2)

	q := `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE al.entity_type = 'employee'),
			COUNT(*) FILTER (WHERE ` + rejectedCond + `),
			COUNT(*) FILTER (WHERE al.action = 'report_exported')
		FROM auth.audit_log al
		WHERE al.enterprise_id = $1` + whereClause(conditions)

	var s Summary
	err := r.db.QueryRowContext(ctx, q, append([]interface{}{enterpriseID}, condParams...)...).
		Scan(&s.Total, &s.PdOperations, &s.Denied, &s.ReportExports)
	if err != nil {
		return s, fmt.Errorf("failed to build audit summary: %w", err)
	}
	return s, nil
}
