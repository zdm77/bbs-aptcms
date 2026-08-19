import axios, { AxiosError, type AxiosInstance, type InternalAxiosRequestConfig } from 'axios'
import type { ApiError } from '@/types/api'

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '/api'

/**
 * Настроенный экземпляр axios для работы с backend API.
 * Автоматически добавляет базовый URL и обрабатывает ошибки.
 */
export const apiClient: AxiosInstance = axios.create({
  baseURL: API_BASE_URL,
  headers: {
    'Content-Type': 'application/json',
  },
  timeout: 15000,
})

// Интерцептор запросов: добавление токена авторизации при наличии
apiClient.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const token = localStorage.getItem('access_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// Интерцептор ответов: нормализация ошибок + refresh при 401
apiClient.interceptors.response.use(
  (response) => response,
  async (error: AxiosError<ApiError & { error?: string }>) => {
    const originalRequest = error.config as InternalAxiosRequestConfig & { _retry?: boolean }

    // Если 401, есть refresh_token и это не повторная попытка
    if (error.response?.status === 401 && !originalRequest._retry) {
      const refreshToken = localStorage.getItem('refresh_token')
      if (refreshToken) {
        originalRequest._retry = true
        try {
          // Создаём чистый запрос без интерцепторов
          const refreshResp = await axios.post(
            `${API_BASE_URL}/auth/refresh`,
            { refresh_token: refreshToken },
            { headers: { 'Content-Type': 'application/json' } },
          )

          if (refreshResp.data.access_token && refreshResp.data.refresh_token) {
            localStorage.setItem('access_token', refreshResp.data.access_token)
            localStorage.setItem('refresh_token', refreshResp.data.refresh_token)
            originalRequest.headers.Authorization = `Bearer ${refreshResp.data.access_token}`
            return apiClient(originalRequest)
          }
        } catch {
          // Не удалось обновить токен — чистим хранилище и шлём событие
          localStorage.removeItem('access_token')
          localStorage.removeItem('refresh_token')
          localStorage.removeItem('sketch_auth_user')
          window.dispatchEvent(new CustomEvent('bbs-aptcms:session-expired'))
        }
      }
    }

    // Бэкенд отдаёт ошибки в поле "error" (gin.H{"error": ...}),
    // поэтому читаем его в первую очередь, иначе текст ошибки теряется
    // и до пользователя доходит только техническое сообщение axios.
    const apiError: ApiError = {
      status: error.response?.status ?? 0,
      message:
        error.response?.data?.error ??
        error.response?.data?.message ??
        error.message ??
        'Произошла неизвестная ошибка',
      errors: error.response?.data?.errors,
    }
    return Promise.reject(apiError)
  },
)

/**
 * Универсальная функция для выполнения GET-запросов.
 */
export async function get<T>(url: string, params?: Record<string, unknown>): Promise<T> {
  const response = await apiClient.get<T>(url, { params })
  return response.data
}

/**
 * Универсальная функция для выполнения POST-запросов.
 */
export async function post<T>(url: string, data?: unknown): Promise<T> {
  const response = await apiClient.post<T>(url, data)
  return response.data
}

/**
 * Универсальная функция для выполнения PUT-запросов.
 */
export async function put<T>(url: string, data?: unknown): Promise<T> {
  const response = await apiClient.put<T>(url, data)
  return response.data
}

/**
 * Универсальная функция для выполнения DELETE-запросов.
 */
export async function del<T>(url: string): Promise<T> {
  const response = await apiClient.delete<T>(url)
  return response.data
}
