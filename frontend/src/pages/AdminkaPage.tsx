import { useEffect, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  Grid,
  Stack,
  Tab,
  Tabs,
  TextField,
  Typography,
} from '@mui/material'
import {
  fetchDatabaseConfig,
  saveDatabaseConfig,
  testDatabaseConnection,
  type DatabaseConfig,
} from '@/services/config'

type TabId = 'database'

const TABS: { id: TabId; label: string }[] = [
  { id: 'database', label: 'Настройки Базы данных' },
]

// Значения по умолчанию, соответствующие defaultDatabaseConfig на backend.
const DEFAULT_CONFIG: DatabaseConfig = {
  host: 'localhost',
  port: 5432,
  user: 'postgres',
  password: 'postgres',
  dbname: 'bbs-aptcms',
  sslmode: 'disable',
  max_open_conns: 25,
  max_idle_conns: 25,
  conn_max_lifetime: '5m0s',
  conn_max_idle_time: '5m0s',
}

function AdminkaPage() {
  const [activeTab, setActiveTab] = useState<TabId>('database')

  const [form, setForm] = useState<DatabaseConfig>(DEFAULT_CONFIG)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState<string | null>(null)
  const [testResult, setTestResult] = useState<{
    success: boolean
    message: string
  } | null>(null)

  // Загрузка текущей конфигурации БД при монтировании страницы.
  useEffect(() => {
    let cancelled = false

    async function load() {
      setLoading(true)
      setError(null)
      try {
        const cfg = await fetchDatabaseConfig()
        if (!cancelled) {
          setForm(cfg)
        }
      } catch (err) {
        if (!cancelled) {
          const message =
            err instanceof Error
              ? err.message
              : 'Не удалось загрузить конфигурацию БД'
          setError(message)
        }
      } finally {
        if (!cancelled) {
          setLoading(false)
        }
      }
    }

    load()

    return () => {
      cancelled = true
    }
  }, [])

  const handleChange = (
    field: keyof DatabaseConfig,
    value: string | number,
  ) => {
    setForm((prev) => ({ ...prev, [field]: value }))
  }

  const handleSave = async () => {
    setSaving(true)
    setError(null)
    setSuccess(null)
    try {
      await saveDatabaseConfig(form)
      setSuccess('Конфигурация БД успешно сохранена')
    } catch (err) {
      const message =
        err instanceof Error
          ? err.message
          : 'Не удалось сохранить конфигурацию БД'
      setError(message)
    } finally {
      setSaving(false)
    }
  }

  const handleTestConnection = async () => {
    setTesting(true)
    setTestResult(null)
    setError(null)
    setSuccess(null)
    try {
      const result = await testDatabaseConnection(form)
      setTestResult(result)
    } catch (err) {
      const message =
        err instanceof Error
          ? err.message
          : 'Не удалось проверить соединение с БД'
      setTestResult({ success: false, message })
    } finally {
      setTesting(false)
    }
  }

  // Кнопка «Тестовое Соединение» активна только при заполненных полях
  // подключения (host, user, dbname).
  const isFormComplete =
    form.host.trim() !== '' &&
    form.user.trim() !== '' &&
    form.dbname.trim() !== ''

  return (
    <Box component="section" sx={{ p: 3 }}>
      <Typography variant="h4" component="h1" gutterBottom>
        Админка
      </Typography>

      {/* Закладки */}
      <Tabs
        value={activeTab}
        onChange={(_e, value: TabId) => setActiveTab(value)}
        sx={{ mb: 3 }}
      >
        {TABS.map((tab) => (
          <Tab key={tab.id} label={tab.label} value={tab.id} />
        ))}
      </Tabs>

      {/* Содержимое закладки "Настройки Базы данных" */}
      {activeTab === 'database' && (
        <Box role="tabpanel">
          <Typography variant="h6" component="h2" gutterBottom>
            Настройки Базы данных
          </Typography>
          <Typography variant="body2" sx={{ mb: 2 }}>
            Укажите параметры подключения к PostgreSQL. После нажатия кнопки
            «Сохранить» конфигурация будет записана в файл{' '}
            <code>{'<домашняя папка>'}/BBS-APTCMS/config.json</code>.
          </Typography>

          {loading ? (
            <Stack direction="row" spacing={2} sx={{ my: 2, alignItems: 'center' }}>
              <CircularProgress size={20} />
              <Typography variant="body2">Загрузка конфигурации…</Typography>
            </Stack>
          ) : (
            <Box>
              <Grid container spacing={2} sx={{ mb: 3 }}>
                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="Host"
                    value={form.host}
                    onChange={(e) => handleChange('host', e.target.value)}
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="Port"
                    type="number"
                    value={form.port}
                    onChange={(e) =>
                      handleChange('port', Number(e.target.value))
                    }
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="User"
                    value={form.user}
                    onChange={(e) => handleChange('user', e.target.value)}
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="Password"
                    type="password"
                    value={form.password}
                    onChange={(e) => handleChange('password', e.target.value)}
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="DB Name"
                    value={form.dbname}
                    onChange={(e) => handleChange('dbname', e.target.value)}
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="SSL Mode"
                    value={form.sslmode}
                    onChange={(e) => handleChange('sslmode', e.target.value)}
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="Max Open Conns"
                    type="number"
                    value={form.max_open_conns}
                    onChange={(e) =>
                      handleChange('max_open_conns', Number(e.target.value))
                    }
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="Max Idle Conns"
                    type="number"
                    value={form.max_idle_conns}
                    onChange={(e) =>
                      handleChange('max_idle_conns', Number(e.target.value))
                    }
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="Conn Max Lifetime"
                    value={form.conn_max_lifetime}
                    onChange={(e) =>
                      handleChange('conn_max_lifetime', e.target.value)
                    }
                    fullWidth
                  />
                </Grid>

                <Grid size={{ xs: 12, sm: 6, md: 4 }}>
                  <TextField
                    label="Conn Max Idle Time"
                    value={form.conn_max_idle_time}
                    onChange={(e) =>
                      handleChange('conn_max_idle_time', e.target.value)
                    }
                    fullWidth
                  />
                </Grid>
              </Grid>

              <Stack direction="row" spacing={2} sx={{ mb: 2 }}>
                <Button
                  variant="contained"
                  onClick={handleSave}
                  disabled={saving}
                >
                  {saving ? 'Сохранение…' : 'Сохранить'}
                </Button>
                <Button
                  variant="outlined"
                  onClick={handleTestConnection}
                  disabled={testing || !isFormComplete}
                >
                  {testing ? 'Проверка…' : 'Тестовое Соединение'}
                </Button>
              </Stack>

              {error && <Alert severity="error" sx={{ mb: 1 }}>{error}</Alert>}
              {success && (
                <Alert severity="success" sx={{ mb: 1 }}>{success}</Alert>
              )}
              {testResult && (
                <Alert
                  severity={testResult.success ? 'success' : 'error'}
                  sx={{ mb: 1 }}
                >
                  {testResult.success ? 'Удалось. ' : 'Не удалось. '}
                  {testResult.message}
                </Alert>
              )}
            </Box>
          )}
        </Box>
      )}
    </Box>
  )
}

export default AdminkaPage