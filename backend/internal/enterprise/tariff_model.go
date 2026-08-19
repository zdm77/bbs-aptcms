package enterprise

import "time"

const (
	ActionTariffChanged    = "tariff_changed"
	ActionAutoRenewChanged = "auto_renew_changed"
	TariffUnlimited        = 2147483647
)

var PeriodDiscounts = map[int]float64{1: 0, 3: 15, 12: 25}

type TariffCurrentResponse struct {
	TariffID     string     `json:"tariffId"`
	TariffName   string     `json:"tariffName"`
	IsTrial      bool       `json:"isTrial"`
	PriceRub     float64    `json:"priceRub"`
	PeriodMonths int        `json:"periodMonths"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	EndsAt       *time.Time `json:"endsAt,omitempty"`
	AutoRenew    bool       `json:"autoRenew"`
	TrialEndsAt  *time.Time `json:"trialEndsAt,omitempty"`
	NextChargeAt *time.Time `json:"nextChargeAt,omitempty"`
}

type TariffUsageResponse struct {
	EmployeesUsed          int   `json:"employeesUsed"`
	StorageUsedBytes       int64 `json:"storageUsedBytes"`
	CampaignsThisMonth     int   `json:"campaignsThisMonth"`
	AIGenerationsThisMonth int   `json:"aiGenerationsThisMonth"`
	MaxEmployees           int   `json:"maxEmployees"`
	MaxStorageMB           int   `json:"maxStorageMb"`
	MaxCampaignsPerMonth   int   `json:"maxCampaignsPerMonth"`
	MaxAIGenerations       int   `json:"maxAiGenerations"`
}

type TariffPlanItem struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	PriceRub             float64 `json:"priceRub"`
	MaxEmployees         int     `json:"maxEmployees"`
	MaxStorageMB         int     `json:"maxStorageMb"`
	MaxCampaignsPerMonth int     `json:"maxCampaignsPerMonth"`
	MaxAIGenerations     int     `json:"maxAiGenerations"`
	IsCurrent            bool    `json:"isCurrent"`
}

type TariffPlansResponse struct {
	Plans     []TariffPlanItem `json:"plans"`
	Discounts map[int]float64  `json:"discounts"`
}

type ChangeTariffRequest struct {
	TariffID     string `json:"tariffId" binding:"required"`
	PeriodMonths int    `json:"periodMonths" binding:"required"`
	AutoRenew    bool   `json:"autoRenew"`
}

type ChangeTariffInvoice struct {
	ID     string  `json:"id"`
	Number string  `json:"number"`
	Amount float64 `json:"amount"`
}

type ChangeTariffResponse struct {
	EndsAt   time.Time            `json:"endsAt"`
	PriceRub float64              `json:"priceRub"`
	Invoice  *ChangeTariffInvoice `json:"invoice,omitempty"`
}

type TariffLimitExceedance struct {
	Metric string `json:"metric"`
	Used   string `json:"used"`
	Limit  string `json:"limit"`
}

type LimitsExceededError struct {
	Items []TariffLimitExceedance
}

func (e *LimitsExceededError) Error() string {
	return "понижение тарифа недоступно: текущее использование превышает лимиты выбранного плана"
}
