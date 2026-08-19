/** Подписи шагов степпера. */
export const REGISTRATION_STEPS = [
  'Данные организации',
  'Банковские реквизиты',
  'Тарифный план',
] as const

/** Справочник отраслей (захардкожен для MVP, позже — с бэкенда). */
export const INDUSTRIES = [
  'Производство',
  'Строительство',
  'Торговля',
  'Транспорт и логистика',
  'ЖКХ',
  'Энергетика',
  'Связь и IT',
  'Финансы',
  'Образование',
  'Медицина',
  'Другое',
] as const

/** Платные тарифы (значения по ТЗ, захардкожены для MVP). */
export interface PaidTariff {
  id: string
  name: string
  maxEmployees: string
  storage: string
  campaigns: string
  ai: string
}

export const PAID_TARIFFS: PaidTariff[] = [
  { id: 'base', name: 'Базовый', maxEmployees: 'до 50', storage: '— ГБ', campaigns: '—', ai: '—' },
  { id: 'standard', name: 'Стандарт', maxEmployees: 'до 250', storage: '— ГБ', campaigns: '—', ai: '—' },
  { id: 'pro', name: 'Pro', maxEmployees: 'без огранич.', storage: '— ГБ', campaigns: '—', ai: '—' },
]

export const TRIAL_TARIFF_ID = 'trial'