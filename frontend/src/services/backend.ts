import { post } from './api'

export interface EchoTextResponse {
  message: string
}

/**
 * Отправляет текст на backend. Backend добавляет к тексту префикс
 * "Получено на бек " и возвращает результат.
 */
export async function sendTextToBackend(text: string): Promise<EchoTextResponse> {
  return post<EchoTextResponse>('/echo-text', { text })
}