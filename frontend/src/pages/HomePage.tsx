import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Alert, Box, Button, Paper, TextField, Typography } from '@mui/material'
import { fetchHealth, type HealthStatus } from '@/services/health'

const RESPONSE_STORAGE_KEY = 'backend_response'

function HomePage() {
  const [health, setHealth] = useState<HealthStatus | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [backendResponse, setBackendResponse] = useState<string>(() =>
    localStorage.getItem(RESPONSE_STORAGE_KEY) ?? '',
  )
  const navigate = useNavigate()

  useEffect(() => {
    let mounted = true

    fetchHealth()
      .then((data) => {
        if (mounted) setHealth(data)
      })
      .catch((err: { message?: string }) => {
        if (mounted) setError(err.message ?? 'Не удалось подключиться к API')
      })
      .finally(() => {
        if (mounted) setLoading(false)
      })

    return () => {
      mounted = false
    }
  }, [])

  // Обновляем поле «ответ с бека» при возврате на страницу.
  useEffect(() => {
    const syncResponse = () => {
      setBackendResponse(localStorage.getItem(RESPONSE_STORAGE_KEY) ?? '')
    }
    window.addEventListener('storage', syncResponse)
    return () => window.removeEventListener('storage', syncResponse)
  }, [])

  return (
    <Box component="section" sx={{ p: 3 }}>
      <Typography variant="h4" component="h1" gutterBottom>
        Добро пожаловать в ББС АСУОП
      </Typography>
      <Typography variant="body1" sx={{ mb: 3 }}>
        Система управления контентом. Frontend построен на React + Vite + TypeScript.
      </Typography>

      <Paper sx={{ p: 2, mb: 3 }}>
        <Typography variant="h6" component="h2" gutterBottom>
          Статус API
        </Typography>
        {loading && (
          <Typography variant="body2">Проверка подключения…</Typography>
        )}
        {!loading && error && <Alert severity="error">{error}</Alert>}
        {!loading && !error && health && (
          <Alert severity="success">
            Сервис работает: {health.status}
            {health.version ? ` (v${health.version})` : ''}
          </Alert>
        )}
      </Paper>

      <Paper sx={{ p: 2 }}>
        <Box sx={{ mb: 2 }}>
          <Button variant="contained" onClick={() => navigate('/backend')}>
            Первая страница проекта
          </Button>
        </Box>

        <TextField
          label="ответ с бека"
          value={backendResponse}
          onChange={() => {}}
          placeholder="Здесь появится ответ с бека…"
          multiline
          minRows={3}
          fullWidth
          slotProps={{ input: { readOnly: true } }}
        />
      </Paper>
    </Box>
  )
}

export default HomePage
