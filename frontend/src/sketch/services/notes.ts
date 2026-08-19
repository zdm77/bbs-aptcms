/**
 * Клиент API раздела «Заметки и напоминания кадровика» (п. 4.2.3.1).
 */
import { apiClient } from '@/services/api'
import type { Note, NoteFilters, NotePayload } from '../pages/notes/types'

export async function fetchNotes(filters: NoteFilters = {}): Promise<Note[]> {
  const params: Record<string, string> = {}
  if (filters.text) params.text = filters.text
  if (filters.employeeId) params.employeeId = filters.employeeId
  if (filters.departmentId) params.departmentId = filters.departmentId
  if (filters.authorId) params.authorId = filters.authorId
  const { data } = await apiClient.get<Note[]>('/hr/notes', { params })
  return data ?? []
}

export async function createNote(payload: NotePayload): Promise<Note> {
  const { data } = await apiClient.post<Note>('/hr/notes', payload)
  return data
}

export async function updateNote(id: string, payload: NotePayload): Promise<Note> {
  const { data } = await apiClient.patch<Note>(`/hr/notes/${id}`, payload)
  return data
}

export async function completeNote(id: string): Promise<Note> {
  const { data } = await apiClient.patch<Note>(`/hr/notes/${id}/complete`, { status: 'completed' })
  return data
}

export async function deleteNote(id: string): Promise<void> {
  await apiClient.delete(`/hr/notes/${id}`)
}
