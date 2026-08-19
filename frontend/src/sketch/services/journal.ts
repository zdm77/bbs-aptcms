/**
 * Клиент API журнала операций (п. 4.2.14 ТЗ, макет А.12).
 * Поверх общего apiClient — токен и обновление сессии он берёт на себя.
 */
import { apiClient } from '@/services/api'

/** Запись журнала операций. Поля соответствуют контракту бэкенда (audit.Entry). */
export interface AuditLogEntry {
  id: string
  timestamp: string // ISO string
  user_email?: string
  user_name?: string
  user_role?: string
  action: string
  entity_type?: string
  entity_id?: string
  entity_name?: string
  tab_number?: string
  old_value?: string
  new_value?: string
  result: string // 'success' | 'rejected'
  reason?: string
  ip_address?: string
  interface_type?: string // 'web' | 'pwa' | 'api'
}

/** Сводные показатели за период (карточки над таблицей, макет А.12). */
export interface JournalSummary {
  total: number
  pd_operations: number
  denied: number
  report_exports: number
}

export interface JournalPagination {
  page: number
  limit: number
  total: number
  totalPages: number
}

export interface JournalResponse {
  entries: AuditLogEntry[]
  pagination: JournalPagination
  summary?: JournalSummary
}

/** Параметры запроса журнала: пагинация, сортировка и фильтры п. 4.2.14. */
export interface JournalQuery {
  page: number
  limit: number
  from_date?: string
  to_date?: string
  user?: string
  action_type?: string
  entity_type?: string
  result?: string
  search?: string
  sort?: 'asc' | 'desc'
}

/** Получает записи журнала операций с фильтрацией и пагинацией. */
export async function fetchJournal(query: JournalQuery): Promise<JournalResponse> {
  const params: Record<string, string | number> = {
    page: query.page,
    limit: query.limit,
  }
  if (query.from_date) params.from_date = query.from_date
  if (query.to_date) params.to_date = query.to_date
  if (query.user) params.user = query.user
  if (query.action_type) params.action_type = query.action_type
  if (query.entity_type) params.entity_type = query.entity_type
  if (query.result) params.result = query.result
  if (query.search) params.search = query.search
  if (query.sort) params.sort = query.sort

  const { data } = await apiClient.get<JournalResponse>('/audit/logs', { params })
  return data
}

/**
 * Фиксирует факт выгрузки журнала отдельной записью в журнале (п. 4.2.14).
 * Ошибка фиксации не должна ломать саму выгрузку — вызывающий код решает.
 */
export async function logJournalExport(payload: {
  format: string
  rows: number
  from_date?: string
  to_date?: string
}): Promise<void> {
  await apiClient.post('/audit/logs/export', payload)
}