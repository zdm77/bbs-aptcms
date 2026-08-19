import {
  Alert,
  Autocomplete,
  Box,
  Checkbox,
  Chip,
  CircularProgress,
  FormControlLabel,
  InputAdornment,
  TextField,
  Typography,
} from '@mui/material'
import { CheckCircleOutlined, ErrorOutlined  } from '@mui/icons-material'
import { okvedToIndustry, INDUSTRY_OPTIONS } from '../okvedIndustry'
import { formatPhone, joinInnOgrn, parseInnOgrn } from '../utils'
import type { WizardFormData } from '../types'
import type { StepOrganizationErrors } from '../utils'
import { SuggestAutocomplete, type Suggestion } from '@/sketch/components/RegistryAutocomplete'
import type { PartyInfo } from '@/sketch/services/registry'

interface Props {
  data: WizardFormData
  updateField: <K extends keyof WizardFormData>(key: K, value: WizardFormData[K]) => void
  errors: StepOrganizationErrors
  /** Состояние проверки по ЕГРЮЛ; хранится в визарде, чтобы блокировать переход. */
  registryEnabled: boolean
  partyLoading: boolean
  partyChecked: boolean
  partyError: string | null
  party: PartyInfo | null
  onCheckInn: (inn: string) => void
  onResetParty: () => void
  /** Подсказки по наименованию организации (обратная проверка ИНН). */
  partySuggest: {
    value: string
    options: Suggestion<PartyInfo>[] | null
    loading: boolean
    search: (q: string) => void
  }
  onChooseParty: (item: Suggestion<PartyInfo>) => void
}

