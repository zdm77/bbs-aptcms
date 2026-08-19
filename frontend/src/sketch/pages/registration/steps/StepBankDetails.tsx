import {
  Alert,
  Box,
  Chip,
  CircularProgress,
  InputAdornment,
  TextField,
  Typography,
} from '@mui/material'
import { CheckCircleOutlined, ErrorOutlined } from '@mui/icons-material'
import { digitsOnly } from '../utils'
import type { WizardFormData } from '../types'
import { useBankLookup, useBankSuggestions } from '@/sketch/hooks/useRegistry'
import { SuggestAutocomplete, type Suggestion } from '@/sketch/components/RegistryAutocomplete'
import type { BankInfo } from '@/sketch/services/registry'

interface Props {
  data: WizardFormData
  updateField: <K extends keyof WizardFormData>(key: K, value: WizardFormData[K]) => void
  registryEnabled: boolean
}

/** Бейдж «автозаполнено» — показывается только после фактической проверки. */
function AutoBadge({ label }: { label: string }) {
  return (
    <InputAdornment position="end">
      <Chip label={label} size="small" variant="outlined" sx={{ height: 20, fontSize: '0.65rem' }} />
    </InputAdornment>
  )
}

function StepBankDetails({ data, updateField, registryEnabled }: Props) {
  const bank = useBankLookup(registryEnabled)
  const bankSuggest = useBankSuggestions(registryEnabled)

  const checkBank = async (bic: string) => {
    const info = await bank.check(bic)
    if (!info) return
    if (info.name) updateField('bankName', info.name)
    if (info.correspondentAccount) updateField('correspondentAccount', info.correspondentAccount)
  }

  /** Выбор банка из подсказок по наименованию ввода. */
  const chooseBank = (item: Suggestion<BankInfo>) => {
    const b = item.data
    if (b.name) updateField('bankName', b.name)
    if (b.bic) updateField('bik', b.bic)
    if (b.correspondentAccount) updateField('correspondentAccount', b.correspondentAccount)
    bank.reset()
    bankSuggest.reset()
  }

  const statusIcon = (loading: boolean, checked: boolean, active?: boolean) => {
    if (!registryEnabled) return undefined
    if (loading) {
      return (
        <InputAdornment position="end">
          <CircularProgress size={16} />
        </InputAdornment>
      )
    }
    if (!checked || active === undefined) return undefined
    return (
      <InputAdornment position="end">
        {active ? (
          <CheckCircleOutlined fontSize="small" color="success" />
        ) : (
          <ErrorOutlined fontSize="small" color="warning" />
        )}
      </InputAdornment>
    )
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
      <Box>
        <Typography variant="h5" sx={{ fontWeight: 700 }}>Банковские реквизиты</Typography>
        <Typography variant="body2" color="text.secondary">
          Обязательный раздел для платных тарифов; при выборе бесплатного пробного тарифа
          этот шаг пропускается (см. шаг 3)
        </Typography>
      </Box>

      {registryEnabled ? (
        <Alert severity="info">
          Банк проверяется по справочнику БИК Банка России. Наименование банка и
          корреспондентский счёт подставляются автоматически и остаются доступными для правки.
        </Alert>
      ) : (
        <Alert severity="warning">
          Автоматическая проверка по справочнику БИК не подключена — поля заполняются
          вручную, проверяется только формат.
        </Alert>
      )}

      {bank.error && <Alert severity="warning">{bank.error}</Alert>}

      {bank.data && !bank.data.isActive && (
        <Alert severity="error">
          Банк «{bank.data.name}»: {bank.data.statusText}. Проверьте БИК.
        </Alert>
      )}

      <Typography variant="overline" sx={{ color: 'text.secondary', mt: 1 }}>
        Реквизиты для выставления счетов
      </Typography>

      <SuggestAutocomplete<BankInfo>
        label="Наименование банка *"
        placeholder="ПАО «Банк»"
        required
        value={data.bankName}
        loading={bankSuggest.loading}
        options={bankSuggest.options}
        subtitle={(it) => `БИК ${it.data.bic || '—'}`}
        onChange={(v) => {
          updateField('bankName', v)
          bankSuggest.search(v)
        }}
        onSelect={chooseBank}
        helperText={
          bank.checked
            ? 'Заполнено по справочнику ЦБ РФ'
            : registryEnabled
              ? 'Начните вводить название — БИК и корр. счёт заполнятся автоматически'
              : undefined
        }
      />

      <TextField
        fullWidth label="БИК *" size="small"
        placeholder="044525225"
        value={data.bik}
        onChange={(e) => {
          const v = digitsOnly(e.target.value, 9)
          updateField('bik', v)
          if (v.length < 9) bank.reset()
        }}
        onBlur={() => void checkBank(data.bik)}
        helperText={bank.data ? `${bank.data.name} — ${bank.data.statusText}` : '9 цифр'}
        slotProps={{
          input: { endAdornment: statusIcon(bank.loading, bank.checked, bank.data?.isActive) },
        }}
      />

      <TextField
        fullWidth label="Корреспондентский счёт *" size="small"
        placeholder="30101810400000000225"
        value={data.correspondentAccount}
        onChange={(e) => updateField('correspondentAccount', digitsOnly(e.target.value, 20))}
        helperText={bank.checked ? 'Заполнено по справочнику ЦБ РФ' : '20 цифр'}
        slotProps={{ input: { endAdornment: bank.checked ? <AutoBadge label="автозаполнено" /> : undefined } }}
      />

      <TextField
        fullWidth label="Расчётный счёт *" size="small"
        placeholder="40702810900000012345"
        value={data.checkingAccount}
        onChange={(e) => updateField('checkingAccount', digitsOnly(e.target.value, 20))}
        helperText="20 цифр · вводится вручную из договора с банком"
      />
    </Box>
  )
}

export default StepBankDetails
