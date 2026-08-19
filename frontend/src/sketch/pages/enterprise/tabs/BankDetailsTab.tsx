import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  Divider,
  Grid,
  InputAdornment,
  Paper,
  TextField,
  Typography,
} from '@mui/material'
import { CheckCircleOutlined, ErrorOutlined } from '@mui/icons-material'
import ChangeHistoryTimeline from '../components/ChangeHistoryTimeline'
import {
  errorMessage,
  fetchBankDetails,
  fetchBankHistory,
  saveBankDetails,
} from '@/sketch/services/enterprise'
import { useBankLookup, useBankSuggestions, useRegistryStatus } from '@/sketch/hooks/useRegistry'
import { SuggestAutocomplete, type Suggestion } from '@/sketch/components/RegistryAutocomplete'
import type { BankInfo } from '@/sketch/services/registry'
import type { BankDetails, BankHistoryEntry } from '../types'

/**
 * Вкладка «Банковские реквизиты» по макету А.7.
 * Поля получателя исключены — получатель (поставщик) настраивается в суперадминке.
 * Автоподстановка наименования банка и корр. счёта — по справочнику БИК ЦБ.
 */

/** Четыре банковских поля, которые редактирует администратор предприятия. */
const EMPTY = {
  bik: '',
  bankName: '',
  correspondentAccount: '',
  checkingAccount: '',
}

type Form = typeof EMPTY

interface Props {
  readOnly?: boolean
}

/** Проверки повторяют ограничения схемы БД, чтобы не ждать ответа сервера. */
function validate(form: Form): { field: keyof Form; text: string }[] {
  const e: { field: keyof Form; text: string }[] = []
  if (!/^\d{9}$/.test(form.bik)) e.push({ field: 'bik', text: '9 цифр' })
  if (!form.bankName.trim()) e.push({ field: 'bankName', text: 'Обязательное поле' })
  if (!/^\d{20}$/.test(form.correspondentAccount))
    e.push({ field: 'correspondentAccount', text: '20 цифр' })
  if (!/^\d{20}$/.test(form.checkingAccount))
    e.push({ field: 'checkingAccount', text: '20 цифр' })
  return e
}

