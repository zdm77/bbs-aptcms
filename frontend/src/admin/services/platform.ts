/**
 * Клиент API администрирования платформы.
 *
 * Отдельный экземпляр axios и отдельный ключ хранения токена: сессия
 * оператора не должна смешиваться с сессией арендатора. Токены разных
 * контуров подписаны разными секретами и всё равно не подойдут друг другу.
 */
import axios, { type AxiosInstance } from 'axios'

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '/api'

export const ADMIN_TOKEN_KEY = 'platform_access_token'
export const ADMIN_OPERATOR_KEY = 'platform_operator'

export const adminClient: AxiosInstance = axios.create({
  baseURL: `${API_BASE_URL}/platform`,
  headers: { 'Content-Type': 'application/json' },
  timeout: 20000,
})

adminClient.interceptors.request.use((config) => {
  const token = localStorage.getItem(ADMIN_TOKEN_KEY)
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

adminClient.interceptors.response.use(
  (r) => r,
  (error) => {
    if (error.response?.status === 401) {
      localStorage.removeItem(ADMIN_TOKEN_KEY)
      localStorage.removeItem(ADMIN_OPERATOR_KEY)
      window.dispatchEvent(new CustomEvent('bbs-aptcms:admin-session-expired'))
    }
    return Promise.reject({
      status: error.response?.status ?? 0,
      message:
        error.response?.data?.error ??
        error.response?.data?.message ??
        error.message ??
        'Неизвестная ошибка',
    })
  },
)

export function adminError(err: unknown, fallback = 'Не удалось выполнить операцию'): string {
  if (err && typeof err === 'object' && 'message' in err) {
    const m = (err as { message?: string }).message
    if (m) return m
  }
  return fallback
}

// ─────────────────────────────────────────────────────────────────────────
// Типы
// ─────────────────────────────────────────────────────────────────────────

export type OperatorRole = 'superadmin' | 'support' | 'readonly'

export interface Operator {
  id: string
  email: string
  fullName?: string
  role: OperatorRole
}

export interface EnterpriseListItem {
  id: string
  name: string
  inn: string
  contactEmail?: string
  registrationDate: string
  trialEndsAt?: string
  userCount: number
  employeeCount: number
  departmentCount: number
}

export interface EnterpriseDetails {
  id: string
  name: string
  inn: string
  ogrn: string
  legalAddress: string
  industry: string
  contactPersonName: string
  contactPhone: string
  contactEmail: string
  timezone: string
  language: string
  registrationDate: string
  trialEndsAt?: string
  tariffName?: string
  userCount: number
  employeeCount: number
  departmentCount: number
}

export interface EnterpriseUpdateRequest {
  name: string
  ogrn: string
  legalAddress: string
  industry: string
  contactPersonName: string
  contactPhone: string
  contactEmail: string
}

export interface AdminEmployee {
  id: string
  fullName: string
  tabNumber: string
  phone: string
  email: string
  position: string
  positionId: string
  department: string
  departmentId: string
  hireDate: string
  status: 'active' | 'archived' | 'dismissed'
  accountId?: string
  accountEmail?: string
  accountRole?: string
}

export interface AdminEmployeeUpdate {
  fullName: string
  tabNumber: string
  phone: string
  email: string
  positionId?: string
  positionName?: string
  departmentId: string
  hireDate: string
  status: string
}

export interface AdminUser {
  id: string
  email: string
  fullName?: string
  role: string
  status: string
  twoFAEnabled: boolean
  department?: string
  employeeId?: string
  invitedAt?: string
  inviteExpires?: string
  createdAt: string
}

export interface AdminDepartment {
  id: string
  name: string
  depth: number
}

export interface DeleteReport {
  deleted: Record<string, number>
}

// ─────────────────────────────────────────────────────────────────────────
// Вызовы
// ─────────────────────────────────────────────────────────────────────────

export async function fetchBootstrapStatus(): Promise<{ needsSetup: boolean }> {
  const { data } = await adminClient.get<{ needsSetup: boolean }>('/bootstrap')
  return data
}

export async function bootstrapOperator(payload: {
  email: string
  password: string
  fullName?: string
}): Promise<{ accessToken: string; operator: Operator }> {
  const { data } = await adminClient.post('/bootstrap', payload)
  return data
}

export async function loginOperator(payload: {
  email: string
  password: string
}): Promise<{ accessToken: string; operator: Operator }> {
  const { data } = await adminClient.post('/login', payload)
  return data
}

export async function fetchEnterprises(search: string): Promise<EnterpriseListItem[]> {
  const { data } = await adminClient.get<EnterpriseListItem[]>('/enterprises', {
    params: search ? { search } : undefined,
  })
  return data ?? []
}

export async function fetchEnterprise(id: string): Promise<EnterpriseDetails> {
  const { data } = await adminClient.get<EnterpriseDetails>(`/enterprises/${id}`)
  return data
}

export async function saveEnterprise(
  id: string,
  payload: EnterpriseUpdateRequest,
): Promise<EnterpriseDetails> {
  const { data } = await adminClient.patch<EnterpriseDetails>(`/enterprises/${id}`, payload)
  return data
}

export async function purgeEnterprise(id: string): Promise<DeleteReport> {
  const { data } = await adminClient.delete<DeleteReport>(`/enterprises/${id}`)
  return data
}

export async function fetchAdminEmployees(enterpriseId: string): Promise<AdminEmployee[]> {
  const { data } = await adminClient.get<AdminEmployee[]>(`/enterprises/${enterpriseId}/employees`)
  return data ?? []
}

export async function fetchAdminDepartments(enterpriseId: string): Promise<AdminDepartment[]> {
  const { data } = await adminClient.get<AdminDepartment[]>(
    `/enterprises/${enterpriseId}/departments`,
  )
  return data ?? []
}

export async function fetchAdminUsers(enterpriseId: string): Promise<AdminUser[]> {
  const { data } = await adminClient.get<AdminUser[]>(`/enterprises/${enterpriseId}/users`)
  return data ?? []
}

export async function saveAdminEmployee(id: string, payload: AdminEmployeeUpdate): Promise<void> {
  await adminClient.patch(`/employees/${id}`, payload)
}

export async function purgeEmployee(id: string): Promise<DeleteReport> {
  const { data } = await adminClient.delete<DeleteReport>(`/employees/${id}`)
  return data
}

export async function resetUserPassword(userId: string, password: string): Promise<void> {
  await adminClient.post(`/users/${userId}/password`, { password })
}

export async function purgeUser(userId: string): Promise<void> {
  await adminClient.delete(`/users/${userId}`)
}

// ─────────────────────────────────────────────────────────────────────────
// Настройки продукта
// ─────────────────────────────────────────────────────────────────────────

export interface SettingItem {
  key: string
  /** Для секретных настроек всегда пусто — сервер не отдаёт значение. */
  value: string
  category: string
  label: string
  description?: string
  valueType: 'string' | 'bool' | 'int' | 'select'
  isSecret: boolean
  isSet: boolean
  /** Последние символы секрета, чтобы отличить один ключ от другого. */
  hint?: string
  sortOrder: number
  updatedAt: string
  /** Допустимые значения для valueType === 'select'. */
  options?: string[]
}

export async function fetchSettings(category: string): Promise<SettingItem[]> {
  const { data } = await adminClient.get<SettingItem[]>('/settings', {
    params: category ? { category } : undefined,
  })
  return data ?? []
}

export async function saveSettings(
  category: string,
  values: Record<string, string>,
): Promise<SettingItem[]> {
  const { data } = await adminClient.put<SettingItem[]>(
    '/settings',
    { values },
    { params: category ? { category } : undefined },
  )
  return data ?? []
}

export async function clearSetting(key: string): Promise<void> {
  await adminClient.delete(`/settings/${key}`)
}

// ─────────────────────────────────────────────────────────────────────────
// Конфигурация сервера (раздел «Сервер»)
// ─────────────────────────────────────────────────────────────────────────

export interface DbPoolConfig {
  max_open_conns: number
  max_idle_conns: number
  conn_max_lifetime: string
  conn_max_idle_time: string
}

export interface DatabaseServerConfig extends DbPoolConfig {
  host: string
  port: number
  user: string
  password: string
  dbname: string
  sslmode: string
}

export interface WebServerConfig {
  // JSON-поле называется server_port
  server_port: string
}

export interface SmtpServerConfig {
  host: string
  port: number
  user: string
  password: string
  from: string
}

export interface ServerConfig {
  configPath: string
  database: DatabaseServerConfig
  server: WebServerConfig
  smtp: SmtpServerConfig
}

export interface ServerConfigUpdate {
  database?: DatabaseServerConfig
  server?: WebServerConfig
  smtp?: SmtpServerConfig
}

export async function fetchServerConfig(): Promise<ServerConfig> {
  const { data } = await adminClient.get<ServerConfig>('/server-config')
  return data
}

export async function saveServerConfig(payload: ServerConfigUpdate): Promise<void> {
  await adminClient.post('/server-config', payload)
}

// ─────────────────────────────────────────────────────────────────────────
// Журнал сервера (runtime-логи, файлы по дням)
// ─────────────────────────────────────────────────────────────────────────

/** Дневной файл журнала: дата из имени файла, размер и число строк. */
export interface LogDay {
  date: string // YYYY-MM-DD
  fileName: string
  size: number
  lines: number
}

/** Одна распарсенная строка журнала. */
export interface LogEntry {
  time: string
  level: string // DEBUG|INFO|WARN|ERROR
  msg: string
  attrs: Record<string, unknown>
}

export interface LogDayResponse {
  date: string
  entries: LogEntry[]
  pagination: { offset: number; limit: number; total: number }
}

export async function fetchLogDays(): Promise<LogDay[]> {
  const { data } = await adminClient.get<LogDay[]>('/logs')
  return data ?? []
}

export async function fetchLogDay(
  date: string,
  params?: { level?: string; offset?: number; limit?: number },
): Promise<LogDayResponse> {
  const { data } = await adminClient.get<LogDayResponse>(`/logs/${date}`, { params })
  return data
}

export interface LogResolvedUser {
  email: string
  role: string
  status: string
}

export async function resolveLogRefs(payload: {
  userIds?: string[]
  enterpriseIds?: string[]
}): Promise<{ users: Record<string, LogResolvedUser>; enterprises: Record<string, string> }> {
  const { data } = await adminClient.post('/logs/resolve', {
    userIds: payload.userIds ?? [],
    enterpriseIds: payload.enterpriseIds ?? [],
  })
  return { users: data.users ?? {}, enterprises: data.enterprises ?? {} }
}
