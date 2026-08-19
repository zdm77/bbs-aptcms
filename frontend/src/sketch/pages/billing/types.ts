/**
 * Типы раздела «Тариф и биллинг» (wireframe А.9, А.10; ТЗ пп. 4.2.1, 4.2.11).
 * Состав полей согласован со схемой БД
 * (enterprise.tariffs, enterprise.subscriptions, enterprise.billing_documents)
 * и DTO бэкенда (backend/internal/enterprise).
 */

/** Период биллинга в месяцах (ТЗ п. 4.2.1: месяц / квартал / год). */
export type BillingPeriodMonths = 1 | 3 | 12

/** Тип документа реестра (enterprise.doc_type). */
export type BillingDocType = 'invoice' | 'upd' | 'contract' | 'supplement' | 'act'

/** Статус оплаты (enterprise.payment_status). */
export type PaymentStatus = 'paid' | 'partially_paid' | 'unpaid'

export const DOC_TYPE_LABELS: Record<BillingDocType, string> = {
  invoice: 'Счёт на оплату',
  upd: 'УПД',
  contract: 'Договор',
  supplement: 'Доп. соглашение',
  act: 'Акт выполненных работ',
}

export const DOC_TYPE_SHORT: Record<BillingDocType, string> = {
  invoice: 'Сч',
  upd: 'УПД',
  contract: 'Дог',
  supplement: 'Доп',
  act: 'Акт',
}

export const PAYMENT_STATUS_LABELS: Record<PaymentStatus, string> = {
  paid: 'Оплачено',
  partially_paid: 'Частично оплачено',
  unpaid: 'Не оплачено',
}

export const PERIOD_LABELS: Record<BillingPeriodMonths, string> = {
  1: 'Месяц',
  3: 'Квартал',
  12: 'Год',
}

export function formatRub(value: number | null): string {
  if (value == null) return '—'
  return `${value.toLocaleString('ru-RU')} ₽`
}

export function formatDate(iso: string | null): string {
  if (!iso) return '—'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString('ru-RU')
}