function BankDetailsTab({ readOnly = false }: Props) {
  const { enabled: registryEnabled } = useRegistryStatus()
  const bank = useBankLookup(registryEnabled)
  const bankSuggest = useBankSuggestions(registryEnabled)

  const [loading, setLoading] = useState(true)
  const [saved, setSaved] = useState<Form>(EMPTY)
  const [form, setForm] = useState<Form>(EMPTY)
  const [history, setHistory] = useState<BankHistoryEntry[]>([])
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState(false)
  const [isSaving, setIsSaving] = useState(false)
  const [touched, setTouched] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [details, hist] = await Promise.all([fetchBankDetails(), fetchBankHistory()])
      const next: Form = details
        ? {
            bik: details.bik,
            bankName: details.bankName,
            correspondentAccount: details.correspondentAccount,
            checkingAccount: details.checkingAccount,
          }
        : { ...EMPTY }
      setSaved(next)
      setForm(next)
      setHistory(hist)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить реквизиты'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const errors = useMemo(() => validate(form), [form])
  const errorMap = useMemo(
    () => Object.fromEntries(errors.map((e) => [e.field, e.text])) as Partial<Record<keyof Form, string>>,
    [errors],
  )
  const isDirty = useMemo(
    () => JSON.stringify(form) !== JSON.stringify(saved),
    [form, saved],
  )
  const verified = !!bank.checked && !!bank.data?.isActive

  const handleChange = (field: keyof Form, value: string) => {
    setForm((prev) => ({ ...prev, [field]: value }))
    setSuccess(false)
  }

  /** Проверка банка по БИК: подставляет название и корсчёт. */
  const checkBank = async (bic: string) => {
    const info = await bank.check(bic)
    if (!info) return
    setForm((prev) => ({
      ...prev,
      bankName: info.name || prev.bankName,
      correspondentAccount: info.correspondentAccount || prev.correspondentAccount,
    }))
  }

  /** Выбор банка из подсказок по наименованию: заполняет БИК и корсчёт. */
  const chooseBank = (item: Suggestion<BankInfo>) => {
    const b = item.data
    setForm((prev) => ({
      ...prev,
      bankName: b.name || item.value || prev.bankName,
      bik: b.bic || prev.bik,
      correspondentAccount: b.correspondentAccount || prev.correspondentAccount,
    }))
    setSuccess(false)
    bank.reset()
    bankSuggest.reset()
  }

  const handleSave = async () => {
    setTouched(true)
    if (errors.length > 0) return
    setIsSaving(true)
    setError(null)
    try {
      const payload: BankDetails = {
        bik: form.bik,
        bankName: form.bankName,
        correspondentAccount: form.correspondentAccount,
        checkingAccount: form.checkingAccount,
      }
      const result = await saveBankDetails(payload)
      setSaved({
        bik: result.bik,
        bankName: result.bankName,
        correspondentAccount: result.correspondentAccount,
        checkingAccount: result.checkingAccount,
      })
      setForm(savedAfter(result))
      setHistory(await fetchBankHistory())
      setSuccess(true)
      setTouched(false)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось сохранить реквизиты'))
    } finally {
      setIsSaving(false)
    }
  }

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
        <CircularProgress />
      </Box>
    )
  }

  const err = (f: keyof Form) => (touched ? errorMap[f] : undefined)

  /** Значок статуса проверки в конце поля. */
  const adornment = (ok: boolean | undefined) => {
    if (!registryEnabled) return undefined
    return ok === undefined ? undefined : (
      <InputAdornment position="end">
        {ok ? (
          <CheckCircleOutlined fontSize="small" color="success" />
        ) : (
          <ErrorOutlined fontSize="small" color="warning" />
        )}
      </InputAdornment>
    )
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
      <Box>
        <Typography variant="h6">Реквизиты для выставления счетов</Typography>
        <Typography variant="body2" color="text.secondary">
          Используются для автоматического формирования счетов на оплату (см. п. 4.2.1, 4.2.11)
        </Typography>
      </Box>

      {!saved.bik && (
        <Alert severity="info">
          Реквизиты ещё не заполнены. На пробном тарифе это допустимо — они потребуются
          при переходе на платный тарифный план.
        </Alert>
      )}

      {registryEnabled ? (
        <Alert severity="info">
          Банк проверяется по справочнику БИК Банка России. Наименование банка и
          корреспондентский счёт заполняются автоматически, но остаются доступными для правки.
        </Alert>
      ) : (
        <Alert severity="warning">
          Автоматическая проверка по справочнику БИК (п. 4.2.12) не подключена — поля
          заполняются вручную, проверяется только формат.
        </Alert>
      )}

      {bank.error && <Alert severity="warning">{bank.error}</Alert>}
      {error && <Alert severity="error">{error}</Alert>}
      {success && <Alert severity="success">Реквизиты сохранены</Alert>}

      {bank.data && !bank.data.isActive && (
        <Alert severity="error">
          Банк «{bank.data.name}»: {bank.data.statusText}. Проверьте БИК — счета в этот
          банк выставить не получится.
        </Alert>
      )}

      <Grid container spacing={2}>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            fullWidth
            required
            label="БИК"
            value={form.bik}
            onChange={(e) => {
              const v = e.target.value.replace(/\D/g, '').slice(0, 9)
              handleChange('bik', v)
              if (v.length < 9) bank.reset()
            }}
            onBlur={() => void checkBank(form.bik)}
            size="small"
            disabled={readOnly}
            error={!!err('bik')}
            helperText={err('bik') ?? (bank.data ? bank.data.statusText : '9 цифр')}
            slotProps={{
              input: { endAdornment: adornment(bank.checked ? bank.data?.isActive : undefined) },
            }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <SuggestAutocomplete<BankInfo>
            label="Наименование банка"
            required
            disabled={readOnly}
            value={form.bankName}
            loading={bankSuggest.loading}
            options={bankSuggest.options}
            subtitle={(it) => `БИК ${it.data.bic || '—'}`}
            onChange={(v) => {
              handleChange('bankName', v)
              bankSuggest.search(v)
            }}
            onSelect={chooseBank}
            error={err('bankName')}
            helperText={
              err('bankName') ??
              (registryEnabled
                ? 'Начните вводить название — БИК и корр. счёт заполнятся автоматически'
                : 'Заполняется автоматически по БИК')
            }
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            fullWidth
            required
            label="Корреспондентский счёт"
            value={form.correspondentAccount}
            onChange={(e) =>
              handleChange('correspondentAccount', e.target.value.replace(/\D/g, '').slice(0, 20))
            }
            size="small"
            disabled={readOnly}
            error={!!err('correspondentAccount')}
            helperText={err('correspondentAccount') ?? 'Заполняется автоматически по БИК'}
            slotProps={{
              input: {
                endAdornment: bank.checked ? (
                  <InputAdornment position="end">
                    <Chip label="автозаполнено" size="small" variant="outlined" sx={{ height: 20, fontSize: '0.65rem' }} />
                  </InputAdornment>
                ) : undefined,
              },
            }}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            fullWidth
            required
            label="Расчётный счёт"
            value={form.checkingAccount}
            onChange={(e) =>
              handleChange('checkingAccount', e.target.value.replace(/\D/g, '').slice(0, 20))
            }
            size="small"
            disabled={readOnly}
            error={!!err('checkingAccount')}
            helperText={err('checkingAccount') ?? '20 цифр · проверяется контрольным разрядом относительно БИК'}
          />
        </Grid>
      </Grid>

      {registryEnabled && verified && (
        <Paper
          variant="outlined"
          sx={{
            display: 'flex',
            alignItems: 'center',
            gap: 1.5,
            p: 1.5,
            bgcolor: '#f0f7f2',
            borderColor: '#bfe0c8',
            color: '#3c7a4b',
          }}
        >
          <CheckCircleOutlined color="success" />
          <Typography variant="body2">Все реквизиты успешно проверены и подтверждены</Typography>
        </Paper>
      )}

      <Divider />

      {!readOnly && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 2 }}>
          <Button
            onClick={() => {
              setForm(saved)
              setTouched(false)
              setError(null)
              bank.reset()
            }}
            disabled={!isDirty || isSaving}
          >
            Отменить
          </Button>
          <Button
            variant="contained"
            onClick={handleSave}
            disabled={isSaving || !isDirty}
            startIcon={isSaving ? <CircularProgress size={20} color="inherit" /> : null}
          >
            СОХРАНИТЬ ИЗМЕНЕНИЯ
          </Button>
        </Box>
      )}

      <ChangeHistoryTimeline history={history} />
    </Box>
  )
}

// вспомогательная функция для сохранённого состояния после ответа сервера
function savedAfter(result: BankDetails): Form {
  return {
    bik: result.bik,
    bankName: result.bankName,
    correspondentAccount: result.correspondentAccount,
    checkingAccount: result.checkingAccount,
  }
}

export default BankDetailsTab