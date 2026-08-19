/**
 * Типы раздела «Заметки и напоминания кадровика» (п. 4.2.3.1).
 * Соответствуют DTO бэкенда (backend/internal/hr/model.go).
 */

export type NoteStatus = 'active' | 'completed' | 'overdue'

export interface Note {
  id: string
  text: string
  employeeId?: string | null
  employeeName?: string
  departmentId?: string | null
  departmentName?: string
  authorUserId: string
  authorName: string
  remindAt?: string | null
  status: NoteStatus
  completedBy?: string | null
  completedAt?: string | null
  createdAt: string
  updatedAt: string
}

/** Параметры фильтрации списка (все опциональны). */
export interface NoteFilters {
  text?: string
  employeeId?: string
  departmentId?: string
  authorId?: string
}

/** Полезная нагрузка создания/редактирования заметки. */
export interface NotePayload {
  text: string
  employeeId?: string | null
  departmentId?: string | null
  /** RFC3339; null — без напоминания. */
  remindAt?: string | null
}

export const NOTE_STATUS_LABELS: Record<NoteStatus, string> = {
  active: 'Активна',
  completed: 'Выполнена',
  overdue: 'Просрочена',
}

export const NOTE_MAX_TEXT_LEN = 2000
