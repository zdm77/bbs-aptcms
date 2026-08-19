import { useCallback, useEffect, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  MenuItem,
  Paper,
  TextField,
  Typography,
} from '@mui/material'
import { useAdminAuth } from '../context/AdminAuthContext'
import {
  adminError,
  fetchServerConfig,
  fetchSettings,
  saveServerConfig,
  saveSettings,
  type ServerConfig,
} from '../services/platform'

interface ServerDraft {
  host: string
  port: string
  user: string
  password: string
  dbname: string
  sslmode: string
  maxOpenConns: string
  maxIdleConns: string
  connMaxLifetime: string
  connMaxIdleTime: string
  webPort: string
  smtpHost: string
  smtpPort: string
  smtpUser: string
  smtpPassword: string
  smtpFrom: string
  configPath: string
  /** Уровень журналирования (debug|info|warn|error) — из platform.settings. */
  logLevel: string
  /** Каталог файлов журнала — из platform.settings (пусто = по умолчанию). */
  logPath: string
}

function emptyDraft(): ServerDraft {
  return {
    host: '',
    port: '',
    user: '',
    password: '',
    dbname: '',
    sslmode: '',
    maxOpenConns: '',
    maxIdleConns: '',
    connMaxLifetime: '',
    connMaxIdleTime: '',
    webPort: '',
    smtpHost: '',
    smtpPort: '',
    smtpUser: '',
    smtpPassword: '',
    smtpFrom: '',
    configPath: '',
    logLevel: 'error',
    logPath: '',
  }
}

function toDraft(cfg: ServerConfig): ServerDraft {
  return {
    host: cfg.database.host,
    port: String(cfg.database.port),
    user: cfg.database.user,
    password: cfg.database.password,
    dbname: cfg.database.dbname,
    sslmode: cfg.database.sslmode,
    maxOpenConns: String(cfg.database.max_open_conns),
    maxIdleConns: String(cfg.database.max_idle_conns),
    connMaxLifetime: cfg.database.conn_max_lifetime,
    connMaxIdleTime: cfg.database.conn_max_idle_time,
    webPort: cfg.server.server_port.replace(/^:/, ''),
    smtpHost: cfg.smtp.host,
    smtpPort: String(cfg.smtp.port),
    smtpUser: cfg.smtp.user,
    smtpPassword: cfg.smtp.password,
    smtpFrom: cfg.smtp.from,
    configPath: cfg.configPath,
    logLevel: 'error',
    logPath: '',
  }
}

// Основные поля подключения к БД, выносимые в первый блок формы.
const DB_FIELDS: { key: keyof ServerDraft; label: string; help?: string }[] = [
  { key: 'host', label: 'Хост' },
  { key: 'port', label: 'Порт' },
  { key: 'dbname', label: 'Имя базы данных' },
  { key: 'user', label: 'Пользователь' },
]

