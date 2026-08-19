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
import { CheckCircleOutlined, ErrorOutlined, SavedSearchOutlined } from '@mui/icons-material'
import { useAdminAuth } from '../context/AdminAuthContext'
import { adminError, fetchSettings, saveSettings } from '../services/platform'
import { useRegistryStatus, useBankLookup, usePartyLookup, useBankSuggestions, usePartySuggestions } from '@/sketch/hooks/useRegistry'
import { SuggestAutocomplete, type Suggestion } from '@/sketch/components/RegistryAutocomplete'
import type { BankInfo, PartyInfo } from '@/sketch/services/registry'

/**
 * Настройки биллинга/поставщика (категория `billing`), красивая форма с
 * автоподстановкой по справочнику БИК ЦБ и ЕГРЮЛ (п. 4.2.12), как в
 * реквизитах предприятия. Сохраняются через универсальный сервис настроек.
 */

interface Form {
  name: string
  inn: string
  kpp: string
  vat: string
  bankName: string
  bic: string
  account: string
  corrAccount: string
}

const KEY = {
  name: 'billing.supplier.name',
  inn: 'billing.supplier.inn',
  kpp: 'billing.supplier.kpp',
  vat: 'billing.supplier.vat',
  bankName: 'billing.supplier.bank_name',
  bic: 'billing.supplier.bik',
  account: 'billing.supplier.account',
  corrAccount: 'billing.supplier.corr_account',
} as const

const EMPTY: Form = {
  name: '',
  inn: '',
  kpp: '',
  vat: '',
  bankName: '',
  bic: '',
  account: '',
  corrAccount: '',
}

/** Проверки повторяют ожидаемые форматы реквизитов РФ. */
function validate(f: Form): Partial<Record<keyof Form, string>> {
  const e: Partial<Record<keyof Form, string>> = {}
  if (!f.name.trim()) e.name = 'Обязательное поле'
  if (!/^\d{10}$|^\d{12}$/.test(f.inn)) e.inn = '10 или 12 цифр'
  if (f.kpp && !/^\d{9}$/.test(f.kpp)) e.kpp = '9 цифр или пусто'
  if (!/^\d{9}$/.test(f.bic)) e.bic = '9 цифр'
  if (!f.bankName.trim()) e.bankName = 'Обязательное поле'
  if (!/^\d{20}$/.test(f.account)) e.account = '20 цифр'
  if (!/^\d{20}$/.test(f.corrAccount)) e.corrAccount = '20 цифр'
  return e
}

