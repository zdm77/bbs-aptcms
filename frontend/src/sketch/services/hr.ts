/**
 * Клиент API раздела «Сотрудники» (п. 4.2.3).
 */
import { apiClient } from '@/services/api'
import type {
  DepartmentOption,
  EmployeeCard,
  EmployeeDocumentInfo,
  EmployeeDocumentKind,
  EmployeeCreateRequest,
  EmployeeFilters,
  EmployeeListResponse,
  EmployeeStats,
  EmployeeStatus,
  EmployeeStatusHistoryItem,
  EmployeeUpdateRequest,
  PositionOption,
} from '../pages/employees/types'

export async function fetchEmployees(filters: EmployeeFilters): Promise<EmployeeListResponse> {
  const params: Record<string, string | number> = {
    page: filters.page ?? 1,
    pageSize: filters.pageSize ?? 20,
  }
  if (filters.search) params.search = filters.search
  if (filters.departmentId) params.departmentId = filters.departmentId
  if (filters.positionId) params.positionId = filters.positionId
  if (filters.status) params.status = filters.status

  const { data } = await apiClient.get<EmployeeListResponse>('/hr/employees', { params })
  return data
}

export async function fetchEmployeeStats(): Promise<EmployeeStats> {
  const { data } = await apiClient.get<EmployeeStats>('/hr/employees/stats')
  return data
}

export async function fetchEmployee(id: string): Promise<EmployeeCard> {
  const { data } = await apiClient.get<EmployeeCard>(`/hr/employees/${id}`)
  return data
}

export async function createEmployee(payload: EmployeeCreateRequest): Promise<EmployeeCard> {
  const { data } = await apiClient.post<EmployeeCard>('/hr/employees', payload)
  return data
}

export async function updateEmployee(id: string, payload: EmployeeUpdateRequest): Promise<EmployeeCard> {
  const { data } = await apiClient.patch<EmployeeCard>(`/hr/employees/${id}`, payload)
  return data
}

export async function fetchEmployeeStatusHistory(
  id: string,
): Promise<EmployeeStatusHistoryItem[]> {
  const { data } = await apiClient.get<EmployeeStatusHistoryItem[]>(`/hr/employees/${id}/history`)
  return data ?? []
}

export async function changeEmployeeStatus(
  id: string,
  status: EmployeeStatus,
  reason?: string,
): Promise<EmployeeCard> {
  const { data } = await apiClient.patch<EmployeeCard>(`/hr/employees/${id}/status`, {
    status,
    reason: reason ?? '',
  })
  return data
}

export async function fetchPositions(): Promise<PositionOption[]> {
  const { data } = await apiClient.get<PositionOption[]>('/hr/positions')
  return data ?? []
}

export async function fetchHrDepartments(): Promise<DepartmentOption[]> {
  const { data } = await apiClient.get<DepartmentOption[]>('/hr/departments')
  return data ?? []
}

// ─────────────────────────────────────────────────────────────────────────
// Документы сотрудника (п. 4.2.3, макет Б.7)
// ─────────────────────────────────────────────────────────────────────────

export async function uploadEmployeeDocument(
  id: string,
  kind: EmployeeDocumentKind,
  file: File,
): Promise<EmployeeDocumentInfo> {
  const formData = new FormData()
  formData.append('file', file)
  formData.append('kind', kind)
  const { data } = await apiClient.post<EmployeeDocumentInfo>(
    `/hr/employees/${id}/documents`,
    formData,
    { headers: { 'Content-Type': 'multipart/form-data' } },
  )
  return data
}

export async function downloadEmployeeDocument(
  id: string,
  kind: EmployeeDocumentKind,
): Promise<Blob> {
  const resp = await apiClient.get(`/hr/employees/${id}/documents/${kind}`, {
    responseType: 'blob',
  })
  return resp.data
}

export async function deleteEmployeeDocument(
  id: string,
  kind: EmployeeDocumentKind,
): Promise<void> {
  await apiClient.delete(`/hr/employees/${id}/documents/${kind}`)
}
