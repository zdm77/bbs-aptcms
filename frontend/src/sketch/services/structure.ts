/**
 * Клиент API раздела «Оргструктура» (п. 4.2.2).
 */
import { apiClient } from '@/services/api'
import type {
  DepartmentCreateRequest,
  DepartmentDetails,
  DepartmentNode,
  DepartmentUpdateRequest,
} from '../pages/structure/types'

export async function fetchTree(): Promise<DepartmentNode[]> {
  const { data } = await apiClient.get<DepartmentNode[]>('/hr/structure')
  return data ?? []
}

export async function fetchDepartmentDetails(id: string): Promise<DepartmentDetails> {
  const { data } = await apiClient.get<DepartmentDetails>(`/hr/structure/${id}`)
  return data
}

export async function createDepartment(payload: DepartmentCreateRequest): Promise<DepartmentNode> {
  const { data } = await apiClient.post<DepartmentNode>('/hr/structure', payload)
  return data
}

export async function updateDepartment(
  id: string,
  payload: DepartmentUpdateRequest,
): Promise<DepartmentNode> {
  const { data } = await apiClient.patch<DepartmentNode>(`/hr/structure/${id}`, payload)
  return data
}

export async function moveDepartment(id: string, parentId: string | null): Promise<DepartmentNode> {
  const { data } = await apiClient.patch<DepartmentNode>(`/hr/structure/${id}/move`, { parentId })
  return data
}

export async function deleteDepartment(id: string): Promise<void> {
  await apiClient.delete(`/hr/structure/${id}`)
}

// ─────────────────────────────────────────────────────────────────────────
// Документы подразделения (п. 4.2.2)
// ─────────────────────────────────────────────────────────────────────────

export interface DepartmentDocument {
  id: string
  departmentId: string
  fileName: string
  fileSizeBytes: number
  mimeType: string
  uploadedBy: string
  uploadedAt: string
}

export async function fetchDepartmentDocuments(departmentId: string): Promise<DepartmentDocument[]> {
  const { data } = await apiClient.get<DepartmentDocument[]>(
    `/hr/structure/${departmentId}/documents`,
  )
  return data ?? []
}

export async function uploadDepartmentDocument(
  departmentId: string,
  file: File,
): Promise<DepartmentDocument> {
  const formData = new FormData()
  formData.append('file', file)
  const { data } = await apiClient.post<DepartmentDocument>(
    `/hr/structure/${departmentId}/documents`,
    formData,
    { headers: { 'Content-Type': 'multipart/form-data' } },
  )
  return data
}

export async function downloadDepartmentDocument(
  departmentId: string,
  docId: string,
): Promise<Blob> {
  const resp = await apiClient.get(`/hr/structure/${departmentId}/documents/${docId}`, {
    responseType: 'blob',
  })
  return resp.data
}

export async function deleteDepartmentDocument(
  departmentId: string,
  docId: string,
): Promise<void> {
  await apiClient.delete(`/hr/structure/${departmentId}/documents/${docId}`)
}

/** Человекочитаемый размер файла: КБ / МБ. */
export function formatFileSize(bytes: number): string {
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} МБ`
  if (bytes >= 1024) return `${Math.round(bytes / 1024)} КБ`
  return `${bytes} Б`
}

/** Расширение файла в верхнем регистре для значка документа. */
export function fileExtFor(name: string): string {
  return name.split('.').pop()?.toUpperCase() ?? 'FILE'
}
