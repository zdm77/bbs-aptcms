package enterprise

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func (s *Service) currentPair(ctx context.Context, enterpriseID string) (*Subscription, *Tariff, *Enterprise, error) {
	ent, err := s.repo.GetByID(ctx, enterpriseID)
	if err != nil {
		return nil, nil, nil, err
	}
	if ent == nil {
		return nil, nil, nil, ErrNotFound
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	defer tx.Rollback()

	sub, err := s.repo.GetActiveSubscription(ctx, tx, enterpriseID)
	if err != nil {
		return nil, nil, nil, err
	}

	if sub != nil {
		t, err := s.repo.GetTariffByID(ctx, tx, sub.TariffID)
		if err != nil {
			return nil, nil, nil, err
		}
		if t == nil {
			return nil, nil, nil, fmt.Errorf("тариф подписки не найден")
		}
		return sub, t, ent, nil
	}

	trial, err := s.repo.GetTrialTariff(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	if trial == nil {
		return nil, nil, nil, fmt.Errorf("пробный тариф не найден")
	}
	return nil, trial, ent, nil
}

func snapMonths(sub *Subscription) int {
	days := sub.EndsAt.Sub(sub.StartedAt).Hours() / 24
	m := int(math.Round(days / 30.44))
	for _, c := range []int{1, 3, 12} {
		if m <= c {
			return c
		}
	}
	return 12
}

func (s *Service) GetTariffCurrent(ctx context.Context, enterpriseID string) (*TariffCurrentResponse, error) {
	sub, tariff, ent, err := s.currentPair(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}

	resp := &TariffCurrentResponse{
		TariffID: tariff.ID, TariffName: tariff.Name, IsTrial: tariff.IsTrial,
		PriceRub: tariff.PriceRub, AutoRenew: ent.AutoRenew, TrialEndsAt: ent.TrialEndsAt,
	}
	if sub != nil {
		resp.StartedAt = &sub.StartedAt
		resp.EndsAt = &sub.EndsAt
		resp.AutoRenew = sub.AutoRenew
		resp.PeriodMonths = snapMonths(sub)
		if sub.AutoRenew {
			resp.NextChargeAt = &sub.EndsAt
		}
	} else {
		resp.PeriodMonths = tariff.PeriodMonths
	}
	return resp, nil
}

func (s *Service) GetTariffUsage(ctx context.Context, enterpriseID string) (*TariffUsageResponse, error) {
	_, tariff, _, err := s.currentPair(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}

	resp := &TariffUsageResponse{
		MaxEmployees: tariff.MaxEmployees, MaxStorageMB: tariff.MaxStorageMB,
		MaxCampaignsPerMonth: tariff.MaxCampaignsPerMonth, MaxAIGenerations: tariff.MaxAIGenerations,
	}
	resp.EmployeesUsed, _ = s.repo.CountActiveEmployees(ctx, enterpriseID)
	resp.CampaignsThisMonth, _ = s.repo.CountCampaignsThisMonth(ctx, enterpriseID)
	resp.AIGenerationsThisMonth, _ = s.repo.CountAIGenerationsThisMonth(ctx, enterpriseID)

	tx, _ := s.repo.BeginTx(ctx)
	if tx != nil {
		defer tx.Rollback()
		resp.StorageUsedBytes, _ = s.repo.StorageUsage(ctx, tx, enterpriseID)
	}
	return resp, nil
}

func (s *Service) ListTariffPlans(ctx context.Context, enterpriseID string) (*TariffPlansResponse, error) {
	tariffs, err := s.repo.ListActivePaidTariffs(ctx)
	if err != nil {
		return nil, err
	}

	_, current, _, _ := s.currentPair(ctx, enterpriseID)
	currentID := ""
	if current != nil {
		currentID = current.ID
	}

	items := make([]TariffPlanItem, 0, len(tariffs))
	for _, t := range tariffs {
		items = append(items, TariffPlanItem{
			ID: t.ID, Name: t.Name, PriceRub: t.PriceRub,
			MaxEmployees: t.MaxEmployees, MaxStorageMB: t.MaxStorageMB,
			MaxCampaignsPerMonth: t.MaxCampaignsPerMonth, MaxAIGenerations: t.MaxAIGenerations,
			IsCurrent: t.ID == currentID,
		})
	}
	return &TariffPlansResponse{Plans: items, Discounts: PeriodDiscounts}, nil
}

func checkLimits(t *Tariff, emp int, bytes int64, camp, ai int) []TariffLimitExceedance {
	items := []TariffLimitExceedance{}
	storageMB := int(bytes / (1024 * 1024))
	if t.MaxEmployees < TariffUnlimited && emp > t.MaxEmployees {
		items = append(items, TariffLimitExceedance{Metric: "employees", Used: fmt.Sprintf("%d", emp), Limit: fmt.Sprintf("%d", t.MaxEmployees)})
	}
	if t.MaxStorageMB < TariffUnlimited && storageMB > t.MaxStorageMB {
		items = append(items, TariffLimitExceedance{Metric: "storage", Used: fmt.Sprintf("%d МБ", storageMB), Limit: fmt.Sprintf("%d МБ", t.MaxStorageMB)})
	}
	if t.MaxCampaignsPerMonth < TariffUnlimited && camp > t.MaxCampaignsPerMonth {
		items = append(items, TariffLimitExceedance{Metric: "campaigns", Used: fmt.Sprintf("%d", camp), Limit: fmt.Sprintf("%d", t.MaxCampaignsPerMonth)})
	}
	if t.MaxAIGenerations < TariffUnlimited && ai > t.MaxAIGenerations {
		items = append(items, TariffLimitExceedance{Metric: "ai", Used: fmt.Sprintf("%d", ai), Limit: fmt.Sprintf("%d", t.MaxAIGenerations)})
	}
	return items
}

func (s *Service) ChangeTariff(ctx context.Context, enterpriseID string, req ChangeTariffRequest, actor ActorContext) (*ChangeTariffResponse, error) {
	if _, ok := PeriodDiscounts[req.PeriodMonths]; !ok {
		return nil, fmt.Errorf("недопустимый период оплаты")
	}

	sub, oldTariff, _, err := s.currentPair(ctx, enterpriseID)
	if err != nil {
		return nil, err
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	newTariff, err := s.repo.GetTariffByID(ctx, tx, req.TariffID)
	if err != nil {
		return nil, err
	}
	if newTariff == nil {
		return nil, ErrNotFound
	}
	if newTariff.IsTrial || !newTariff.IsActive {
		return nil, fmt.Errorf("выбранный тариф недоступен")
	}

	emp, _ := s.repo.CountActiveEmployees(ctx, enterpriseID)
	camp, _ := s.repo.CountCampaignsThisMonth(ctx, enterpriseID)
	ai, _ := s.repo.CountAIGenerationsThisMonth(ctx, enterpriseID)
	bytes, _ := s.repo.StorageUsage(ctx, tx, enterpriseID)

	if exceeded := checkLimits(newTariff, emp, bytes, camp, ai); len(exceeded) > 0 {
		return nil, &LimitsExceededError{Items: exceeded}
	}

	now := time.Now()
	ends := now.AddDate(0, req.PeriodMonths, 0)
	price := math.Round(newTariff.PriceRub*float64(req.PeriodMonths)*(1-PeriodDiscounts[req.PeriodMonths]/100)*100) / 100

	var invoice *ChangeTariffInvoice
	if oldTariff.IsTrial {
		// Переход с пробного тарифа на платный: выставляем счёт на полную стоимость нового периода.
		doc := &BillingDocument{
			ID: uuid.New().String(), EnterpriseID: enterpriseID, DocType: DocTypeInvoice,
			DocNumber: s.generateAutoNumber(ctx, DocTypeInvoice, enterpriseID), IssuedAt: now,
			AmountRub: FloatDecimal{Decimal: decimal.NewFromFloat(price)}, PaymentStatus: "unpaid",
			Comment: fmt.Sprintf("Оплата тарифа «%s» за %d мес.", newTariff.Name, req.PeriodMonths), IsAutoGenerated: true,
		}
		if err := s.repo.CreateBillingDocument(ctx, tx, doc); err == nil {
			invoice = &ChangeTariffInvoice{ID: doc.ID, Number: doc.DocNumber, Amount: price}
		}
	} else if sub != nil && newTariff.PriceRub > oldTariff.PriceRub {
		remaining := sub.EndsAt.Sub(now)
		if remaining > 0 {
			daysLeft := remaining.Hours() / 24
			amount := math.Round((newTariff.PriceRub-oldTariff.PriceRub)*daysLeft/30*100) / 100
			if amount > 0 {
				doc := &BillingDocument{
					ID: uuid.New().String(), EnterpriseID: enterpriseID, DocType: DocTypeInvoice,
					DocNumber: s.generateAutoNumber(ctx, DocTypeInvoice, enterpriseID), IssuedAt: now,
					AmountRub: FloatDecimal{Decimal: decimal.NewFromFloat(amount)}, PaymentStatus: "unpaid",
					Comment: fmt.Sprintf("Доплата за повышение тарифа «%s»", newTariff.Name), IsAutoGenerated: true,
				}
				if err := s.repo.CreateBillingDocument(ctx, tx, doc); err == nil {
					invoice = &ChangeTariffInvoice{ID: doc.ID, Number: doc.DocNumber, Amount: amount}
				}
			}
		}
	}

	if sub != nil {
		endOld := now
		if !endOld.After(sub.StartedAt) {
			endOld = sub.StartedAt.Add(time.Minute)
		}
		s.repo.EndSubscription(ctx, tx, sub.ID, endOld)
	}

	newSub := &Subscription{ID: uuid.New().String(), EnterpriseID: enterpriseID, TariffID: newTariff.ID, StartedAt: now, EndsAt: ends, AutoRenew: req.AutoRenew}
	if err := s.repo.CreateSubscription(ctx, tx, newSub); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateEnterpriseBilling(ctx, tx, enterpriseID, ends, req.AutoRenew); err != nil {
		return nil, err
	}

	s.logAudit(ctx, tx, enterpriseID, actor, ActionTariffChanged, "subscription", newSub.ID, map[string]any{"old": oldTariff.ID, "new": newTariff.ID, "price": price})

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &ChangeTariffResponse{EndsAt: ends, PriceRub: price, Invoice: invoice}, nil
}

func (s *Service) SetAutoRenew(ctx context.Context, enterpriseID string, autoRenew bool, actor ActorContext) error {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := s.repo.UpdateEnterpriseAutoRenew(ctx, tx, enterpriseID, autoRenew); err != nil {
		return err
	}

	sub, _ := s.repo.GetActiveSubscription(ctx, tx, enterpriseID)
	if sub != nil {
		s.repo.UpdateSubscriptionAutoRenew(ctx, tx, sub.ID, autoRenew)
	}

	s.logAudit(ctx, tx, enterpriseID, actor, ActionAutoRenewChanged, "enterprise", enterpriseID, map[string]any{"autoRenew": autoRenew})
	return tx.Commit()
}
