/**
 * Типы раздела «Сотрудники» (п. 4.2.3).
 * Соответствуют DTO бэкенда (backend/internal/hr/model.go).
 */

export type EmployeeStatus = 'active' | 'archived' | 'dismissed'

export interface EmployeeListItem {
  id: string
  fullName: string
  tabNumber: string
  position: string
  department: string
  hireDate: string
  phone: string
  email: string
  photoUrl?: string
  status: EmployeeStatus
  archivedAt?: string
  dismissedAt?: string
}

export interface EmployeeListResponse {
  items: EmployeeListItem[]
  total: number
  page: number
  pageSize: number
}

export interface EmployeeStats {
  total: number
  active: number
  archived: number
  dismissedLast90d: number
}

export interface EmployeeCard {
  id: string
  fullName: string
  tabNumber: string
  positionId: string
  position: string
  departmentId: string
  department: string
  hireDate: string
  phone: string
  email: string
  photoUrl?: string
  jobInstructionUrl?: string
  employmentContractUrl?: string
  status: EmployeeStatus
  statusReason?: string
  archivedAt?: string
  dismissedAt?: string
  createdAt: string
  updatedAt: string
}

export interface EmployeeCreateRequest {
  fullName: string
  tabNumber: string
  /** Либо выбранная должность из справочника… */
  positionId?: string
  /** …либо новая, введённая вручную. */
  positionName?: string
  departmentId: string
  /** Формат YYYY-MM-DD. */
  hireDate: string
  phone: string
  email?: string
}

export interface EmployeeFilters {
  search?: string
  departmentId?: string
  positionId?: string
  status?: EmployeeStatus | ''
  page?: number
  pageSize?: number
}

export interface PositionOption {
  id: string
  name: string
}

export interface DepartmentOption {
  id: string
  name: string
  depth: number
}

export interface EmployeeUpdateRequest {
  fullName: string
  tabNumber: string
  /** Либо выбранная должность из справочника… */
  positionId?: string
  /** …либо новая, введённая вручную. */
  positionName?: string
  departmentId: string
  /** Формат YYYY-MM-DD. */
  hireDate: string
  phone: string
  email?: string
}

export interface EmployeeStatusHistoryItem {
  id: number
  oldStatus: EmployeeStatus
  newStatus: EmployeeStatus
  reason?: string
  changedAt: string
}

export type EmployeeDocumentKind = 'job_instruction' | 'employment_contract'

export interface EmployeeDocumentInfo {
  kind: EmployeeDocumentKind
  fileName: string
  fileSizeBytes: number
  mimeType: string
  uploadedAt?: string
}

export const EMPLOYEE_DOCUMENT_LABELS: Record<EmployeeDocumentKind, string> = {
  job_instruction: 'Должностная инструкция',
  employment_contract: 'Трудовой договор (скан)',
}

export const EMPLOYEE_DOCUMENT_ACCEPT = '.pdf,.jpg,.jpeg,.png'

export const EMPLOYEE_DOCUMENT_MAX_MB = 10

export const EMPLOYEE_STATUS_LABELS: Record<EmployeeStatus, string> = {
  active: 'Активен',
  archived: 'В архиве',
  dismissed: 'Уволен',
}
