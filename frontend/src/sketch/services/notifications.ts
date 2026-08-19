/**
 * Клиент API модуля «Уведомления» — центр уведомлений кадровика (п. 4.2.9).
 */
import { apiClient } from '@/services/api'
import type {
  ActionResponse,
  NotificationFilters,
  NotificationList,
  UnreadStats,
} from '../pages/notifications/types'

/**
 * Событие синхронизации уведомлений. Диспетчится после мутаций (удаление заметки,
 * отметка прочитанным, перенос срока), чтобы колокольчик и тостер обновились сразу.
 */
export const NOTIFICATIONS_CHANGED = 'bbs-aptcms:notifications-changed'

/** Уведомляет подписчиков (колокольчик, тостер) о том, что состав уведомлений изменился. */
export function notificationsChanged(): void {
  window.dispatchEvent(new CustomEvent(NOTIFICATIONS_CHANGED))
}

export async function fetchNotifications(
  filters: NotificationFilters = {},
): Promise<NotificationList> {
  const params: Record<string, string | number> = {}
  if (filters.type) params.type = filters.type
  if (filters.is_read !== undefined) params.is_read = String(filters.is_read)
  if (filters.search) params.search = filters.search
  if (filters.departmentId) params.departmentId = filters.departmentId
  if (filters.campaignId) params.campaignId = filters.campaignId
  if (filters.from) params.from = filters.from
  if (filters.to) params.to = filters.to
  if (filters.since) params.since = filters.since
  if (filters.page) params.page = filters.page
  if (filters.limit) params.limit = filters.limit
  const { data } = await apiClient.get<NotificationList>('/notifications', { params })
  return data
}

export async function fetchUnreadStats(): Promise<UnreadStats> {
  const { data } = await apiClient.get<UnreadStats>('/notifications/unread-stats')
  return data
}

export async function markNotificationRead(id: string): Promise<void> {
  await apiClient.patch(`/notifications/${id}/read`)
}

export async function markAllNotificationsRead(): Promise<void> {
  await apiClient.patch('/notifications/read-all')
}

export async function runNotificationAction(
  id: string,
  action: string,
  params?: Record<string, unknown>,
): Promise<ActionResponse> {
  const { data } = await apiClient.post<ActionResponse>(`/notifications/${id}/action`, {
    action,
    params: params ?? {},
  })
  return data
}