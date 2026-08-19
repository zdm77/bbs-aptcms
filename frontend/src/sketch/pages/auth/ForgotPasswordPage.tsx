import { useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { Box, Button, TextField, Typography } from '@mui/material'
import { useAuth } from '../../context/AuthContext'
import AuthLayout from './AuthLayout'

function ForgotPasswordPage() {
  const { requestPasswordReset, error: authError, clearError } = useAuth()
  const [searchParams] = useSearchParams()
  const [email, setEmail] = useState(() => searchParams.get('email') ?? '')
  const [sent, setSent] = useState(false)
  const [localError, setLocalError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setLocalError(null)
    clearError()
    if (!email.trim()) {
      setLocalError('Введите email.')
      return
    }
    setBusy(true)
    try {
      await requestPasswordReset(email.trim())
      setSent(true)
    } catch (err: any) {
      setLocalError(err?.message || 'Не удалось отправить письмо')
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthLayout>
      {sent ? (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Typography variant="h5" sx={{ fontWeight: 'bold', textAlign: 'center' }}>Письмо отправлено</Typography>
          <Typography variant="body2" color="text.secondary" sx={{ textAlign: 'center' }}>
            Если аккаунт с адресом {email} существует, мы отправили ссылку для сброса пароля.
          </Typography>
          <Button variant="contained" fullWidth component={Link} to="/sketch/login" sx={{ py: 1.2, bgcolor: '#1e293b', '&:hover': { bgcolor: '#0f172a' } }}>
            Вернуться ко входу
          </Button>
        </Box>
      ) : (
        <Box component="form" onSubmit={handleSubmit} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Typography variant="h5" sx={{ fontWeight: 'bold' }}>Забыли пароль?</Typography>
          <Typography variant="body2" color="text.secondary">
            Укажите email — мы отправим ссылку для сброса пароля.
          </Typography>
          <TextField
            label="Email" type="email" value={email}
            onChange={(e) => setEmail(e.target.value)} placeholder="name@company.ru"
            fullWidth size="small" autoFocus
          />
          {(localError || authError) && (
            <Typography variant="caption" color="error" sx={{ display: 'block' }}>⚠ {localError || authError}</Typography>
          )}
          <Button type="submit" variant="contained" fullWidth disabled={busy} sx={{ py: 1.2, bgcolor: '#1e293b', '&:hover': { bgcolor: '#0f172a' } }}>
            {busy ? 'Отправка...' : 'Отправить ссылку'}
          </Button>
          <Button variant="text" fullWidth component={Link} to="/sketch/login">Вернуться ко входу</Button>
        </Box>
      )}
    </AuthLayout>
  )
}

export default ForgotPasswordPage