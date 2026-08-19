import { useState } from 'react'
import {
  Alert,
  Box,
  Button,
  Paper,
  Stack,
  TextField,
  Typography,
} from '@mui/material'
import { sendTextToBackend } from '@/services/backend'

const RESPONSE_STORAGE_KEY = 'backend_response'

function BackendPage() {
  const [text, setText] = useState('')
  const [response, setResponse] = useState(
    () => localStorage.getItem(RESPONSE_STORAGE_KEY) ?? '',
  )
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = async () => {
    if (!text.trim()) {
      setError('Введите текст для отправки на бек')
      return
    }

    setLoading(true)
    setError(null)
    try {
      const data = await sendTextToBackend(text)
      setResponse(data.message)
      localStorage.setItem(RESPONSE_STORAGE_KEY, data.message)
    } catch (err) {
      const message =
        err instanceof Error ? err.message : 'Не удалось отправить текст на бек'
      setError(message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <Box component="section" sx={{ p: 3 }}>
      <Typography variant="h4" component="h1" gutterBottom>
        Первая страница проекта
      </Typography>
      <Typography variant="body1" sx={{ mb: 3 }}>
        Введите текст в поле ниже и нажмите «Отправить на бек». Backend добавит к
        тексту префикс «Получено на бек » и вернёт результат.
      </Typography>

      <Paper sx={{ p: 2 }}>
        <Stack spacing={2}>
          <TextField
            label="Поле (для бека)"
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="Введите текст для отправки на бек…"
            multiline
            minRows={4}
            fullWidth
          />

          <Box>
            <Button
              variant="contained"
              onClick={handleSubmit}
              disabled={loading}
            >
              {loading ? 'Отправка…' : 'Отправить на бек'}
            </Button>
          </Box>

          {error && <Alert severity="error">{error}</Alert>}

          <TextField
            label="ответ с бека"
            value={response}
            onChange={() => {}}
            placeholder="Здесь появится ответ с бека…"
            multiline
            minRows={3}
            fullWidth
            slotProps={{ input: { readOnly: true } }}
          />
        </Stack>
      </Paper>
    </Box>
  )
}

export default BackendPage