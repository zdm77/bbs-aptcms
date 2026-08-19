// Package registry — проверка организаций по ЕГРЮЛ и банков по справочнику
// БИК Банка России (п. 4.2.12). Внешний источник — dadata.ru.
package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	partyURL = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/findById/party"
	bankURL  = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/findById/bank"
	// Подбор по наименованию: организаций и банков. Итоговые реквизиты
	// берутся из data ответа, поэтому после выбора не нужен findById.
	partySuggestURL = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/suggest/party"
	bankSuggestURL  = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/suggest/bank"
	// Классификатор ОКВЭД2: по коду возвращает наименование вида деятельности.
	// Используется, когда findById/party не отдаёт названия в okveds.
	okved2URL = "https://suggestions.dadata.ru/suggestions/api/4_1/rs/suggest/okved2"
)

// Статусы организации в ЕГРЮЛ.
const (
	StatusActive       = "ACTIVE"
	StatusLiquidating  = "LIQUIDATING"
	StatusLiquidated   = "LIQUIDATED"
	StatusBankrupt     = "BANKRUPT"
	StatusReorganizing = "REORGANIZING"
)

// Party — сведения об организации, приведённые к нашим полям.
type Party struct {
	INN               string `json:"inn"`
	KPP               string `json:"kpp,omitempty"`
	OGRN              string `json:"ogrn,omitempty"`
	Name              string `json:"name"`               // краткое с ОПФ
	FullName          string `json:"fullName,omitempty"` // полное с ОПФ
	LegalAddress      string `json:"legalAddress,omitempty"`
	PostalCode        string `json:"postalCode,omitempty"`
	OKVED             string `json:"okved,omitempty"`
	OKVEDName         string `json:"okvedName,omitempty"`
	ManagementName    string `json:"managementName,omitempty"`
	ManagementPost    string `json:"managementPost,omitempty"`
	Status            string `json:"status"`
	StatusText        string `json:"statusText"`
	IsActive          bool   `json:"isActive"`
	Type              string `json:"type,omitempty"` // LEGAL | INDIVIDUAL
	RegistrationDate  string `json:"registrationDate,omitempty"`
	Timezone          string `json:"timezone,omitempty"`
	AddressUnreliable bool   `json:"addressUnreliable,omitempty"`
}

// Bank — реквизиты банка.
type Bank struct {
	BIC                  string `json:"bic"`
	Name                 string `json:"name"`
	CorrespondentAccount string `json:"correspondentAccount,omitempty"`
	INN                  string `json:"inn,omitempty"`
	KPP                  string `json:"kpp,omitempty"`
	Address              string `json:"address,omitempty"`
	PaymentCity          string `json:"paymentCity,omitempty"`
	Status               string `json:"status"`
	StatusText           string `json:"statusText"`
	IsActive             bool   `json:"isActive"`
}

// client обращается к внешнему сервису.
type client struct {
	http *http.Client
}

func newClient() *client {
	return &client{http: &http.Client{Timeout: 8 * time.Second}}
}

// dadataRequest — тело запроса.
type dadataRequest struct {
	Query      string `json:"query"`
	BranchType string `json:"branch_type,omitempty"`
	Count      int    `json:"count,omitempty"`
}

