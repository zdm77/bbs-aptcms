/**
 * Проверка реквизитов по внешним реестрам (п. 4.2.12).
 *
 * Эндпоинты публичные — форма регистрации предприятия обращается к ним
 * до входа в систему. Ключ внешнего сервиса живёт на сервере.
 */
import axios from 'axios'

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '/api'

// Отдельный экземпляр без интерцептора авторизации: на форме регистрации
// токена ещё нет, а просроченный токен не должен приводить к разлогину.
const registryClient = axios.create({
  baseURL: `${API_BASE_URL}/registry`,
  headers: { 'Content-Type': 'application/json' },
  timeout: 15000,
})

export interface RegistryStatus {
  enabled: boolean
  blockInactive: boolean
}

export interface PartyInfo {
  inn: string
  kpp?: string
  ogrn?: string
  name: string
  fullName?: string
  legalAddress?: string
  postalCode?: string
  okved?: string
  okvedName?: string
  managementName?: string
  managementPost?: string
  status: string
  statusText: string
  isActive: boolean
  type?: 'LEGAL' | 'INDIVIDUAL'
  registrationDate?: string
  timezone?: string
  addressUnreliable?: boolean
}

export interface BankInfo {
  bic: string
  name: string
  correspondentAccount?: string
  inn?: string
  kpp?: string
  address?: string
  paymentCity?: string
  status: string
  statusText: string
  isActive: boolean
}

/** Ошибка проверки с признаком «сервис просто не настроен». */
export interface RegistryError {
  status: number
  message: string
  notConfigured: boolean
}

function toRegistryError(err: unknown): RegistryError {
  const e = err as { response?: { status?: number; data?: { error?: string } }; message?: string }
  const status = e.response?.status ?? 0
  return {
    status,
    message: e.response?.data?.error ?? e.message ?? 'Не удалось проверить реквизиты',
    // 503 означает, что ключ не задан или проверка выключена в админке.
    notConfigured: status === 503,
  }
}

export async function fetchRegistryStatus(): Promise<RegistryStatus> {
  try {
    const { data } = await registryClient.get<RegistryStatus>('/status')
    return data
  } catch {
    return { enabled: false, blockInactive: false }
  }
}

export async function lookupParty(inn: string): Promise<PartyInfo> {
  try {
    const { data } = await registryClient.get<PartyInfo>('/party', { params: { inn } })
    return data
  } catch (err) {
    throw toRegistryError(err)
  }
}

export async function lookupBank(bic: string): Promise<BankInfo> {
  try {
    const { data } = await registryClient.get<BankInfo>('/bank', { params: { bic } })
    return data
  } catch (err) {
    throw toRegistryError(err)
  }
}

export interface PartySuggestion {
  value: string
  party: PartyInfo
}

export interface BankSuggestion {
  value: string
  bank: BankInfo
}

/** Подбор организации по наименованию для автокомплита. */
export async function suggestParty(q: string): Promise<PartySuggestion[]> {
  try {
    const { data } = await registryClient.get<PartySuggestion[]>('/suggest-party', { params: { q } })
    return data
  } catch (err) {
    throw toRegistryError(err)
  }
}

/** Подбор банка по наименованию для автокомплита. */
export async function suggestBank(q: string): Promise<BankSuggestion[]> {
  try {
    const { data } = await registryClient.get<BankSuggestion[]>('/suggest-bank', { params: { q } })
    return data
  } catch (err) {
    throw toRegistryError(err)
  }
}
