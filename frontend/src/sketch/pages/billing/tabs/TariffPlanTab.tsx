import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Checkbox,
  Chip,
  CircularProgress,
  Divider,
  FormControlLabel,
  Grid,
  LinearProgress,
  Paper,
  Radio,
  Snackbar,
  Switch,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from '@mui/material';
import CardMembershipIcon from '@mui/icons-material/CardMembership';
import RefreshIcon from '@mui/icons-material/Refresh';
import WarningAmberIcon from '@mui/icons-material/WarningAmber';
import { calculateUsagePercent, formatUsageText, isLimitUnavailable } from '../utils';
import { PERIOD_LABELS, formatRub, type BillingPeriodMonths } from '../types';
import {
  billingErrorMessage,
  changeTariff,
  fmtDate,
  formatStorageMb,
  loadBillingSummary,
  periodPrice,
  setAutoRenew,
  type BillingSummary,
  type ChangeTariffInvoice,
  type TariffPlan,
} from '../billingData';

interface TariffPlanTabProps {
  onOpenDocuments?: () => void;
}

interface UsageBarProps {
  label: string;
  text: string;
  percent: number;
  unavailable?: boolean;
}

const UsageBar: React.FC<UsageBarProps> = ({ label, text, percent, unavailable }) => {
  const over90 = !unavailable && percent >= 90;
  const barColor = unavailable
    ? 'grey.400'
    : over90
      ? 'error.main'
      : percent >= 70
        ? 'warning.main'
        : 'primary.main';

  return (
    <Box sx={{ mb: 2.5 }}>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 0.75 }}>
        <Typography variant="body2">{label}</Typography>
        <Typography variant="body2" sx={{ fontWeight: 700, color: unavailable ? 'text.disabled' : 'text.primary' }}>
          {text}
        </Typography>
      </Box>
      <LinearProgress
        variant="determinate"
        value={percent}
        sx={{
          height: 8,
          borderRadius: 4,
          backgroundColor: 'grey.200',
          '& .MuiLinearProgress-bar': { backgroundColor: barColor, borderRadius: 4 },
        }}
      />
      {over90 && (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 0.5, mt: 0.5 }}>
          <WarningAmberIcon sx={{ fontSize: 14, color: 'error.main' }} />
          <Typography variant="caption" sx={{ color: 'error.main' }}>
            &gt; 90% лимита — предупреждение о превышении тарифа
          </Typography>
        </Box>
      )}
    </Box>
  );
};

const LimitRow: React.FC<{ label: string; value: string }> = ({ label, value }) => (
  <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 1, py: 0.5 }}>
    <Typography variant="body2" sx={{ color: 'text.secondary' }}>{label}</Typography>
    <Typography variant="body2" sx={{ fontWeight: 600 }}>{value}</Typography>
  </Box>
);

const fmtLimit = (v: number | null, unit?: string, prefix?: string): string => {
  if (v === null) return 'Без лимита';
  const p = prefix ? `${prefix} ` : '';
  return unit ? `${p}${v} ${unit}` : `${p}${v}`;
};

interface ChangeResult {
  planName: string;
  endsAt: string;
  invoice: ChangeTariffInvoice | null;
}

const PERIODS: BillingPeriodMonths[] = [1, 3, 12];