// call выполняет запрос и разбирает ответ в out.
func (c *client) call(ctx context.Context, url, token string, req dadataRequest, out any) error {
	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("registry marshal: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("registry request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Token "+token)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return fmt.Errorf("registry call: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ErrBadToken
	case http.StatusForbidden:
		// Сервис отвечает 403 и при исчерпании суточного лимита.
		return ErrQuotaOrForbidden
	case http.StatusTooManyRequests:
		return ErrRateLimited
	default:
		return fmt.Errorf("внешний сервис вернул статус %d", resp.StatusCode)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("registry decode: %w", err)
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────
// Разбор ответа по организации
// ─────────────────────────────────────────────────────────────────────────

// partySuggestionData — поля data из ответа findById/party и suggest/party.
type partySuggestionData struct {
	INN  string `json:"inn"`
	KPP  string `json:"kpp"`
	OGRN string `json:"ogrn"`
	Type string `json:"type"`
	Name struct {
		FullWithOPF  string `json:"full_with_opf"`
		ShortWithOPF string `json:"short_with_opf"`
	} `json:"name"`
	OKVED  string `json:"okved"`
	OKVEDs []struct {
		Main bool   `json:"main"`
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"okveds"`
	Management struct {
		Name string `json:"name"`
		Post string `json:"post"`
	} `json:"management"`
	State struct {
		Status           string `json:"status"`
		RegistrationDate int64  `json:"registration_date"`
	} `json:"state"`
	Address struct {
		UnrestrictedValue string          `json:"unrestricted_value"`
		Value             string          `json:"value"`
		Invalidity        json.RawMessage `json:"invalidity"`
		Data              struct {
			PostalCode string `json:"postal_code"`
			Timezone   string `json:"timezone"`
			Source     string `json:"source"`
		} `json:"data"`
	} `json:"address"`
}

type partyResponse struct {
	Suggestions []struct {
		Value string               `json:"value"`
		Data  partySuggestionData `json:"data"`
	} `json:"suggestions"`
}

// PartySuggestion — пункт подбора организации по наименованию.
type PartySuggestion struct {
	Value string `json:"value"` // отображаемый текст подсказки
	Party *Party `json:"party"`
}

// toParty приводит данные контрагента из ответа сервиса к нашим полям.
func (c *client) toParty(d *partySuggestionData) *Party {
	p := &Party{
		INN:            d.INN,
		KPP:            d.KPP,
		OGRN:           d.OGRN,
		Name:           d.Name.ShortWithOPF,
		FullName:       d.Name.FullWithOPF,
		OKVED:          d.OKVED,
		ManagementName: d.Management.Name,
		ManagementPost: d.Management.Post,
		Status:         d.State.Status,
		Type:           d.Type,
		PostalCode:     d.Address.Data.PostalCode,
		Timezone:       d.Address.Data.Timezone,
	}

	// Адрес берём в исходном виде ЕГРЮЛ: он и попадает в договоры и счета.
	// Стандартизованный вариант короче, но отличается от реестра.
	if d.Address.Data.Source != "" {
		p.LegalAddress = d.Address.Data.Source
	} else {
		p.LegalAddress = d.Address.UnrestrictedValue
	}

	if len(d.Address.Invalidity) > 0 && string(d.Address.Invalidity) != "null" {
		p.AddressUnreliable = true
	}

	for _, o := range d.OKVEDs {
		if o.Main {
			p.OKVEDName = o.Name
			if p.OKVED == "" {
				p.OKVED = o.Code
			}
			break
		}
	}

	p.IsActive = p.Status == StatusActive
	p.StatusText = partyStatusText(p.Status)

	if d.State.RegistrationDate > 0 {
		p.RegistrationDate = time.UnixMilli(d.State.RegistrationDate).UTC().Format("2006-01-02")
	}

	return p
}

func (c *client) findParty(ctx context.Context, token, inn string) (*Party, error) {
	var resp partyResponse
	// branch_type=MAIN — нужна головная организация, а не филиалы.
	err := c.call(ctx, partyURL, token, dadataRequest{Query: inn, BranchType: "MAIN", Count: 1}, &resp)
	if err != nil {
		return nil, err
	}
	if len(resp.Suggestions) == 0 {
		return nil, nil
	}
	return c.toParty(&resp.Suggestions[0].Data), nil
}

// suggestParty подбирает организации по наименованию. branch_type=MAIN
// исключает филиалы, чтобы в форму попадали только головные юридические лица.
func (c *client) suggestParty(ctx context.Context, token, query string) ([]PartySuggestion, error) {
	var resp partyResponse
	if err := c.call(ctx, partySuggestURL, token, dadataRequest{Query: query, BranchType: "MAIN", Count: 8}, &resp); err != nil {
		return nil, err
	}
	out := make([]PartySuggestion, 0, len(resp.Suggestions))
	for _, s := range resp.Suggestions {
		out = append(out, PartySuggestion{Value: s.Value, Party: c.toParty(&s.Data)})
	}
	return out, nil
}

func partyStatusText(status string) string {
	switch status {
	case StatusActive:
		return "действующая"
	case StatusLiquidating:
		return "в процессе ликвидации"
	case StatusLiquidated:
		return "ликвидирована"
	case StatusBankrupt:
		return "в процедуре банкротства"
	case StatusReorganizing:
		return "в процессе реорганизации"
	default:
		return "статус не определён"
	}
}

// ─────────────────────────────────────────────────────────────────────────
// Разбор ответа по банку
// ─────────────────────────────────────────────────────────────────────────

// bankSuggestionData — поля data из ответа findById/bank и suggest/bank.
type bankSuggestionData struct {
	BIC                  string `json:"bic"`
	INN                  string `json:"inn"`
	KPP                  string `json:"kpp"`
	CorrespondentAccount string `json:"correspondent_account"`
	PaymentCity          string `json:"payment_city"`
	Name                 struct {
		Payment string `json:"payment"`
		Short   string `json:"short"`
	} `json:"name"`
	State struct {
		Status string `json:"status"`
	} `json:"state"`
	Address struct {
		UnrestrictedValue string `json:"unrestricted_value"`
	} `json:"address"`
}

type bankResponse struct {
	Suggestions []struct {
		Value string             `json:"value"`
		Data  bankSuggestionData `json:"data"`
	} `json:"suggestions"`
}

// BankSuggestion — пункт подбора банка по наименованию.
type BankSuggestion struct {
	Value string `json:"value"` // отображаемый текст подсказки
	Bank  *Bank  `json:"bank"`
}

// toBank приводит данные банка из ответа сервиса к нашим полям.
func (c *client) toBank(d *bankSuggestionData) *Bank {
	name := d.Name.Payment
	if name == "" {
		name = d.Name.Short
	}

	b := &Bank{
		BIC:                  d.BIC,
		Name:                 name,
		CorrespondentAccount: d.CorrespondentAccount,
		INN:                  d.INN,
		KPP:                  d.KPP,
		Address:              d.Address.UnrestrictedValue,
		PaymentCity:          d.PaymentCity,
		Status:               d.State.Status,
	}
	b.IsActive = b.Status == StatusActive
	b.StatusText = bankStatusText(b.Status)
	return b
}

func (c *client) findBank(ctx context.Context, token, bic string) (*Bank, error) {
	var resp bankResponse
	if err := c.call(ctx, bankURL, token, dadataRequest{Query: bic, Count: 1}, &resp); err != nil {
		return nil, err
	}
	if len(resp.Suggestions) == 0 {
		return nil, nil
	}
	return c.toBank(&resp.Suggestions[0].Data), nil
}

// suggestBank подбирает банки по наименованию.
func (c *client) suggestBank(ctx context.Context, token, query string) ([]BankSuggestion, error) {
	var resp bankResponse
	if err := c.call(ctx, bankSuggestURL, token, dadataRequest{Query: query, Count: 8}, &resp); err != nil {
		return nil, err
	}
	out := make([]BankSuggestion, 0, len(resp.Suggestions))
	for _, s := range resp.Suggestions {
		out = append(out, BankSuggestion{Value: s.Value, Bank: c.toBank(&s.Data)})
	}
	return out, nil
}

func bankStatusText(status string) string {
	switch status {
	case StatusActive:
		return "действующий"
	case StatusLiquidating:
		return "в процессе ликвидации"
	case StatusLiquidated:
		return "лицензия отозвана"
	default:
		return "статус не определён"
	}
}

// ─────────────────────────────────────────────────────────────────────────
// Справочник ОКВЭД2: название вида деятельности по коду
// ─────────────────────────────────────────────────────────────────────────

type okved2Response struct {
	Suggestions []struct {
		Value string `json:"value"`
		Data  struct {
			Code string `json:"code"`
		} `json:"data"`
	} `json:"suggestions"`
}

// findOKVEDName возвращает наименование вида деятельности по коду ОКВЭД2
// либо пустую строку, если справочник не нашёл совпадений.
func (c *client) findOKVEDName(ctx context.Context, token, code string) (string, error) {
	var resp okved2Response
	if err := c.call(ctx, okved2URL, token, dadataRequest{Query: code, Count: 1}, &resp); err != nil {
		return "", err
	}
	if len(resp.Suggestions) == 0 {
		return "", nil
	}
	return resp.Suggestions[0].Value, nil
}
