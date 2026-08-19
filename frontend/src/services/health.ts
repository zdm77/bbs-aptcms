import { get } from './api'

export interface HealthStatus {
  status: string
  version?: string
  uptime?: number
}

/**
 * Проверка доступности backend API.
 */
export async function fetchHealth(): Promise<HealthStatus> {
  return get<HealthStatus>('/health')
}