/** Маска телефона: +7 (___) ___-__-__ */
export function formatPhone(value: string): string {
  const digits = value.replace(/\D/g, '').slice(0, 11)
  let d = digits
  if (d.startsWith('7') || d.startsWith('8')) d = d.slice(1)

  let out = '+7'
  if (d.length > 0) out += ` (${d.slice(0, 3)}`
  if (d.length >= 3) out += ')'
  if (d.length > 3) out += ` ${d.slice(3, 6)}`
  if (d.length > 6) out += `-${d.slice(6, 8)}`
  if (d.length > 8) out += `-${d.slice(8, 10)}`
  return out
}

/** Разбирает объединённое поле "ИНН / ОГРН" на две части. */
export function parseInnOgrn(value: string): { inn: string; ogrn: string } {
  const parts = value.split('/').map((s) => s.trim())
  return { inn: parts[0] || '', ogrn: parts[1] || '' }
}

/** Собирает объединённое поле "ИНН / ОГРН" из двух частей. */
export function joinInnOgrn(inn: string, ogrn: string): string {
  return [inn, ogrn].filter(Boolean).join(' / ')
}

/** Только цифры, ограничение длины. */
export function digitsOnly(value: string, maxLen: number): string {
  return value.replace(/\D/g, '').slice(0, maxLen)
}

// ─────────────────────────────────────────────────────────────
// Валидация шага 1 (строгая, по ТЗ: ИНН 10/12, ОГРН 13/15, телефон, email)
// ─────────────────────────────────────────────────────────────

const INN_REGEX = /^\d{10}$|^\d{12}$/
const OGRN_REGEX = /^\d{13}$|^\d{15}$/
const EMAIL_REGEX = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export interface StepOrganizationErrors {
  enterpriseName?: string
  innOgrn?: string
  legalAddress?: string
  industry?: string
  adminFullName?: string
  adminPhone?: string
  contactEmail?: string
}

/**
 * Валидирует шаг 1. Возвращает объект ошибок (пустой = всё ок)
 * и первую общую ошибку для Alert.
 */
export function validateStepOrganization(data: {
  enterpriseName: string
  inn: string
  ogrn: string
  legalAddress: string
  industry: string
  adminFullName: string
  adminPhone: string
  contactEmail: string
}): { errors: StepOrganizationErrors; firstError: string | null } {
  const errors: StepOrganizationErrors = {}

  if (!data.enterpriseName.trim()) errors.enterpriseName = 'Укажите наименование организации'

  if (!data.inn.trim()) {
    errors.innOgrn = 'Укажите ИНН'
  } else if (!INN_REGEX.test(data.inn.trim())) {
    errors.innOgrn = 'ИНН должен содержать 10 или 12 цифр'
  }

  if (data.ogrn.trim() && !OGRN_REGEX.test(data.ogrn.trim())) {
    errors.innOgrn = 'ОГРН должен содержать 13 или 15 цифр'
  }

  if (!data.legalAddress?.trim()) errors.legalAddress = 'Укажите юридический адрес'
  if (!data.industry) errors.industry = 'Выберите отрасль / сферу деятельности'
  if (!data.adminFullName.trim()) errors.adminFullName = 'Укажите ФИО контактного лица'

  const phoneDigits = data.adminPhone.replace(/\D/g, '')
  if (phoneDigits.length < 11) errors.adminPhone = 'Укажите корректный телефон'

  if (!data.contactEmail?.trim()) {
    errors.contactEmail = 'Укажите email'
  } else if (!EMAIL_REGEX.test(data.contactEmail.trim())) {
    errors.contactEmail = 'Некорректный формат email'
  }

  const firstError =
    errors.enterpriseName ||
    errors.innOgrn ||
    errors.legalAddress ||
    errors.industry ||
    errors.adminFullName ||
    errors.adminPhone ||
    errors.contactEmail ||
    null

  return { errors, firstError }
}