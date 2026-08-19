import { useCallback, useRef, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Box,
  Button,
  Stepper,
  Step,
  StepLabel,
  Alert,
  CircularProgress,
  Typography,
} from '@mui/material'
import { ArrowBack, ArrowForward, CheckCircleOutlined } from '@mui/icons-material'
import { useAuth, type EnterpriseRegistrationData } from '../../context/AuthContext'
import StepOrganization from './steps/StepOrganization'
import StepBankDetails from './steps/StepBankDetails'
import StepTariffPlan from './steps/StepTariffPlan'
import { REGISTRATION_STEPS, TRIAL_TARIFF_ID } from './constants'
import { validateStepOrganization, type StepOrganizationErrors } from './utils'
import type { WizardFormData } from './types'
import { usePartyLookup, usePartySuggestions, useRegistryStatus } from '@/sketch/hooks/useRegistry'
import { okvedToIndustry } from './okvedIndustry'
import type { Suggestion } from '@/sketch/components/RegistryAutocomplete'
import type { PartyInfo } from '@/sketch/services/registry'

interface Props {
  onBack: () => void
  initialEmail: string
  initialPassword: string
  /**
   * Режим «Попробовать» (draft): пользователь уже вошёл по коду, его аккаунт
   * существует. Мастер переиспользуется как есть (вкладки, проверка ИНН по
   * ЕГРЮЛ, подстановка данных), но на завершение вызывает
   * complete-registration (привязка к существующему аккаунту), а не
   * register-предприятие (которое требует новый email).
   */
  asDraft?: boolean
}

