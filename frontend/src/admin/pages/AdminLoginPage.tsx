import { useEffect, useState, type FormEvent } from 'react'
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  Divider,
  Paper,
  TextField,
  Typography,
} from '@mui/material'
import { useAdminAuth } from '../context/AdminAuthContext'
import { adminError, fetchBootstrapStatus } from '../services/platform'

function AdminLoginPage() {
  const { login, bootstrap } = useAdminAuth()

  const [checking, setChecking] = useState(true)
  const [needsSetup, setNeedsSetup] = useState(false)
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [fullName, setFullName] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    fetchBootstrapStatus()
      .then((s) => setNeedsSetup(s.needsSetup))
      .catch((err) => setError(adminError(err, 'Сервер администрирования недоступен')))
      .finally(() => setChecking(false))
  }, [])

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setError(null)
    if (!email.trim() || !password) {
      setError('Введите логин и пароль')
      return
    }
    setBusy(true)
    try {
      if (needsSetup) {
        await bootstrap(email.trim(), password, fullName.trim() || undefined)
      } else {
        await login(email.trim(), password)
      }
    } catch (err) {
      setError(adminError(err, needsSetup ? 'Не удалось создать оператора' : 'Не удалось войти'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Box
      sx={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        bgcolor: '#0f172a',
        p: 2,
      }}
    >
      <Paper sx={{ p: 4, width: '100%', maxWidth: 460, borderRadius: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, mb: 1 }}>
          <Box
            sx={{
              width: 36,
              height: 36,
              borderRadius: 1,
              bgcolor: '#0f172a',
              color: '#fff',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              fontWeight: 700,
              fontSize: '0.8rem',
            }}
          >
            АО
          </Box>
          <Box>
            <Typography variant="h6" sx={{ fontWeight: 700, lineHeight: 1.2 }}>
              АСУОП · Администрирование
            </Typography>
            <Typography variant="caption" color="text.secondary">
              Служебный контур оператора платформы
            </Typography>
          </Box>
        </Box>

        <Divider sx={{ my: 2 }} />

        {checking ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', py: 4 }}>
            <CircularProgress size={28} />
          </Box>
        ) : (
          <Box component="form" onSubmit={handleSubmit} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
            {needsSetup && (
              <Alert severity="info">
                <Typography variant="body2" sx={{ fontWeight: 600, mb: 0.5 }}>
                  Первичная настройка
                </Typography>
                Операторов платформы ещё нет. Введённые логин и пароль станут учётной
                записью суперадминистратора — она получит полный доступ, включая удаление
                предприятий.
              </Alert>
            )}

            {error && <Alert severity="error">{error}</Alert>}

            <TextField
              autoFocus
              fullWidth
              size="small"
              label="Логин"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              disabled={busy}
            />
            <TextField
              fullWidth
              size="small"
              type="password"
              label="Пароль"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              disabled={busy}
            />
            {needsSetup && (
              <TextField
                fullWidth
                size="small"
                label="Имя (необязательно)"
                value={fullName}
                onChange={(e) => setFullName(e.target.value)}
                disabled={busy}
              />
            )}

            <Button
              type="submit"
              variant="contained"
              fullWidth
              disabled={busy}
              sx={{ py: 1.1, bgcolor: '#0f172a', '&:hover': { bgcolor: '#020617' } }}
            >
              {busy ? 'Подождите…' : needsSetup ? 'Создать и войти' : 'Войти'}
            </Button>

            {needsSetup && (
              <Typography variant="caption" color="text.secondary">
                Требования к сложности пароля на этом этапе не проверяются — сменить его
                можно будет позже.
              </Typography>
            )}
          </Box>
        )}
      </Paper>
    </Box>
  )
}

export default AdminLoginPage
