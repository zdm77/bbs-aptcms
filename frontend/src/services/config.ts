import { get, post } from './api'

/**
 * Конфигурация базы данных, соответствующая структуре DatabaseConfig
 * на backend (backend/internal/config/config.go).
 */
export interface DatabaseConfig {
  host: string
  port: number
  user: string
  password: string
  dbname: string
  sslmode: string

  // Параметры пула соединений.
  max_open_conns: number
  max_idle_conns: number
  conn_max_lifetime: string
  conn_max_idle_time: string
}

export interface SaveConfigResponse {
  message: string
}

export interface TestConnectionResponse {
  success: boolean
  message: string
}

/**
 * Загружает текущую конфигурацию БД с backend.
 */
export async function fetchDatabaseConfig(): Promise<DatabaseConfig> {
  return get<DatabaseConfig>('/config/database')
}

/**
 * Сохраняет конфигурацию БД в JSON-файл
 * <домашняя папка пользователя>/BBS-APTCMS/config.json.
 */
export async function saveDatabaseConfig(
  cfg: DatabaseConfig,
): Promise<SaveConfigResponse> {
  return post<SaveConfigResponse>('/config/database', cfg)
}

/**
 * Проверяет возможность подключения к БД с указанной конфигурацией
 * без сохранения её в файл. Возвращает success:true/false.
 */
export async function testDatabaseConnection(
  cfg: DatabaseConfig,
): Promise<TestConnectionResponse> {
  return post<TestConnectionResponse>('/config/database/test', cfg)
}