function ServerSettingsPanel() {
  const { operator } = useAdminAuth()
  // Конфигурация сервера — критична, изменяют только суперадминистраторы.
  const canEdit = operator?.role === 'superadmin'

  const [loaded, setLoaded] = useState(false)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState<ServerDraft>(emptyDraft())
  const [draft, setDraft] = useState<ServerDraft>(emptyDraft())
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const cfg = await fetchServerConfig()
      const d = toDraft(cfg)
      // Настройки журнала лежат в platform.settings, а не в config.json.
      // Читаем их отдельно; недоступность не критична для загрузки конфигурации.
      try {
        for (const it of await fetchSettings('logging')) {
          if (it.key === 'logging.level') d.logLevel = it.isSecret ? '' : it.value
          else if (it.key === 'logging.path') d.logPath = it.value
        }
      } catch {
        // настройки журнала не загрузились — оставляем значения по умолчанию
      }
      setDraft(d)
      setSaved(d)
      setLoaded(true)
    } catch (err) {
      setError(adminError(err, 'Не удалось загрузить конфигурацию сервера'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const set = (key: keyof ServerDraft, value: string) =>
    setDraft((prev) => ({ ...prev, [key]: value }))

  const EDITED_KEYS: (keyof ServerDraft)[] = [
    ...DB_FIELDS.map((f) => f.key),
    'password',
    'maxOpenConns',
    'maxIdleConns',
    'connMaxLifetime',
    'connMaxIdleTime',
    'sslmode',
    'webPort',
    'smtpHost',
    'smtpPort',
    'smtpUser',
    'smtpPassword',
    'smtpFrom',
    'logLevel',
    'logPath',
  ]

  const dirty = EDITED_KEYS.some((k) => (draft[k] ?? '') !== (saved[k] ?? ''))

  const handleSaveAll = async () => {
    setSaving(true)
    setError(null)
    setNotice(null)
    try {
      await saveServerConfig({
        database: {
          host: draft.host,
          port: Number(draft.port),
          user: draft.user,
          password: draft.password,
          dbname: draft.dbname,
          sslmode: draft.sslmode,
          max_open_conns: Number(draft.maxOpenConns),
          max_idle_conns: Number(draft.maxIdleConns),
          conn_max_lifetime: draft.connMaxLifetime,
          conn_max_idle_time: draft.connMaxIdleTime,
        },
        server: { server_port: draft.webPort },
        smtp: {
          host: draft.smtpHost,
          port: Number(draft.smtpPort),
          user: draft.smtpUser,
          password: draft.smtpPassword,
          from: draft.smtpFrom,
        },
      })
      await saveSettings('logging', {
        'logging.level': draft.logLevel,
        'logging.path': draft.logPath,
      })
      setSaved(draft)
      setNotice(
        'Конфигурация сервера сохранена. Для применения порта и БД требуется перезапуск сервера; уровень и путь журнала применяются сразу.',
      )
    } catch (err) {
      setError(adminError(err, 'Не удалось сохранить конфигурацию сервера'))
    } finally {
      setSaving(false)
    }
  }

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box>
      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
      {notice && (
        <Alert severity="info" sx={{ mb: 2 }} onClose={() => setNotice(null)}>
          {notice}
        </Alert>
      )}

      {loaded && (
        <Alert severity="info" sx={{ mb: 2 }}>
          Конфигурация читается из файла <code>{draft.configPath}</code>. Изменения
          сохраняются в этот же файл; перезапуск сервера выполняется вручную.
        </Alert>
      )}

      {canEdit && (
        <Box
          sx={{
            display: 'flex',
            justifyContent: 'flex-end',
            alignItems: 'center',
            mb: 2,
          }}
        >
          <Button
            variant="contained"
            onClick={handleSaveAll}
            disabled={saving || !dirty}
            sx={{ minWidth: 160 }}
          >
            {saving ? 'Сохранение…' : 'Сохранить'}
          </Button>
        </Box>
      )}

      <Box
        sx={{
          display: 'flex',
          flexDirection: { xs: 'column', md: 'row' },
          flexWrap: 'wrap',
          alignItems: 'flex-start',
          gap: 3,
        }}
      >
        {/* Сервер БД */}
        <Paper variant="outlined" sx={{ p: 3, flex: '1 1 260px', minWidth: 0 }}>
          <Typography variant="h6" sx={{ mb: 2 }}>
            Сервер БД
          </Typography>
          <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 2 }}>
            {DB_FIELDS.map((f) => (
              <TextField
                key={f.key}
                size="small"
                label={f.label}
                value={draft[f.key]}
                onChange={(e) => set(f.key, e.target.value)}
                disabled={!canEdit}
              />
            ))}
            <TextField
              size="small"
              label="Пароль"
              type="password"
              value={draft.password}
              onChange={(e) => set('password', e.target.value)}
              disabled={!canEdit}
              sx={{ gridColumn: '1 / -1' }}
            />
          </Box>

          <Typography variant="subtitle2" sx={{ mt: 3, mb: 1.5, color: 'text.secondary' }}>
            Параметры пула соединений
          </Typography>
          <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 2 }}>
            <TextField
              size="small"
              label="Максимум открытых соединений"
              type="number"
              value={draft.maxOpenConns}
              onChange={(e) => set('maxOpenConns', e.target.value)}
              disabled={!canEdit}
            />
            <TextField
              size="small"
              label="Максимум простаивающих соединений"
              type="number"
              value={draft.maxIdleConns}
              onChange={(e) => set('maxIdleConns', e.target.value)}
              disabled={!canEdit}
            />
            <TextField
              size="small"
              label="Максимальное время жизни соединения"
              value={draft.connMaxLifetime}
              onChange={(e) => set('connMaxLifetime', e.target.value)}
              disabled={!canEdit}
              helperText="Формат Go duration, напр. 5m0s"
            />
            <TextField
              size="small"
              label="Максимальное время простоя соединения"
              value={draft.connMaxIdleTime}
              onChange={(e) => set('connMaxIdleTime', e.target.value)}
              disabled={!canEdit}
              helperText="Формат Go duration, напр. 5m0s"
            />
            <TextField
              size="small"
              label="Режим SSL"
              value={draft.sslmode}
              onChange={(e) => set('sslmode', e.target.value)}
              disabled={!canEdit}
              helperText="disable, require, verify-ca, verify-full"
              sx={{ gridColumn: '1 / -1' }}
            />
          </Box>
        </Paper>

        {/* Сервер SMTP */}
        <Paper variant="outlined" sx={{ p: 3, flex: '1 1 280px', minWidth: 0 }}>
          <Typography variant="h6" sx={{ mb: 0.5 }}>
            Сервер SMTP
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            Через этот сервер отправляются исходящие письма приложения.
          </Typography>
          <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 2 }}>
            <TextField
              size="small"
              label="Адрес сервера"
              value={draft.smtpHost}
              onChange={(e) => set('smtpHost', e.target.value)}
              disabled={!canEdit}
              placeholder="smtp.example.com"
            />
            <TextField
              size="small"
              label="Порт"
              type="number"
              value={draft.smtpPort}
              onChange={(e) => set('smtpPort', e.target.value)}
              disabled={!canEdit}
            />
            <TextField
              size="small"
              label="Логин"
              value={draft.smtpUser}
              onChange={(e) => set('smtpUser', e.target.value)}
              disabled={!canEdit}
            />
            <TextField
              size="small"
              label="Пароль"
              type="password"
              value={draft.smtpPassword}
              onChange={(e) => set('smtpPassword', e.target.value)}
              disabled={!canEdit}
            />
            <TextField
              size="small"
              label="Email отправителя"
              value={draft.smtpFrom}
              onChange={(e) => set('smtpFrom', e.target.value)}
              disabled={!canEdit}
              placeholder="no-reply@example.com"
              helperText="Адрес, от имени которого будут идти письма"
              sx={{ gridColumn: '1 / -1' }}
            />
          </Box>
        </Paper>

        {/* Сервер web */}
        <Paper variant="outlined" sx={{ p: 3, flex: '1 1 240px', minWidth: 0 }}>
          <Typography variant="h6" sx={{ mb: 2 }}>
            Сервер web
          </Typography>
          <TextField
            size="small"
            label="Порт"
            value={draft.webPort}
            onChange={(e) => set('webPort', e.target.value)}
            disabled={!canEdit}
            sx={{ maxWidth: 260 }}
          />

          <Typography variant="subtitle2" sx={{ mt: 3, mb: 1, color: 'text.secondary' }}>
            Журналирование
          </Typography>
          <TextField
            select
            size="small"
            fullWidth
            label="Уровень журналирования"
            value={draft.logLevel}
            onChange={(e) => set('logLevel', e.target.value)}
            disabled={!canEdit}
            helperText="Применяется без перезапуска сервера. По умолчанию — только ошибки."
            sx={{ maxWidth: 320 }}
          >
            <MenuItem value="debug">debug</MenuItem>
            <MenuItem value="info">info</MenuItem>
            <MenuItem value="warn">warn</MenuItem>
            <MenuItem value="error">error</MenuItem>
          </TextField>
          <TextField
            size="small"
            fullWidth
            label="Путь к журналу"
            value={draft.logPath}
            onChange={(e) => set('logPath', e.target.value)}
            disabled={!canEdit}
            helperText="Пустое значение — по умолчанию (~/BBS-APTCMS/log). Применяется без перезапуска."
            sx={{ mt: 2, maxWidth: 320 }}
          />
        </Paper>
      </Box>
    </Box>
  )
}

export default ServerSettingsPanel