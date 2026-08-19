/**
 * Типы раздела «Профиль предприятия».
 * Соответствуют DTO бэкенда (backend/internal/enterprise/model.go).
 */

export interface EnterpriseProfile {
  id: string
  name: string
  inn: string
  ogrn: string
  legalAddress: string
  actualAddress: string
  industry: string
  contactPersonName: string
  contactPhone: string
  contactEmail: string
  logoUrl?: string
  timezone: string
  language: string

  /** Справочные поля — только для чтения. */
  registrationDate: string
  trialEndsAt?: string
  subscriptionEndsAt?: string
  readOnly: boolean
}

/** Поля, доступные для изменения. ИНН не меняется — он ключ проверки по ЕГРЮЛ. */
export interface EnterpriseProfileUpdate {
  name: string
  ogrn: string
  legalAddress: string
  actualAddress: string
  industry: string
  contactPersonName: string
  contactPhone: string
  contactEmail: string
}

export interface EnterpriseSettings {
  timezone: string
  language: string
  logoUrl?: string
}

export interface EnterpriseSettingsUpdate {
  timezone: string
  language: string
}

export interface BankDetails {
  bik: string
  bankName: string
  correspondentAccount: string
  checkingAccount: string
}

export interface BankHistoryEntry {
  id: number
  field: string
  oldValue?: string
  newValue?: string
  user: string
  role: string
  changedAt: string
}

export type UserRole = 'enterprise_admin' | 'hr_specialist' | 'department_head'
export type UserStatus = 'active' | 'blocked' | 'invited'

export interface UserProfile {
  id: string
  email: string
  fullName: string
  role: UserRole
  status: UserStatus
  twoFaEnabled: boolean
  departmentId?: string
  department?: string
  invitedAt?: string
  inviteExpires?: string
  /** Last login (from auth.audit_log). Absent if the user has never logged in. */
  lastLogin?: string
  createdAt: string
}

export interface UserUpdate {
  role?: UserRole
  status?: Exclude<UserStatus, 'invited'>
  departmentId?: string | null
}

export interface DepartmentOption {
  id: string
  name: string
  depth: number
}

export const ROLE_LABELS: Record<UserRole, string> = {
  enterprise_admin: 'Администратор предприятия',
  hr_specialist: 'Кадровик',
  department_head: 'Руководитель подразделения',
}

/** Подписи полей реквизитов для истории изменений. */
export const BANK_FIELD_LABELS: Record<string, string> = {
  bik: 'БИК',
  bankName: 'Наименование банка',
  correspondentAccount: 'Корреспондентский счёт',
  checkingAccount: 'Расчётный счёт',
  recipientInn: 'ИНН получателя',
  recipientName: 'Наименование получателя',
  kpp: 'КПП получателя',
  __created__: 'Первичное заполнение',
}

export const STATUS_LABELS: Record<UserStatus, string> = {
  active: 'Активен',
  blocked: 'Заблокирован',
  invited: 'Приглашение отправлено',
}
