/**
 * Клиент API личного кабинета предприятия (п. 4.2.1).
 * Поверх общего apiClient — токен и обновление сессии он берёт на себя.
 */
import { apiClient } from '@/services/api'
import type {
  BankDetails,
  BankHistoryEntry,
  DepartmentOption,
  EnterpriseProfile,
  EnterpriseProfileUpdate,
  EnterpriseSettings,
  EnterpriseSettingsUpdate,
  UserProfile,
  UserUpdate,
} from '../pages/enterprise/types'

export async function fetchProfile(): Promise<EnterpriseProfile> {
  const { data } = await apiClient.get<EnterpriseProfile>('/enterprise/profile')
  return data
}

export async function saveProfile(payload: EnterpriseProfileUpdate): Promise<EnterpriseProfile> {
  const { data } = await apiClient.put<EnterpriseProfile>('/enterprise/profile', payload)
  return data
}

export async function fetchSettings(): Promise<EnterpriseSettings> {
  const { data } = await apiClient.get<EnterpriseSettings>('/enterprise/settings')
  return data
}

export async function saveSettings(payload: EnterpriseSettingsUpdate): Promise<EnterpriseSettings> {
  const { data } = await apiClient.put<EnterpriseSettings>('/enterprise/settings', payload)
  return data
}

/**
 * Реквизиты могут быть не заполнены — на пробном тарифе это допустимо
 * (п. 4.2.1). В этом случае бэкенд отвечает 204 без тела.
 */
export async function fetchBankDetails(): Promise<BankDetails | null> {
  const response = await apiClient.get<BankDetails | ''>('/enterprise/bank-details')
  if (response.status === 204 || !response.data) return null
  return response.data as BankDetails
}

export async function saveBankDetails(payload: BankDetails): Promise<BankDetails> {
  const { data } = await apiClient.put<BankDetails>('/enterprise/bank-details', payload)
  return data
}

export async function fetchBankHistory(): Promise<BankHistoryEntry[]> {
  const { data } = await apiClient.get<BankHistoryEntry[]>('/enterprise/bank-details/history')
  return data ?? []
}

export async function fetchUsers(): Promise<UserProfile[]> {
  const { data } = await apiClient.get<UserProfile[]>('/enterprise/users')
  return data ?? []
}

export async function updateUser(id: string, payload: UserUpdate): Promise<void> {
  await apiClient.patch(`/enterprise/users/${id}`, payload)
}

export async function fetchDepartments(): Promise<DepartmentOption[]> {
  const { data } = await apiClient.get<DepartmentOption[]>('/enterprise/departments')
  return data ?? []
}

/** Достаёт текст ошибки из нормализованного ApiError либо из исключения. */
export function errorMessage(err: unknown, fallback = 'Не удалось выполнить операцию'): string {
  if (err && typeof err === 'object' && 'message' in err) {
    const msg = (err as { message?: string }).message
    if (msg) return msg
  }
  return fallback
}
