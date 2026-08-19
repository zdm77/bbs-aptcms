/**
 * Слой данных экрана «Тарифный план» (Приложение А.9).
 * Работает через общий apiClient (токен и refresh — в ответственности интерцепторов).
 *
 * Реальные эндпоинты бэкенда (backend/internal/enterprise/routes.go):
 *   GET   /enterprise/tariff/current     — текущий тариф/подписка
 *   GET   /enterprise/tariff/usage       — фактическое использование лимитов
 *   GET   /enterprise/tariff/plans       — каталог платных тарифов и скидки за период
 *   POST  /enterprise/tariff/change      — смена тарифа (с выставлением счёта)
 *   PATCH /enterprise/tariff/auto-renew  — включение/отключение автопродления
 *
 * Никаких dev-моков: при недоступном API компонент показывает состояние ошибки.
 */

import { apiClient } from '@/services/api'
import type { BillingPeriodMonths } from './types'

/** Маркер «без ограничения» в БД (enterprise.TariffUnlimited). */
const TARIFF_UNLIMITED = 2147483647

// ─────────────────────────────────────────────────────────────────────────
// DTO бэкенда (backend/internal/enterprise/tariff_model.go)
// ─────────────────────────────────────────────────────────────────────────

interface TariffCurrentDto {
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

interface TariffUsageDto {
  employeesUsed: number
  storageUsedBytes: number
  campaignsThisMonth: number
  aiGenerationsThisMonth: number
  maxEmployees: number
  maxStorageMb: number
  maxCampaignsPerMonth: number
  maxAiGenerations: number
}

interface TariffPlanDto {
  id: string
  name: string
  priceRub: number
  maxEmployees: number
  maxStorageMb: number
  maxCampaignsPerMonth: number
  maxAiGenerations: number
  isCurrent: boolean
}

interface TariffPlansDto {
  plans: TariffPlanDto[]
  /** Скидки в процентах по периодам: {"1": 0, "3": 15, "12": 25}. */
  discounts: Record<string, number>
}

export interface ChangeTariffInvoice {
  id: string
  number: string
  amount: number
}

interface ChangeTariffResponseDto {
  endsAt: string
  priceRub: number
  invoice?: ChangeTariffInvoice
}

// ─────────────────────────────────────────────────────────────────────────
// Модель отображения
// ─────────────────────────────────────────────────────────────────────────

/** Текущий тариф предприятия. */
export interface TariffCurrent {
  tariffId: string
  name: string
  isTrial: boolean
  /** Базовая цена за месяц, ₽. */
  priceRub: number
  periodMonths: number
  autoRenew: boolean
  /** Оплачено по (конец активной подписки), ISO. */
  paidUntil: string | null
  /** Конец пробного периода, ISO. */
  trialEndsAt: string | null
  /** Дата следующего списания при автопродлении, ISO. */
  nextChargeAt: string | null
}

/** Фактическое использование лимитов текущего тарифа. null — без ограничения. */
export interface TariffUsage {
  employeesUsed: number
  storageUsedMb: number
  campaignsUsed: number
  aiUsed: number
  maxEmployees: number | null
  maxStorageMb: number | null
  maxCampaignsPerMonth: number | null
  maxAiGenerations: number | null
}

/** Платный тариф из каталога. null — без ограничения. */
export interface TariffPlan {
  id: string
  name: string
  /** Базовая цена за месяц, ₽. */
  priceRub: number
  maxEmployees: number | null
  maxStorageMb: number | null
  maxCampaignsPerMonth: number | null
  maxAiGenerations: number | null
  isCurrent: boolean
}

/** Сводные данные экрана «Тарифный план». */
export interface BillingSummary {
  current: TariffCurrent
  usage: TariffUsage
  plans: TariffPlan[]
  /** Скидка в процентах за период: {1: 0, 3: 15, 12: 25}. */
  discounts: Record<number, number>
}

export interface ChangeTariffResult {
  endsAt: string
  priceRub: number
  invoice: ChangeTariffInvoice | null
}

// ─────────────────────────────────────────────────────────────────────────
// Загрузка сводки
// ─────────────────────────────────────────────────────────────────────────

/** 2147483647 в БД означает «без ограничения» — отображаем как null. */
const limitOrNull = (v: number | null | undefined): number | null =>
  v == null || v >= TARIFF_UNLIMITED ? null : v

function normalizeDiscounts(raw: Record<string, number> | undefined): Record<number, number> {
  const out: Record<number, number> = { 1: 0, 3: 0, 12: 0 }
  if (raw) {
    for (const [key, value] of Object.entries(raw)) {
      const period = Number(key)
      if (Number.isFinite(period)) out[period] = value
    }
  }
  return out
}

export async function loadBillingSummary(): Promise<BillingSummary> {
  const [currentRes, usageRes, plansRes] = await Promise.all([
    apiClient.get<TariffCurrentDto>('/enterprise/tariff/current'),
    apiClient.get<TariffUsageDto>('/enterprise/tariff/usage'),
    apiClient.get<TariffPlansDto>('/enterprise/tariff/plans'),
  ])
  const current = currentRes.data
  const usage = usageRes.data
  const plans = plansRes.data

  return {
    current: {
      tariffId: current.tariffId,
      name: current.tariffName,
      isTrial: current.isTrial,
      priceRub: current.priceRub,
      periodMonths: current.periodMonths,
      autoRenew: current.autoRenew,
      paidUntil: current.endsAt ?? null,
      trialEndsAt: current.trialEndsAt ?? null,
      nextChargeAt: current.nextChargeAt ?? null,
    },
    usage: {
      employeesUsed: usage.employeesUsed,
      storageUsedMb: Math.round((usage.storageUsedBytes / (1024 * 1024)) * 10) / 10,
      campaignsUsed: usage.campaignsThisMonth,
      aiUsed: usage.aiGenerationsThisMonth,
      maxEmployees: limitOrNull(usage.maxEmployees),
      maxStorageMb: limitOrNull(usage.maxStorageMb),
      maxCampaignsPerMonth: limitOrNull(usage.maxCampaignsPerMonth),
      maxAiGenerations: limitOrNull(usage.maxAiGenerations),
    },
    plans: (plans.plans ?? []).map((p) => ({
      id: p.id,
      name: p.name,
      priceRub: p.priceRub,
      maxEmployees: limitOrNull(p.maxEmployees),
      maxStorageMb: limitOrNull(p.maxStorageMb),
      maxCampaignsPerMonth: limitOrNull(p.maxCampaignsPerMonth),
      maxAiGenerations: limitOrNull(p.maxAiGenerations),
      isCurrent: p.isCurrent,
    })),
    discounts: normalizeDiscounts(plans.discounts),
  }
}

// ─────────────────────────────────────────────────────────────────────────
// Действия
// ─────────────────────────────────────────────────────────────────────────

export interface ChangeTariffPayload {
  tariffId: string
  periodMonths: BillingPeriodMonths
  autoRenew: boolean
}

/**
 * Смена тарифа. Бэкенд завершает старую подписку, создаёт новую и —
 * при переходе с пробного тарифа либо повышении — выставляет счёт
 * (возвращается в поле invoice). Превышение лимитов — HTTP 409.
 */
export async function changeTariff(payload: ChangeTariffPayload): Promise<ChangeTariffResult> {
  const { data } = await apiClient.post<ChangeTariffResponseDto>('/enterprise/tariff/change', payload)
  return { endsAt: data.endsAt, priceRub: data.priceRub, invoice: data.invoice ?? null }
}

export async function setAutoRenew(autoRenew: boolean): Promise<void> {
  await apiClient.patch('/enterprise/tariff/auto-renew', { autoRenew })
}

// ─────────────────────────────────────────────────────────────────────────
// Вспомогательные функции
// ─────────────────────────────────────────────────────────────────────────

/** Стоимость тарифа за выбранный период с учётом скидки (формула бэкенда). */
export function periodPrice(
  priceRubPerMonth: number,
  period: BillingPeriodMonths,
  discounts: Record<number, number>,
): number {
  const discount = discounts[period] ?? 0
  return Math.round(priceRubPerMonth * period * (1 - discount / 100) * 100) / 100
}

/** Достаёт текст ошибки из нормализованного ApiError либо из исключения. */
export function billingErrorMessage(err: unknown, fallback: string): string {
  if (err && typeof err === 'object' && 'message' in err) {
    const msg = (err as { message?: unknown }).message
    if (typeof msg === 'string' && msg) return msg
  }
  return fallback
}

export function fmtDate(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  const dd = String(d.getDate()).padStart(2, '0')
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  return `${dd}.${mm}.${d.getFullYear()}`
}

export function formatStorageMb(mb: number): string {
  if (!Number.isFinite(mb) || mb < 0) return '0 МБ'
  if (mb >= 1024) {
    const gb = Math.round((mb / 1024) * 10) / 10
    return `${gb.toLocaleString('ru-RU', { maximumFractionDigits: 1 })} ГБ`
  }
  return `${Math.round(mb)} МБ`
}