function StepOrganization({
  data,
  updateField,
  errors,
  registryEnabled,
  partyLoading,
  partyChecked,
  partyError,
  party,
  onCheckInn,
  onResetParty,
  partySuggest,
  onChooseParty,
}: Props) {
  const handleInnOgrnChange = (value: string) => {
    const { inn, ogrn } = parseInnOgrn(value)
    updateField('inn', inn)
    updateField('ogrn', ogrn)
    // Пока ИНН неполный, старый результат проверки не должен висеть на экране.
    if (inn.length !== 10 && inn.length !== 12) onResetParty()
  }

  const innAdornment = () => {
    if (!registryEnabled) return undefined
    if (partyLoading) {
      return (
        <InputAdornment position="end">
          <CircularProgress size={16} />
        </InputAdornment>
      )
    }
    if (!partyChecked || !party) return undefined
    return (
      <InputAdornment position="end">
        {party.isActive ? (
          <CheckCircleOutlined fontSize="small" color="success" />
        ) : (
          <ErrorOutlined fontSize="small" color="error" />
        )}
      </InputAdornment>
    )
  }

  // Подсказка под полем отрасли: при ошибке — сообщение об ошибке, иначе —
  // сведения о том, откуда взялось значение (из ОКВЭД либо ручной выбор).
  const industryHelper = (() => {
    if (errors.industry) return errors.industry
    if (party?.okved) {
      const mapped = okvedToIndustry(party.okved)
      return mapped
        ? `Подставлено из ОКВЭД ${party.okved}${party.okvedName ? ` — «${party.okvedName}»` : ''}. Значение можно изменить`
        : `Данные из ЕГРЮЛ (ОКВЭД ${party.okved}) не сопоставлены со справочником — подставьте отрасль вручную`
    }
    return registryEnabled
      ? 'Введите или выберите отрасль; при проверке по ИНН подставится из ОКВЭД'
      : 'Выберите или введите отрасль из справочника'
  })()

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
      <Box>
        <Typography variant="h5" sx={{ fontWeight: 700 }}>Регистрация предприятия</Typography>
        <Typography variant="body2" color="text.secondary">
          Заполните данные об организации, чтобы создать личный кабинет предприятия
        </Typography>
      </Box>

      <Typography variant="overline" sx={{ color: 'text.secondary', mt: 1 }}>
        Общие данные организации
      </Typography>

      {/* Наименование идёт первым: по нему подбирается организация и заполняются
          ИНН, ОГРН, адрес, отрасль и получатель. */}
      <SuggestAutocomplete<PartyInfo>
        label="Наименование организации *"
        placeholder='ООО «Компания»'
        required
        value={data.enterpriseName}
        loading={partySuggest.loading}
        options={partySuggest.options}
        subtitle={(it) =>
          [it.data.inn, it.data.statusText].filter(Boolean).join(' · ') || '...'
        }
        detail={(it) => it.data.legalAddress || ''}
        onChange={(v) => {
          updateField('enterpriseName', v)
          partySuggest.search(v)
        }}
        onSelect={onChooseParty}
        error={errors.enterpriseName}
        helperText={
          errors.enterpriseName ??
          (registryEnabled
            ? 'ИЛИ введите ИНН — остальные поля заполнятся из ЕГРЮЛ'
            : undefined)
        }
      />

      <TextField
        fullWidth label="ИНН / ОГРН *" size="small" required
        placeholder="7712345678 / 1157746123456"
        value={joinInnOgrn(data.inn, data.ogrn)}
        onChange={(e) => handleInnOgrnChange(e.target.value)}
        onBlur={() => onCheckInn(data.inn)}
        error={!!errors.innOgrn}
        helperText={
          errors.innOgrn ??
          (registryEnabled
            ? 'Введите ИНН — остальные поля заполнятся из ЕГРЮЛ'
            : undefined)
        }
        slotProps={{ input: { endAdornment: innAdornment() } }}
      />

      {partyError && <Alert severity="warning">{partyError}</Alert>}

      {party && party.isActive && (
        <Alert severity="success" icon={<CheckCircleOutlined />}>
          <Typography variant="body2" sx={{ fontWeight: 600 }}>
            {party.fullName || party.name}
          </Typography>
          <Typography variant="caption" color="text.secondary" component="div">
            По данным ЕГРЮЛ: {party.statusText}
            {party.registrationDate && `, зарегистрирована ${party.registrationDate}`}
            {party.managementName && ` · руководитель — ${party.managementName}`}
          </Typography>
          {party.okved && (
            <Typography variant="caption" color="text.secondary" component="div">
              Основной вид деятельности: {party.okved}
              {party.okvedName && ` — ${party.okvedName}`}
            </Typography>
          )}
        </Alert>
      )}

      {party && !party.isActive && (
        <Alert severity="error">
          Организация «{party.name}»: {party.statusText} по данным ЕГРЮЛ. Регистрация
          личного кабинета для неё невозможна.
        </Alert>
      )}

      {party?.addressUnreliable && (
        <Alert severity="warning">
          Налоговая признала сведения об адресе недостоверными. Проверьте
          юридический адрес перед продолжением.
        </Alert>
      )}

      <TextField
        fullWidth label="Юридический адрес *" size="small" required
        placeholder="г. Москва, ул. Примерная, д. 1"
        value={data.legalAddress}
        onChange={(e) => updateField('legalAddress', e.target.value)}
        error={!!errors.legalAddress}
        helperText={errors.legalAddress}
        slotProps={{
          input: {
            endAdornment: partyChecked ? (
              <InputAdornment position="end">
                <Chip label="из ЕГРЮЛ" size="small" variant="outlined" sx={{ height: 20, fontSize: '0.65rem' }} />
              </InputAdornment>
            ) : undefined,
          },
        }}
      />

      {/* Фактический адрес + чекбокс «совпадает» отдельной строкой (по wireframe) */}
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
        <TextField
          fullWidth label="Фактический адрес" size="small"
          placeholder="Совпадает с юридическим"
          disabled={data.sameAddress}
          value={data.actualAddress}
          onChange={(e) => updateField('actualAddress', e.target.value)}
        />
        <FormControlLabel
          control={
            <Checkbox
              size="small"
              checked={data.sameAddress}
              onChange={(e) => updateField('sameAddress', e.target.checked)}
            />
          }
          label={<Typography variant="caption">Совпадает с юридическим</Typography>}
          sx={{ ml: 0 }}
        />
      </Box>

      {/*
        Отрасль подставляется из ОКВЭД (ЕГРЮЛ) при проверке по ИНН, но остаётся
        доступным ручной ввод/выбор из справочника — на случай, если сервис не
        настроен или по ИНН совпадение не найдено (freeSolo).
      */}
      <Autocomplete
        freeSolo
        fullWidth
        size="small"
        disableClearable
        options={INDUSTRY_OPTIONS}
        value={data.industry}
        onInputChange={(_, value) => updateField('industry', value)}
        renderInput={(params) => (
          <TextField
            {...params}
            label="Отрасль / сфера деятельности *"
            error={!!errors.industry}
            helperText={industryHelper}
          />
        )}
      />

      <Typography variant="overline" sx={{ color: 'text.secondary', mt: 1 }}>
        Контактное лицо (ответственный)
      </Typography>

      <TextField
        fullWidth label="ФИО *" size="small" required
        placeholder="Иванов Иван Иванович"
        value={data.adminFullName}
        onChange={(e) => updateField('adminFullName', e.target.value)}
        error={!!errors.adminFullName}
        helperText={errors.adminFullName}
      />

      <TextField
        fullWidth label="Телефон *" size="small" required
        placeholder="+7 (___) ___-__-__"
        value={data.adminPhone}
        onChange={(e) => updateField('adminPhone', formatPhone(e.target.value))}
        error={!!errors.adminPhone}
        helperText={errors.adminPhone}
      />

      <TextField
        fullWidth label="Email *" size="small" required type="email"
        placeholder="name@company.ru"
        value={data.contactEmail}
        onChange={(e) => {
          updateField('contactEmail', e.target.value)
          updateField('email', e.target.value) // email админа = учётная запись
        }}
        error={!!errors.contactEmail}
        helperText={
          errors.contactEmail ||
          'Это лицо станет учётной записью «Администратор предприятия» — на указанный email будет отправлено подтверждение.'
        }
      />
    </Box>
  )
}

export default StepOrganization
