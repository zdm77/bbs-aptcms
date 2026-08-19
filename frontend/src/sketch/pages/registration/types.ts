/**
 * Локальное состояние черновика регистрации (UI-форма).
 * Шире, чем EnterpriseRegistrationData из AuthContext:
 * содержит UI-поля (sameAddress) и объединённые значения.
 */
export interface WizardFormData {
  // Учётные данные админа
  email: string
  password: string
  adminFullName: string
  adminPhone: string

  // Шаг 1 — данные организации
  enterpriseName: string
  inn: string
  ogrn: string
  legalAddress: string
  actualAddress: string
  sameAddress: boolean
  industry: string
  contactPhone: string
  contactEmail: string

  // Шаг 2 — банковские реквизиты
  bik: string
  bankName: string
  correspondentAccount: string
  checkingAccount: string

  // Шаг 3 — тариф
  tariffId: string
  periodMonths: number
  autoRenew: boolean
}