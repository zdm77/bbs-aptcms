/** Типы модуля уведомлений (п. 4.2.9). */

export interface QuickAction {
  action: string
  label: string
  params?: Record<string, unknown>
}

export interface AppNotification {
  id: string
  enterprise_id: string
  target_role: string
  target_user_id?: string
  type: string
  title: string
  body: string
  is_read: boolean
  related_entity_type?: string
  related_entity_id?: string
  department_id?: string
  remind_at?: string
  quick_actions: QuickAction[]
  created_at: string
  read_at?: string
  expires_at: string
}

export interface NotificationFilters {
  type?: string
  is_read?: boolean
  search?: string
  departmentId?: string
  campaignId?: string
  from?: string
  to?: string
  since?: string
  page?: number
  limit?: number
}

export interface NotificationList {
  items: AppNotification[]
  total: number
  page: number
  limit: number
  unreadCount: number
}

export interface UnreadStats {
  total: number
  escalations: number
  appeals: number
  reminders: number
  other: number
}

export interface ActionResponse {
  ok: boolean
  target?: string
  remindAt?: string
}

/** Группы центра уведомлений (вкладки макета Е.8 + вспомогательные). */
export type GroupKey = 'all' | 'unread' | 'escalations' | 'appeals' | 'reminders' | 'other'

/** Человеко-читаемые названия типов уведомлений. */
export const NOTIFICATION_TYPE_LABELS: Record<string, string> = {
  escalation: 'Эскалация',
  appeal_submitted: 'Поступила апелляция',
  appeal_deadline_soon: 'Срок рассмотрения истекает',
  open_answer_review: 'Открытый ответ требует проверки',
  employee_failed_test: 'Сотрудник не прошёл тест',
  employee_missed_deadline: 'Сотрудник просрочил дедлайн',
  campaign_completed: 'Кампания завершена',
  note_reminder: 'Напоминание по заметке',
  export_ready: 'Отчёт готов',
  export_deleted: 'Отчёт удалён',
  assignment_new: 'Новое назначение',
  assignment_reminder: 'Напоминание о дедлайне',
  assignment_overdue: 'Просрочен дедлайн',
  appeal_resolved: 'Решение по апелляции',
}