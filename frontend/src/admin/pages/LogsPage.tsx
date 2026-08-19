import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Typography,
} from '@mui/material'
import { CalendarToday as CalendarIcon, Refresh as RefreshIcon } from '@mui/icons-material'
import {
  adminError,
  fetchLogDays,
  type LogDay,
} from '../services/platform'

function formatSize(bytes: number): string {
  if (!bytes) return '0 Б'
  const units = ['Б', 'КБ', 'МБ', 'ГБ']
  let i = 0
  let v = bytes
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(v >= 10 || i === 0 ? 0 : 1)} ${units[i]}`
}

function formatDate(date: string): string {
  const [y, m, d] = date.split('-')
  return `${d}.${m}.${y}`
}

/**
 * Журнал сервера — список дневных файлов runtime-логов с переходом к
 * построчному просмотру выбранного дня.
 */
function LogsPage() {
  const navigate = useNavigate()

  const [days, setDays] = useState<LogDay[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      setDays(await fetchLogDays())
    } catch (err) {
      setError(adminError(err, 'Не удалось загрузить журнал сервера'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  return (
    <Box>
      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <Box
        sx={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 1,
          mb: 2,
        }}
      >
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, color: 'text.secondary' }}>
          <CalendarIcon fontSize="small" />
          <Typography variant="body2">
            Файлы журнала сформированы по дням, хранятся 7 дней.
          </Typography>
        </Box>
        <Button
          size="small"
          variant="outlined"
          startIcon={<RefreshIcon />}
          onClick={load}
          disabled={loading}
        >
          {loading ? 'Обновление…' : 'Обновить'}
        </Button>
      </Box>

      <TableContainer component={Paper} variant="outlined">
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Дата</TableCell>
              <TableCell>Файл</TableCell>
              <TableCell align="right">Строк</TableCell>
              <TableCell align="right">Размер</TableCell>
              <TableCell align="right">Действия</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {loading ? (
              <TableRow>
                <TableCell colSpan={5} align="center" sx={{ py: 6 }}>
                  <CircularProgress size={28} />
                </TableCell>
              </TableRow>
            ) : days.length === 0 ? (
              <TableRow>
                <TableCell colSpan={5} align="center" sx={{ py: 6 }}>
                  <Typography variant="body2" color="text.secondary">
                    Журналов не найдено. Логи появятся после первой записи сервера.
                  </Typography>
                </TableCell>
              </TableRow>
            ) : (
              days.map((d) => (
                <TableRow key={d.date} hover>
                  <TableCell>
                    <Typography variant="body2" sx={{ fontWeight: 600 }}>
                      {formatDate(d.date)}
                    </Typography>
                  </TableCell>
                  <TableCell>
                    <Chip
                      label={d.fileName}
                      size="small"
                      variant="outlined"
                      sx={{ fontFamily: 'monospace', fontSize: '0.7rem', height: 22 }}
                    />
                  </TableCell>
                  <TableCell align="right">{d.lines}</TableCell>
                  <TableCell align="right">{formatSize(d.size)}</TableCell>
                  <TableCell align="right">
                    <Button size="small" onClick={() => navigate(`/admin/logs/${d.date}`)}>
                      Открыть
                    </Button>
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </TableContainer>
    </Box>
  )
}

export default LogsPage