// Package draft — ознакомительная песочница «Попробовать».
//
// Пользователь со статусом draft привязан к единому системному sandbox-тенанту
// (см. миграцию 000035), поэтому enterprise_id у него непустой и скоупинг не
// ломается. Его правки хранятся в изолированном user-scoped JSONB-сторедже
// (auth.user_draft_workspace), а НЕ в реальных domain-таблицах — это позволяет
// не создавать предприятия на каждого нового пользователя и не загрязнять
// общий sandbox-тенант. Демо-контент отдаётся read-only из Go-констант.
package draft

import (
	"encoding/json"
)

// Payload — соглашение о структуре JSONB-черновика пользователя.
// Фронтенд формирует его, а метод Materialize переносит подразделения и
// сотрудников в реальное предприятие при привязке.
type Payload struct {
	Version     int               `json:"version"`
	Departments []DraftDepartment `json:"departments"`
	Employees   []DraftEmployee   `json:"employees"`
}

// DraftDepartment — подразделение в черновике.
type DraftDepartment struct {
	Key       string `json:"key"`       // стабильный ключ, генерируется на клиенте
	Name      string `json:"name"`      // наименование
	Code      string `json:"code"`      // код (опционально)
	Type      string `json:"type"`      // dept_type: department/section/workshop/...
	ParentKey string `json:"parentKey"` // ключ родителя; пусто = верхний уровень
}

// DraftEmployee — карточка сотрудника в черновике.
type DraftEmployee struct {
	Key           string `json:"key"`
	FullName      string `json:"fullName"`
	TabNumber     string `json:"tabNumber"`
	DepartmentKey string `json:"departmentKey"`
	PositionName  string `json:"positionName"`
	Phone         string `json:"phone"`
	Email         string `json:"email"`
	HireDate      string `json:"hireDate"` // YYYY-MM-DD
}

// Workspace — содержимое user_draft_workspace.
type Workspace struct {
	UserID            string
	Data              []byte // raw JSONB
	AIGenerationsUsed int
}

// ParsePayload разбирает raw JSONB в структуру черновика.
func ParsePayload(data []byte) (*Payload, error) {
	if len(data) == 0 || string(data) == "null" || string(data) == "{}" {
		return &Payload{}, nil
	}
	var p Payload
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if p.Departments == nil {
		p.Departments = []DraftDepartment{}
	}
	if p.Employees == nil {
		p.Employees = []DraftEmployee{}
	}
	return &p, nil
}