function EnterpriseRegistrationWizard({ onBack, initialEmail, initialPassword, asDraft = false }: Props) {
  const { registerEnterprise, completeRegistration, error: authError, clearError } = useAuth()
  const navigate = useNavigate()

  // Проверка по ЕГРЮЛ. Состояние держим в визарде: от него зависит,
  // разрешён ли переход к следующему шагу.
  const registry = useRegistryStatus()
  const party = usePartyLookup(registry.enabled)
  const partySuggest = usePartySuggestions(registry.enabled)
  // ИНН, чьи данные уже применены. Новый ИНН после выбора по наименованию перезаписывает все поля.
  const appliedInn = useRef('')

  const [activeStep, setActiveStep] = useState(0)
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [localError, setLocalError] = useState<string | null>(null)
  const [orgErrors, setOrgErrors] = useState<StepOrganizationErrors>({})

  const [formData, setFormData] = useState<WizardFormData>({
    email: initialEmail,
    password: initialPassword,
    adminFullName: '',
    adminPhone: '',
    enterpriseName: '',
    inn: '',
    ogrn: '',
    legalAddress: '',
    actualAddress: '',
    sameAddress: true,
    industry: '',
    contactPhone: '',
    contactEmail: initialEmail,
    bik: '',
    bankName: '',
    correspondentAccount: '',
    checkingAccount: '',
    tariffId: TRIAL_TARIFF_ID,
    periodMonths: 3,
    autoRenew: false,
  })

  const updateField = <K extends keyof WizardFormData>(key: K, value: WizardFormData[K]) => {
    setFormData((prev) => {
      const next = { ...prev, [key]: value }
      if (key === 'sameAddress' && value === true) next.actualAddress = prev.legalAddress
      if (key === 'legalAddress' && prev.sameAddress) next.actualAddress = value as string
      return next
    })
  }

  /**
   * Проверка организации по ИНН и подстановка полей.
   * По умолчанию наименование и адрес перезаписываются только если пользователь их
   * ещё не трогал — иначе правка вручную терялась бы при повторной проверке.
   * При `force` (выбор конкретной организации из подборки) поля обновляются
   * всегда, чтобы после выбора не оставались устаревшие данные.
   */
  const handleCheckInn = useCallback(
    async (inn: string, opts?: { force?: boolean }) => {
      const info = await party.check(inn)
      if (!info) return
      // Принудительно (выбор из подборки) ИЛИ введён новый ИНН — в обоих случаях
      // перезаписываем все поля: новый ИНН означает «другую организацию».
      const force = opts?.force ?? (inn.trim() !== '' && inn !== appliedInn.current)
      appliedInn.current = inn
      setFormData((prev) => {
        const next = { ...prev }
        // Выбор организации — явное действие, перезаписываем все поля.
        if (force || !prev.enterpriseName.trim()) next.enterpriseName = info.name
        if ((force || !prev.ogrn.trim()) && info.ogrn) next.ogrn = info.ogrn
        if ((force || !prev.legalAddress.trim()) && info.legalAddress) {
          next.legalAddress = info.legalAddress
          // Не перезаписываем actualAddress, если пользователь уже установил sameAddress
          if (prev.sameAddress) {
            next.actualAddress = info.legalAddress
          } else if (force || !prev.actualAddress.trim()) {
            next.actualAddress = info.legalAddress
          }
        }
        // Отрасль подставляем из ОКВЭД, но при ручной проверке по ИНН — только если
        // пользователь ещё не выбрал её вручную. При выборе из подборки — всегда.
        // Приоритет — название из справочника ОКВЭД («словами»), грубая категория — только
        // если название сервис не вернул.
        if (force || !prev.industry.trim()) {
          const industry = info.okvedName || okvedToIndustry(info.okved ?? '')
          if (industry) next.industry = industry.trim()
        }
        return next
      })
    },
    [party],
  )

  /**
   * Выбор организации из подсказок по наименованию. Сразу заполняем ИНН/ОГРН и
   * название, затем обратной проверкой ЕГРЮЛ подтягиваем адрес, отрасль, КПП и
   * получателя — та же логика блокировки неактивных организаций, что и по ИНН.
   */
  const handleChooseParty = useCallback(
    (item: Suggestion<PartyInfo>) => {
      const p = item.data
      setFormData((prev) => ({
        ...prev,
        inn: p.inn || prev.inn,
        ogrn: p.ogrn || prev.ogrn,
        enterpriseName: p.name || item.value || prev.enterpriseName,
      }))
      partySuggest.reset()
      // force=true: после явного выбора из подборки все поля обновляются
      // актуальными данными выбранной организации.
      if (p.inn) void handleCheckInn(p.inn, { force: true })
    },
    [handleCheckInn, partySuggest],
  )

  // Регистрация ликвидированной организации запрещается,
  // если это включено в настройках платформы.
  const blockedByStatus =
    registry.enabled && registry.blockInactive && party.data !== null && !party.data.isActive

  const handleNext = () => {
    setLocalError(null)
    clearError()
    if (activeStep === 0) {
      const { errors, firstError } = validateStepOrganization(formData)
      setOrgErrors(errors)
      if (firstError) {
        setLocalError(firstError)
        return
      }
      if (blockedByStatus) {
        setLocalError(
          `Организация ${party.data?.statusText} по данным ЕГРЮЛ — регистрация невозможна`,
        )
        return
      }
      setOrgErrors({})
    }
    setActiveStep((prev) => prev + 1)
  }

  const handleBack = () => {
    setActiveStep((prev) => prev - 1)
    setLocalError(null)
    clearError()
  }

  /** Отправка на бэкенд (приводим UI-черновик к DTO). */
  const doSubmit = async (override?: Partial<WizardFormData>) => {
    setLocalError(null)
    clearError()
    setIsSubmitting(true)
    try {
      const final = { ...formData, ...override }

      // В режиме «Попробовать» привязываем данные к существующему draft-аккаунту
      // (complete-registration). Создание организации = создание trial-предприятия.
      if (asDraft) {
        await completeRegistration({
          enterpriseName: final.enterpriseName,
          inn: final.inn,
          ogrn: final.ogrn,
          legalAddress: final.legalAddress,
          actualAddress: final.sameAddress ? final.legalAddress : final.actualAddress,
          industry: final.industry,
          contactPhone: final.contactPhone,
          contactEmail: final.contactEmail,
          adminFullName: final.adminFullName,
        })
        navigate('/sketch/dashboard')
        return
      }

      // Проверяем, заполнены ли банковские реквизиты.
      // Для пробного тарифа они необязательны, но если пользователь их ввел — сохраняем.
      const hasBankDetails = Boolean(final.bik && final.bankName && final.checkingAccount)
      
      const payload: EnterpriseRegistrationData = {
        email: final.email,
        password: final.password,
        adminFullName: final.adminFullName,
        adminPhone: final.adminPhone,
        enterpriseName: final.enterpriseName,
        inn: final.inn,
        ogrn: final.ogrn,
        legalAddress: final.legalAddress,
        actualAddress: final.sameAddress ? final.legalAddress : final.actualAddress,
        industry: final.industry,
        contactPhone: final.contactPhone,
        contactEmail: final.contactEmail,
        // Реквизиты передаем всегда, если они заполнены, вне зависимости от тарифа
        ...(hasBankDetails
          ? {
              bik: final.bik,
              bankName: final.bankName,
              correspondentAccount: final.correspondentAccount,
              checkingAccount: final.checkingAccount,
            }
          : {}),
        tariffId: final.tariffId,
        periodMonths: final.periodMonths,
        autoRenew: final.autoRenew,
      }

      await registerEnterprise(payload)
      navigate('/sketch/dashboard')
    } catch (err) {
      const msg =
        err && typeof err === 'object' && 'message' in err
          ? (err as { message?: string }).message
          : String(err)
      setLocalError(msg || 'Не удалось создать организацию')
      console.error('Registration failed', err)
    } finally {
      setIsSubmitting(false)
    }
  }

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    await doSubmit()
  }

  const renderStep = () => {
    if (activeStep === 0)
      return (
        <StepOrganization
          data={formData}
          updateField={updateField}
          errors={orgErrors}
          registryEnabled={registry.enabled}
          partyLoading={party.loading}
          partyChecked={party.checked}
          partyError={party.error}
          party={party.data}
          onCheckInn={handleCheckInn}
          onResetParty={party.reset}
          partySuggest={{
            value: partySuggest.value,
            options: partySuggest.options,
            loading: partySuggest.loading,
            search: partySuggest.search,
          }}
          onChooseParty={handleChooseParty}
        />
      )
    if (activeStep === 1)
      return (
        <StepBankDetails
          data={formData}
          updateField={updateField}
          registryEnabled={registry.enabled}
        />
      )
    return (
      <StepTariffPlan
        data={formData}
        updateField={updateField}
        isSubmitting={isSubmitting}
        onStartTrial={() => doSubmit({ tariffId: TRIAL_TARIFF_ID })}
      />
    )
  }

  // Тексты кнопок — капсом, по ТЗ
  const nextLabel =
    activeStep === 0
      ? 'Далее: банковские реквизиты'
      : 'Далее: тарифный план'

  return (
    <Box component="form" onSubmit={handleSubmit} sx={{ width: '100%' }}>
      <Stepper activeStep={activeStep} alternativeLabel sx={{ mb: 2 }}>
        {REGISTRATION_STEPS.map((label, idx) => (
          <Step key={label}>
            <StepLabel>{idx === 1 ? 'Банковские реквизиты' : label}</StepLabel>
          </Step>
        ))}
      </Stepper>

      {/* Сноска про пропуск шага 2 для trial (по wireframe шага 3) */}
      <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mb: 3 }}>
        ¹ При выборе бесплатного пробного тарифа шаг «Банковские реквизиты» можно пропустить, 
        либо заполнить для сохранения в профиле предприятия
      </Typography>

      {(localError || authError) && (
        <Alert severity="error" sx={{ mb: 2 }}>{localError || authError}</Alert>
      )}

      <Box sx={{ minHeight: 420, mb: 3 }}>{renderStep()}</Box>

      <Box sx={{ display: 'flex', justifyContent: 'space-between' }}>
        <Button onClick={activeStep === 0 ? onBack : handleBack} startIcon={<ArrowBack />}>
          {activeStep === 0 ? 'Отмена' : 'Назад'}
        </Button>

        {activeStep === 1 ? (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Button onClick={() => { updateField('tariffId', TRIAL_TARIFF_ID); setActiveStep(2) }}>
              Пропустить (пробный тариф)
            </Button>
            <Button variant="contained" onClick={handleNext} endIcon={<ArrowForward />} sx={{ textTransform: 'uppercase' }}>
              {nextLabel}
            </Button>
          </Box>
        ) : activeStep === 2 ? (
          <Button
            type="submit"
            variant="contained"
            disabled={isSubmitting || (!asDraft && formData.tariffId === TRIAL_TARIFF_ID)}
            endIcon={isSubmitting ? <CircularProgress size={20} /> : <CheckCircleOutlined />}
            sx={{ minWidth: 240, textTransform: 'uppercase' }}
          >
            {isSubmitting ? 'Создание...' : asDraft ? 'Создать организацию' : 'Завершить регистрацию'}
          </Button>
        ) : (
          <Button
            variant="contained"
            onClick={handleNext}
            disabled={party.loading || blockedByStatus}
            endIcon={<ArrowForward />}
            sx={{ textTransform: 'uppercase' }}
          >
            {nextLabel}
          </Button>
        )}
      </Box>
    </Box>
  )
}

export default EnterpriseRegistrationWizard
