import { useMemo, useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { Box, Button, TextField, Typography } from '@mui/material'
import { useAuth } from '../../context/AuthContext'
import AuthLayout from './AuthLayout'
import PasswordRequirements from '../../components/PasswordRequirements'

const PASSWORD_MIN_LENGTH = 6

function validatePassword(password: string): string | null {
  if (password.length < PASSWORD_MIN_LENGTH) {
    return `Пароль должен быть не короче ${PASSWORD_MIN_LENGTH} символов`
  }
  if (!/\p{L}/u.test(password)) {
    return 'Пароль должен содержать хотя бы одну букву'
  }
  if (!/[0-9]/.test(password)) {
    return 'Пароль должен содержать хотя бы одну цифру'
  }
  return null
}

function ResetPasswordPage() {
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const { resetPassword, error: authError, clearError } = useAuth()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [done, setDone] = useState(false)
  const [localError, setLocalError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const pwError = useMemo(() => validatePassword(password), [password])

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setLocalError(null)
    clearError()
    if (pwError) {
      setLocalError(pwError)
      return
    }
    if (password !== confirm) {
      setLocalError('Пароли не совпадают.')
      return
    }
    setBusy(true)
    try {
      await resetPassword(token, password)
      setDone(true)
    } catch (err: any) {
      setLocalError(err?.message || 'Не удалось сбросить пароль')
    } finally {
      setBusy(false)
    }
  }

  if (done) {
    return (
      <AuthLayout>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Typography variant="h5" sx={{ fontWeight: 'bold', textAlign: 'center' }}>Пароль изменён</Typography>
          <Typography variant="body2" color="text.secondary" sx={{ textAlign: 'center' }}>
            Теперь вы можете войти по новому паролю.
          </Typography>
          <Button variant="contained" fullWidth component={Link} to="/sketch/login" sx={{ py: 1.2, bgcolor: '#1e293b', '&:hover': { bgcolor: '#0f172a' } }}>
            Войти
          </Button>
        </Box>
      </AuthLayout>
    )
  }

  return (
    <AuthLayout>
      <Box component="form" onSubmit={handleSubmit} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Typography variant="h5" sx={{ fontWeight: 'bold' }}>Новый пароль</Typography>
        <Typography variant="body2" color="text.secondary">
          Придумайте новый пароль для входа.
        </Typography>
        <TextField
          label="Новый пароль" type="password" value={password}
          onChange={(e) => setPassword(e.target.value)}
          fullWidth size="small" autoFocus
        />
        <PasswordRequirements password={password} />
        <TextField
          label="Повторите пароль" type="password" value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
          fullWidth size="small"
        />
        {(localError || authError) && (
          <Typography variant="caption" color="error" sx={{ display: 'block' }}>⚠ {localError || authError}</Typography>
        )}
        <Button type="submit" variant="contained" fullWidth disabled={busy} sx={{ py: 1.2, bgcolor: '#1e293b', '&:hover': { bgcolor: '#0f172a' } }}>
          {busy ? 'Сохранение...' : 'Сохранить пароль'}
        </Button>
        <Button variant="text" fullWidth component={Link} to="/sketch/login">Вернуться ко входу</Button>
      </Box>
    </AuthLayout>
  )
}

export default ResetPasswordPage