import { apiClient } from '@/services/api'

export interface TariffCurrent {
  tariffId: string
  tariffName: string
  isTrial: boolean
  priceRub: number
  periodMonths: number
  startedAt?: string
  endsAt?: string
  autoRenew: boolean
  trialEndsAt?: string
  nextChargeAt?: string
}

export interface TariffUsage {
  employeesUsed: number
  storageUsedBytes: number
  campaignsThisMonth: number
  aiGenerationsThisMonth: number
  maxEmployees: number
  maxStorageMb: number
  maxCampaignsPerMonth: number
  maxAiGenerations: number
}

export interface TariffPlanItem {
  id: string
  name: string
  priceRub: number
  maxEmployees: number
  maxStorageMb: number
  maxCampaignsPerMonth: number
  maxAiGenerations: number
  isCurrent: boolean
}

export interface TariffPlansResponse {
  plans: TariffPlanItem[]
  discounts: Record<number, number>
}

export interface ExceededMetric {
  metric: string
  used: string
  limit: string
}

export interface ChangeTariffResponse {
  endsAt: string
  priceRub: number
  invoice?: { id: string; number: string; amount: number }
}

export async function fetchTariffCurrent(): Promise<TariffCurrent> {
  const { data } = await apiClient.get('/enterprise/tariff/current')
  return data
}

export async function fetchTariffUsage(): Promise<TariffUsage> {
  const { data } = await apiClient.get('/enterprise/tariff/usage')
  return data
}

export async function fetchTariffPlans(): Promise<TariffPlansResponse> {
  const { data } = await apiClient.get('/enterprise/tariff/plans')
  return data
}

export async function requestChangeTariff(payload: { tariffId: string; periodMonths: number; autoRenew: boolean }): Promise<ChangeTariffResponse> {
  const { data } = await apiClient.post('/enterprise/tariff/change', payload)
  return data
}

export async function requestSetAutoRenew(autoRenew: boolean): Promise<void> {
  await apiClient.patch('/enterprise/tariff/auto-renew', { autoRenew })
}

export function extractExceeded(err: unknown): ExceededMetric[] | null {
  const anyErr = err as { response?: { data?: { exceeded?: ExceededMetric[] } }; exceeded?: ExceededMetric[] }
  return anyErr?.response?.data?.exceeded ?? anyErr?.exceeded ?? null
}

export function tariffErrorMessage(err: unknown, fallback = 'Ошибка'): string {
  const e = err as { message?: string; response?: { data?: { error?: string } } }
  return e?.response?.data?.error ?? e?.message ?? fallback
}