function BillingSettingsPanel() {
  const { operator } = useAdminAuth()
  const canEdit = operator?.role !== 'readonly'
  // Автоматическая проверка реквизитов по ЕГРЮЛ и справочнику БИК ЦБ.
  const { enabled: registryEnabled } = useRegistryStatus()
  const bank = useBankLookup(registryEnabled)
  const party = usePartyLookup(registryEnabled)
  const bankSuggest = useBankSuggestions(registryEnabled)
  const partySuggest = usePartySuggestions(registryEnabled)

  const [loading, setLoading] = useState(true)
  const [saved, setSaved] = useState<Form>(EMPTY)
  const [form, setForm] = useState<Form>(EMPTY)
  const [touched, setTouched] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const items = await fetchSettings('billing')
      const get = (key: string) => items.find((i) => i.key === key)?.value ?? ''
      const next: Form = {
        name: get(KEY.name),
        inn: get(KEY.inn),
        kpp: get(KEY.kpp),
        vat: get(KEY.vat),
        bankName: get(KEY.bankName),
        bic: get(KEY.bic),
        account: get(KEY.account),
        corrAccount: get(KEY.corrAccount),
      }
      setForm(next)
      setSaved(next)
      setTouched(false)
    } catch (err) {
      setError(adminError(err, 'Не удалось загрузить настройки биллинга'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const errors = useMemo(() => validate(form), [form])
  const isDirty = useMemo(() => JSON.stringify(form) !== JSON.stringify(saved), [form, saved])
  const hasErrors = Object.keys(errors).length > 0

  const handleChange = (field: keyof Form, value: string) => {
    setForm((prev) => ({ ...prev, [field]: value }))
    setNotice(null)
  }

  /** По ИНН автоподставляем наименование организации и КПП. */
  const checkParty = async () => {
    const info = await party.check(form.inn)
    if (!info) return
    setForm((prev) => ({
      ...prev,
      name: prev.name ? prev.name : info.name || '',
      kpp: prev.kpp ? prev.kpp : info.kpp || '',
    }))
  }

  /** По БИК автоподставляем наименование банка и корр. счёт. */
  const checkBank = async () => {
    const info = await bank.check(form.bic)
    if (!info) return
    setForm((prev) => ({
      ...prev,
      bankName: prev.bankName ? prev.bankName : info.name || '',
      corrAccount: prev.corrAccount ? prev.corrAccount : info.correspondentAccount || '',
    }))
  }

  /** Выбор организации из подсказок по наименованию. */
  const chooseParty = (item: Suggestion<PartyInfo>) => {
    const p = item.data
    setForm((prev) => ({
      ...prev,
      name: p.name || item.value || prev.name,
      inn: p.inn || prev.inn,
      kpp: p.kpp || prev.kpp,
    }))
    setNotice(null)
    party.reset()
    partySuggest.reset()
  }

  /** Выбор банка из подсказок по наименованию. */
  const chooseBank = (item: Suggestion<BankInfo>) => {
    const b = item.data
    setForm((prev) => ({
      ...prev,
      bankName: b.name || item.value || prev.bankName,
      bic: b.bic || prev.bic,
      corrAccount: b.correspondentAccount || prev.corrAccount,
    }))
    setNotice(null)
    bank.reset()
    bankSuggest.reset()
  }

  const handleSave = async () => {
    setTouched(true)
    if (hasErrors) return
    setSaving(true)
    setError(null)
    try {
      const updated = await saveSettings('billing', {
        [KEY.name]: form.name,
        [KEY.inn]: form.inn,
        [KEY.kpp]: form.kpp,
        [KEY.vat]: form.vat,
        [KEY.bankName]: form.bankName,
        [KEY.bic]: form.bic,
        [KEY.account]: form.account,
        [KEY.corrAccount]: form.corrAccount,
      })
      const get = (key: string) => updated.find((i) => i.key === key)?.value ?? ''
      const next: Form = {
        name: get(KEY.name),
        inn: get(KEY.inn),
        kpp: get(KEY.kpp),
        vat: get(KEY.vat),
        bankName: get(KEY.bankName),
        bic: get(KEY.bic),
        account: get(KEY.account),
        corrAccount: get(KEY.corrAccount),
      }
      setForm(next)
      setSaved(next)
      setTouched(false)
      setNotice('Настройки сохранены')
    } catch (err) {
      setError(adminError(err, 'Не удалось сохранить настройки'))
    } finally {
      setSaving(false)
    }
  }

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
        <CircularProgress />
      </Box>
    )
  }

  const err = (f: keyof Form) => (touched ? errors[f] : undefined)

  /** Значок проверки (загрузка / ок / предупреждение) для поля. */
  const adornment = (loading: boolean, ok: boolean | undefined) => {
    if (!registryEnabled) return undefined
    if (loading) {
      return (
        <InputAdornment position="end">
          <CircularProgress size={16} />
        </InputAdornment>
      )
    }
    if (ok === undefined) return undefined
    return (
      <InputAdornment position="end">
        {ok ? (
          <CheckCircleOutlined fontSize="small" color="success" />
        ) : (
          <ErrorOutlined fontSize="small" color="warning" />
        )}
      </InputAdornment>
    )
  }

  /** Ярлык «автозаполнено» по результату проверки. */
  const autoChip = (checked: boolean) =>
    checked ? (
      <InputAdornment position="end">
        <Chip label="автозаполнено" size="small" variant="outlined" sx={{ height: 20, fontSize: '0.65rem' }} />
      </InputAdornment>
    ) : undefined

  return (
    <Paper variant="outlined" sx={{ p: 3, maxWidth: 860 }}>
      <Box>
        <Typography variant="h6">Биллинг — реквизиты поставщика</Typography>
        <Typography variant="body2" color="text.secondary">
          Эти реквизиты (вашей компании) подставляются в счета, которые система
          автоматически формирует на продление тарифа.
        </Typography>
      </Box>

      {registryEnabled ? (
        <Alert severity="info" sx={{ mt: 2 }}>
          Реквизиты проверяются по справочнику БИК Банка России и ЕГРЮЛ. Наименование
          организации/банка, КПП и корреспондентский счёт заполняются автоматически и
          остаются доступными для правки.
        </Alert>
      ) : (
        <Alert severity="warning" sx={{ mt: 2 }}>
          Автоматическая проверка по справочнику БИК и ЕГРЮЛ (п. 4.2.12) не подключена —
          реквизиты заполняются вручную, проверяется только формат.
        </Alert>
      )}

      {party.error && <Alert severity="warning" sx={{ mt: 1 }}>{party.error}</Alert>}
      {bank.error && <Alert severity="warning" sx={{ mt: 1 }}>{bank.error}</Alert>}
      {error && <Alert severity="error" sx={{ mt: 1 }} onClose={() => setError(null)}>{error}</Alert>}
      {notice && <Alert severity="success" sx={{ mt: 1 }} onClose={() => setNotice(null)}>{notice}</Alert>}

      <Box sx={{ mt: 3 }}>
        <Typography variant="subtitle2">Организация-поставщик</Typography>
        <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 2 }}>
          Юридическое лицо, от имени которого выставляется счёт.
        </Typography>

        <Grid container spacing={2}>
          <Grid size={{ xs: 12 }}>
            <SuggestAutocomplete<PartyInfo>
              label="Наименование организации"
              required
              disabled={!canEdit}
              value={form.name}
              loading={partySuggest.loading}
              options={partySuggest.options}
              subtitle={(it) =>
                [it.data.inn, it.data.statusText].filter(Boolean).join(' · ') || '...'
              }
              onChange={(v) => {
                handleChange('name', v)
                partySuggest.search(v)
              }}
              onSelect={chooseParty}
              error={err('name')}
              helperText={
                err('name') ??
                (registryEnabled
                  ? 'ИЛИ введите ИНН — наименование подставится из ЕГРЮЛ'
                  : 'Подставляется из ЕГРЮЛ при вводе ИНН')
              }
            />
          </Grid>
          <Grid size={{ xs: 12, sm: 4 }}>
            <TextField
              fullWidth
              required
              label="ИНН"
              value={form.inn}
              onChange={(e) => {
                const v = e.target.value.replace(/\D/g, '').slice(0, 12)
                handleChange('inn', v)
                if (v.length < 10) party.reset()
              }}
              onBlur={() => void checkParty()}
              size="small"
              disabled={!canEdit}
              error={!!err('inn')}
              helperText={err('inn') ?? '10 или 12 цифр'}
              slotProps={{
                input: {
                  endAdornment: adornment(party.loading, party.checked ? party.data?.isActive : undefined),
                },
              }}
            />
          </Grid>
          <Grid size={{ xs: 12, sm: 4 }}>
            <TextField
              fullWidth
              label="КПП"
              value={form.kpp}
              onChange={(e) => handleChange('kpp', e.target.value.replace(/\D/g, '').slice(0, 9))}
              size="small"
              disabled={!canEdit}
              error={!!err('kpp')}
              helperText={err('kpp') ?? 'Необязательно, 9 цифр'}
            />
          </Grid>
          <Grid size={{ xs: 12, sm: 4 }}>
            <TextField
              fullWidth
              label="НДС"
              value={form.vat}
              onChange={(e) => handleChange('vat', e.target.value)}
              size="small"
              disabled={!canEdit}
              helperText="Например: «Без НДС», «НДС 20%»"
            />
          </Grid>
        </Grid>
      </Box>

      <Divider sx={{ my: 3 }} />

      <Box>
        <Typography variant="subtitle2">Банковские реквизиты</Typography>
        <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 2 }}>
          Счёт, на который клиенты перечисляют оплату.
        </Typography>

        <Grid container spacing={2}>
          <Grid size={{ xs: 12, sm: 4 }}>
            <TextField
              fullWidth
              required
              label="БИК"
              value={form.bic}
              onChange={(e) => {
                const v = e.target.value.replace(/\D/g, '').slice(0, 9)
                handleChange('bic', v)
                if (v.length < 9) bank.reset()
              }}
              onBlur={() => void checkBank()}
              size="small"
              disabled={!canEdit}
              error={!!err('bic')}
              helperText={err('bic') ?? (bank.data ? bank.data.statusText : '9 цифр')}
              slotProps={{
                input: {
                  endAdornment: adornment(bank.loading, bank.checked ? bank.data?.isActive : undefined),
                },
              }}
            />
          </Grid>
          <Grid size={{ xs: 12, sm: 8 }}>
            <SuggestAutocomplete<BankInfo>
              label="Наименование банка"
              required
              disabled={!canEdit}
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
                  ? 'ИЛИ введите БИК — наименование и корр. счёт подставятся автоматически'
                  : 'Подставляется из справочника БИК')
              }
            />
          </Grid>
          <Grid size={{ xs: 12, sm: 6 }}>
            <TextField
              fullWidth
              required
              label="Корреспондентский счёт"
              value={form.corrAccount}
              onChange={(e) => handleChange('corrAccount', e.target.value.replace(/\D/g, '').slice(0, 20))}
              size="small"
              disabled={!canEdit}
              error={!!err('corrAccount')}
              helperText={err('corrAccount') ?? '20 цифр'}
              slotProps={{ input: { endAdornment: bank.checked ? autoChip(true) : undefined } }}
            />
          </Grid>
          <Grid size={{ xs: 12, sm: 6 }}>
            <TextField
              fullWidth
              required
              label="Расчётный счёт"
              value={form.account}
              onChange={(e) => handleChange('account', e.target.value.replace(/\D/g, '').slice(0, 20))}
              size="small"
              disabled={!canEdit}
              error={!!err('account')}
              helperText={err('account') ?? '20 цифр · вводится вручную из договора с банком'}
            />
          </Grid>
        </Grid>
      </Box>

      {canEdit && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 2, mt: 4 }}>
          <Button onClick={() => { setForm(saved); setTouched(false); bank.reset(); party.reset(); setError(null) }}
            disabled={!isDirty || saving}
          >
            Отменить
          </Button>
          <Button
            variant="contained"
            onClick={handleSave}
            disabled={saving || !isDirty || (touched && hasErrors)}
            startIcon={saving ? <CircularProgress size={20} color="inherit" /> : <SavedSearchOutlined />}
          >
            Сохранить
          </Button>
        </Box>
      )}
    </Paper>
  )
}

export default BillingSettingsPanel