const TariffPlanTab: React.FC<TariffPlanTabProps> = ({ onOpenDocuments }) => {
  const [data, setData] = useState<BillingSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [period, setPeriod] = useState<BillingPeriodMonths>(1);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [keepAutoRenew, setKeepAutoRenew] = useState(false);
  const [changeBusy, setChangeBusy] = useState(false);
  const [changeError, setChangeError] = useState<string | null>(null);
  const [changeResult, setChangeResult] = useState<ChangeResult | null>(null);
  const [autoRenewBusy, setAutoRenewBusy] = useState(false);
  const [snack, setSnack] = useState<string | null>(null);
  const changeSectionRef = useRef<HTMLDivElement | null>(null);

  const reload = useCallback(async () => {
    setLoadError(null);
    try {
      const summary = await loadBillingSummary();
      setData(summary);
      setKeepAutoRenew(summary.current.autoRenew);
    } catch (err) {
      setLoadError(billingErrorMessage(err, 'Не удалось загрузить данные тарифа.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  if (loading) {
    return (
      <Box sx={{ py: 8, display: 'flex', justifyContent: 'center' }}>
        <CircularProgress />
      </Box>
    );
  }

  if (!data) {
    return (
      <Alert
        severity="error"
        action={
          <Button color="inherit" size="small" onClick={() => { setLoading(true); void reload(); }}>
            Повторить
          </Button>
        }
      >
        {loadError ?? 'Не удалось загрузить данные тарифа.'}
      </Alert>
    );
  }

  const current = data.current;
  const usage = data.usage;
  const selectedPlan = data.plans.find((p) => p.id === selectedId) ?? null;

  /**
   * Клиентская блокировка планов, лимиты которых уже превышены.
   * Зеркалирует проверки бэкенда (checkLimits); при расхождении
   * источник истины — сервер (вернёт HTTP 409 с описанием).
   */
  const blockReason = (plan: TariffPlan): string | null => {
    if (plan.maxEmployees !== null && usage.employeesUsed > plan.maxEmployees) {
      return `Текущее использование (${usage.employeesUsed} сотрудников) превышает лимит этого тарифа — смена тарифа недоступна`;
    }
    if (plan.maxStorageMb !== null && usage.storageUsedMb > plan.maxStorageMb) {
      return `Текущий объём хранилища (${formatStorageMb(usage.storageUsedMb)}) превышает лимит этого тарифа — смена тарифа недоступна`;
    }
    if (plan.maxCampaignsPerMonth !== null && usage.campaignsUsed > plan.maxCampaignsPerMonth) {
      return `Рассылок за текущий месяц (${usage.campaignsUsed}) больше лимита этого тарифа — смена тарифа недоступна`;
    }
    if (plan.maxAiGenerations !== null && usage.aiUsed > plan.maxAiGenerations) {
      return `ИИ-генераций за текущий месяц (${usage.aiUsed}) больше лимита этого тарифа — смена тарифа недоступна`;
    }
    return null;
  };

  const scrollToChange = () => {
    changeSectionRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  const handleAutoRenew = async (checked: boolean) => {
    const prev = current.autoRenew;
    setData({ ...data, current: { ...current, autoRenew: checked } });
    setAutoRenewBusy(true);
    try {
      await setAutoRenew(checked);
      setSnack(`Автопродление ${checked ? 'включено' : 'отключено'}.`);
    } catch (err) {
      setData((d) => (d ? { ...d, current: { ...d.current, autoRenew: prev } } : d));
      setSnack(billingErrorMessage(err, 'Не удалось изменить автопродление.'));
    } finally {
      setAutoRenewBusy(false);
    }
  };

  const handleConfirmChange = async () => {
    if (!selectedPlan) return;
    setChangeBusy(true);
    setChangeError(null);
    setChangeResult(null);
    try {
      const res = await changeTariff({
        tariffId: selectedPlan.id,
        periodMonths: period,
        autoRenew: keepAutoRenew,
      });
      setChangeResult({ planName: selectedPlan.name, endsAt: res.endsAt, invoice: res.invoice });
      setSelectedId(null);
      await reload();
    } catch (err) {
      setChangeError(billingErrorMessage(err, 'Не удалось сменить тариф. Попробуйте позже.'));
    } finally {
      setChangeBusy(false);
    }
  };

  const aiUnavailable = isLimitUnavailable(usage.maxAiGenerations ?? 0);

  return (
    <Box>
      {/* ============ ТЕКУЩИЙ ТАРИФ ============ */}
      <Typography variant="overline" sx={{ color: 'text.secondary' }}>Текущий тариф</Typography>
      <Paper sx={{ p: 3, mb: 3 }}>
        <Box
          sx={{
            display: 'flex',
            flexDirection: { xs: 'column', md: 'row' },
            justifyContent: 'space-between',
            alignItems: { md: 'center' },
            gap: 2,
          }}
        >
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
            <Box
              sx={{
                width: 48,
                height: 48,
                borderRadius: 2,
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                backgroundColor: current.isTrial ? 'info.main' : 'primary.main',
                color: '#fff',
              }}
            >
              <CardMembershipIcon />
            </Box>
            <Box>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                <Typography variant="h6" sx={{ fontWeight: 700 }}>{current.name}</Typography>
                <Chip label="Активен" color="success" size="small" />
                {current.isTrial && <Chip label="Пробный" color="info" size="small" />}
              </Box>
              <Typography variant="body2" sx={{ color: 'text.secondary' }}>
                <Box component="span" sx={{ fontWeight: 700, color: 'text.primary' }}>
                  {current.priceRub.toLocaleString('ru-RU')} ₽ / месяц
                </Box>
                {current.isTrial
                  ? ` · Пробный период до ${fmtDate(current.trialEndsAt)}`
                  : current.paidUntil
                    ? ` · Оплачено по: ${fmtDate(current.paidUntil)}`
                    : ''}
              </Typography>
            </Box>
          </Box>
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button variant="outlined" startIcon={<RefreshIcon />} onClick={onOpenDocuments}>
              Счета и документы
            </Button>
            <Button variant="contained" onClick={scrollToChange}>
              Сменить тариф
            </Button>
          </Box>
        </Box>
        <Divider sx={{ my: 2 }} />
        {current.isTrial ? (
          <FormControlLabel
            control={<Switch checked={false} disabled />}
            label="Автопродление станет доступно после перехода на платный тариф"
          />
        ) : (
          <FormControlLabel
            control={
              <Switch
                checked={current.autoRenew}
                disabled={autoRenewBusy}
                onChange={(e) => void handleAutoRenew(e.target.checked)}
              />
            }
            label={`Автопродление ${current.autoRenew ? 'включено' : 'отключено'}${
              current.autoRenew && current.nextChargeAt
                ? ` — следующее списание ${fmtDate(current.nextChargeAt)}`
                : ''
            }`}
          />
        )}
      </Paper>

      {/* ============ ИСПОЛЬЗОВАНИЕ ЛИМИТОВ ============ */}
      <Typography variant="overline" sx={{ color: 'text.secondary' }}>Использование лимитов</Typography>
      <Paper sx={{ p: 3, mb: 3 }}>
        <Typography variant="body2" sx={{ color: 'text.secondary', mb: 2 }}>
          Текущий расход относительно лимитов тарифа «{current.name}»
        </Typography>

        <UsageBar
          label="Сотрудники"
          text={usage.maxEmployees === null
            ? `${usage.employeesUsed} (без лимита)`
            : formatUsageText(usage.employeesUsed, usage.maxEmployees)}
          percent={calculateUsagePercent(usage.employeesUsed, usage.maxEmployees ?? 0)}
          unavailable={usage.maxEmployees === null ? false : isLimitUnavailable(usage.maxEmployees)}
        />
        <UsageBar
          label="Файловое хранилище"
          text={usage.maxStorageMb === null
            ? `${formatStorageMb(usage.storageUsedMb)} (без лимита)`
            : `${formatStorageMb(usage.storageUsedMb)} из ${formatStorageMb(usage.maxStorageMb)}`}
          percent={calculateUsagePercent(usage.storageUsedMb, usage.maxStorageMb ?? 0)}
          unavailable={usage.maxStorageMb === null ? false : isLimitUnavailable(usage.maxStorageMb)}
        />
        <UsageBar
          label="Рассылки в этом месяце"
          text={usage.maxCampaignsPerMonth === null
            ? `${usage.campaignsUsed} (без лимита)`
            : formatUsageText(usage.campaignsUsed, usage.maxCampaignsPerMonth)}
          percent={calculateUsagePercent(usage.campaignsUsed, usage.maxCampaignsPerMonth ?? 0)}
          unavailable={usage.maxCampaignsPerMonth === null ? false : isLimitUnavailable(usage.maxCampaignsPerMonth)}
        />
        <UsageBar
          label="ИИ-генерации в этом месяце"
          text={aiUnavailable
            ? 'Недоступно на текущем тарифе'
            : formatUsageText(usage.aiUsed, usage.maxAiGenerations ?? 0)}
          percent={calculateUsagePercent(usage.aiUsed, usage.maxAiGenerations ?? 0)}
          unavailable={aiUnavailable}
        />
      </Paper>

      {/* ============ СМЕНА ТАРИФНОГО ПЛАНА ============ */}
      <div ref={changeSectionRef}>
        <Typography variant="overline" sx={{ color: 'text.secondary' }}>Смена тарифного плана</Typography>
      </div>
      <Typography variant="body2" sx={{ color: 'text.secondary', mb: 2 }}>
        Изменение вступает в силу немедленно после подтверждения. При переходе с пробного тарифа
        счёт на оплату выставляется в реестре документов; при повышении платного тарифа доплата
        рассчитывается пропорционально остатку оплаченного периода.
      </Typography>

      <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, flexWrap: 'wrap', mb: 2 }}>
        <Typography variant="body2" sx={{ color: 'text.secondary' }}>Период оплаты:</Typography>
        <ToggleButtonGroup
          size="small"
          exclusive
          value={period}
          onChange={(_, v) => { if (v !== null) setPeriod(v as BillingPeriodMonths); }}
        >
          {PERIODS.map((p) => (
            <ToggleButton key={p} value={p}>
              {PERIOD_LABELS[p]}{data.discounts[p] ? ` −${data.discounts[p]}%` : ''}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
      </Box>

      <Grid container spacing={2}>
        {data.plans.map((plan) => {
          const reason = blockReason(plan);
          const isBlocked = reason !== null;
          const isSelected = selectedId === plan.id;

          return (
            <Grid size={{ xs: 12, md: 4 }} key={plan.id}>
              <Paper
                sx={{
                  p: 2.5,
                  height: '100%',
                  display: 'flex',
                  flexDirection: 'column',
                  border: '2px solid',
                  borderColor: isSelected ? 'primary.main' : 'divider',
                  transition: 'border-color .15s',
                }}
              >
                <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <Typography variant="h6" sx={{ fontWeight: 700 }}>{plan.name}</Typography>
                  <Radio
                    checked={isSelected}
                    disabled={plan.isCurrent || isBlocked}
                    onChange={() => { setSelectedId(plan.id); setChangeResult(null); }}
                  />
                </Box>
                <Typography variant="body2" sx={{ color: 'text.secondary', mb: 1.5 }}>
                  <Box component="span" sx={{ fontWeight: 700, color: 'text.primary', fontSize: 16 }}>
                    {plan.priceRub.toLocaleString('ru-RU')} ₽ / месяц
                  </Box>
                </Typography>

                <LimitRow label="Лимит сотрудников" value={fmtLimit(plan.maxEmployees, undefined, 'до')} />
                <LimitRow label="Файловое хранилище" value={plan.maxStorageMb === null ? 'Без лимита' : formatStorageMb(plan.maxStorageMb)} />
                <LimitRow label="Рассылок в месяц" value={fmtLimit(plan.maxCampaignsPerMonth)} />
                <LimitRow label="ИИ-генераций в месяц" value={fmtLimit(plan.maxAiGenerations)} />

                <Box sx={{ mt: 'auto', pt: 2 }}>
                  {plan.isCurrent && (
                    <Button fullWidth disabled variant="outlined">
                      Это ваш текущий тариф
                    </Button>
                  )}
                  {!plan.isCurrent && isBlocked && (
                    <>
                      <Alert severity="error" icon={<WarningAmberIcon fontSize="small" />} sx={{ mb: 1, '& .MuiAlert-message': { fontSize: 12 } }}>
                        {reason}
                      </Alert>
                      <Button fullWidth disabled variant="outlined">
                        Недоступен
                      </Button>
                    </>
                  )}
                  {!plan.isCurrent && !isBlocked && (
                    <Button
                      fullWidth
                      variant={isSelected ? 'contained' : 'outlined'}
                      onClick={() => { setSelectedId(plan.id); setChangeResult(null); }}
                    >
                      {isSelected ? 'Выбрано ✓' : 'Выбрать этот план →'}
                    </Button>
                  )}
                </Box>
              </Paper>
            </Grid>
          );
        })}
      </Grid>

      <Box sx={{ mt: 2.5, display: 'flex', flexDirection: 'column', gap: 2 }}>
        <FormControlLabel
          control={<Checkbox checked={keepAutoRenew} onChange={(e) => setKeepAutoRenew(e.target.checked)} />}
          label="Сохранить автопродление после смены тарифа"
        />
        {changeError && (
          <Alert severity="error" onClose={() => setChangeError(null)}>
            {changeError}
          </Alert>
        )}
        {changeResult && (
          <Alert
            severity="success"
            action={
              onOpenDocuments ? (
                <Button color="inherit" size="small" onClick={onOpenDocuments}>
                  Открыть реестр документов
                </Button>
              ) : undefined
            }
          >
            Тариф «{changeResult.planName}» подключён по {fmtDate(changeResult.endsAt)}.
            {changeResult.invoice &&
              ` Счёт ${changeResult.invoice.number} на ${formatRub(changeResult.invoice.amount)} сформирован в реестре документов.`}
          </Alert>
        )}
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
          <Button onClick={() => { setSelectedId(null); setChangeError(null); }}>Отменить</Button>
          <Button
            variant="contained"
            disabled={!selectedPlan || changeBusy}
            onClick={() => void handleConfirmChange()}
            startIcon={changeBusy ? <CircularProgress size={16} /> : undefined}
          >
            {selectedPlan
              ? `Подтвердить смену тарифа → ${selectedPlan.name} (${formatRub(periodPrice(selectedPlan.priceRub, period, data.discounts))})`
              : 'Подтвердить смену тарифа'}
          </Button>
        </Box>
      </Box>

      <Snackbar
        open={!!snack}
        message={snack ?? undefined}
        autoHideDuration={4000}
        onClose={() => setSnack(null)}
      />
    </Box>
  );
};

export default TariffPlanTab;
