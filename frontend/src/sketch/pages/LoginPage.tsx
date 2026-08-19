import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Box,
  Button,
  Link,
  Paper,
  TextField,
  Typography,
  InputAdornment,
  IconButton,
} from '@mui/material'
import { Visibility, VisibilityOff } from '@mui/icons-material'
import { useAuth } from '../context/AuthContext'
import PasswordRequirements from '../components/PasswordRequirements'

/**
 * Требования к паролю. Повторяют auth.ValidatePassword на бэкенде:
 * не менее 6 символов, хотя бы одна буква и хотя бы одна цифра.
 */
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

type Screen = 'login' | 'register' | 'start'

function SketchLoginPage() {
  const navigate = useNavigate()
  const {
    failedAttempts,
    isLocked,
    login,
    checkEmailExists,
    registerDemo,
    sendRegistrationCode,
    error: authError,
    clearError,
  } = useAuth()

  const [screen, setScreen] = useState<Screen>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [code, setCode] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [busy, setBusy] = useState(false)
  const [sendingCode, setSendingCode] = useState(false)
  const [codeSent, setCodeSent] = useState(false)
  const [localError, setLocalError] = useState<string | null>(null)
  // Выбор режима нового пользователя (Демо / Регистрация предприятия).
  const [choice, setChoice] = useState<'demo' | 'register' | null>(null)

  const displayError = localError || authError
  const attemptsLeft = Math.max(0, 5 - failedAttempts)

  const toRegister = (prefillEmail?: string) => {
    if (prefillEmail) setEmail(prefillEmail)
    setLocalError(null)
    clearError()
    setScreen('register')
  }

  /** Вход по паролю. Неизвестный email → форма регистрации. */
  const handleLogin = async (e: FormEvent) => {
    e.preventDefault()
    setLocalError(null)
    clearError()
    if (!email.trim() || !password) {
      setLocalError('Введите email и пароль.')
      return
    }
    if (isLocked) {
      setLocalError('Учётная запись заблокирована на 15 минут.')
      return
    }
    setBusy(true)
    try {
      const exists = await checkEmailExists(email.trim())
      if (!exists) {
        toRegister(email.trim())
        return
      }
      try {
        await login(email.trim(), password)
        // user установлен → роутер перенаправит в ЛК/песочницу.
      } catch (err: any) {
        if (err?.message === 'email_not_confirmed') {
          setLocalError('Email не подтверждён. Войдите, используя email из регистрации.')
        } else {
          setLocalError(err?.message || 'Неверный email или пароль')
        }
      }
    } catch (err: any) {
      setLocalError(err?.message || 'Ошибка входа')
    } finally {
      setBusy(false)
    }
  }

  /** Кнопка «Выслать» — отправить одноразовый код подтверждения регистрации. */
  const handleSendCode = async () => {
    setLocalError(null)
    clearError()
    if (!email.trim()) {
      setLocalError('Введите email.')
      return
    }
    setSendingCode(true)
    try {
      await sendRegistrationCode(email.trim())
      setCodeSent(true)
    } catch (err: any) {
      setLocalError(err?.message || 'Не удалось отправить код')
    } finally {
      setSendingCode(false)
    }
  }

  /** Регистрация нового пользователя с подтверждением кодом. После успеха — выбор режима. */
  const handleRegister = async (e: FormEvent) => {
    e.preventDefault()
    setLocalError(null)
    clearError()
    const pwError = validatePassword(password)
    if (pwError) {
      setLocalError(pwError)
      return
    }
    if (password !== confirmPassword) {
      setLocalError('Пароли не совпадают.')
      return
    }
    if (!code.trim()) {
      setLocalError('Введите код из письма.')
      return
    }
    setBusy(true)
    try {
      await registerDemo(email.trim(), password, code.trim())
      // Аккаунт создан (draft). Показываем выбор режима, вход выполняется после выбора.
      setChoice(null)
      setScreen('start')
    } catch (err: any) {
      setLocalError(err?.message || 'Не удалось зарегистрироваться')
    } finally {
      setBusy(false)
    }
  }

  /** Отложенный вход после регистрации: выполняем login, затем ведём в нужное место. */
  const finishRegistration = async (destination: 'dashboard' | 'enterprise') => {
    setLocalError(null)
    clearError()
    setBusy(true)
    try {
      await login(email.trim(), password)
      if (destination === 'enterprise') {
        navigate('/sketch/enterprise')
      }
      // Иначе user установлен → роутер направит в dashboard (draft).
    } catch (err: any) {
      setLocalError(err?.message || 'Не удалось войти')
    } finally {
      setBusy(false)
    }
  }

  const leftPanel = (
    <Box
      sx={{
        flex: '0 0 40%',
        display: { xs: 'none', md: 'flex' },
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        bgcolor: '#e0e0e0',
        backgroundImage: 'repeating-linear-gradient(45deg, #d5d5d5 0, #d5d5d5 1px, transparent 0, transparent 50%)',
        backgroundSize: '10px 10px',
        p: 4,
      }}
    >
      <Paper elevation={0} sx={{ p: 4, bgcolor: 'transparent', border: '1px solid #999', textAlign: 'center' }}>
        <Box sx={{ width: 80, height: 80, border: '1px solid #999', display: 'flex', alignItems: 'center', justifyContent: 'center', bgcolor: '#fff', mx: 'auto', mb: 2 }}>
          <Typography variant="caption" color="text.secondary" sx={{ textAlign: 'center' }}>LOGO</Typography>
        </Box>
        <Typography variant="h4" color="#333" sx={{ fontWeight: 'bold', textAlign: 'center' }}>АСУОП</Typography>
        <Typography variant="body2" color="#555" sx={{ mt: 1, textAlign: 'center' }}>
          Система обучения и аттестации персонала
        </Typography>
      </Paper>
    </Box>
  )

  const emailField = (
    <TextField
      label="Email" type="email" value={email}
      onChange={(e) => setEmail(e.target.value)} placeholder="name@company.ru"
      fullWidth size="small" disabled={busy || isLocked} autoFocus
    />
  )

  const passwordField = (
    <TextField
      label="Пароль" type={showPassword ? 'text' : 'password'} value={password}
      onChange={(e) => setPassword(e.target.value)}
      fullWidth size="small"
      slotProps={{
        input: {
          endAdornment: (
            <InputAdornment position="end">
              <IconButton onClick={() => setShowPassword(!showPassword)} edge="end" size="small">
                {showPassword ? <VisibilityOff fontSize="small" /> : <Visibility fontSize="small" />}
              </IconButton>
            </InputAdornment>
          ),
        },
      }}
    />
  )

  const errorNote = (
    <>
      {displayError && (
        <Typography variant="caption" color="error" sx={{ display: 'block' }}>
          ⚠ {displayError} {attemptsLeft < 5 && !isLocked && screen === 'login' && `Осталось попыток: ${attemptsLeft}`}
        </Typography>
      )}
      {isLocked && screen === 'login' && (
        <Typography variant="caption" color="error" sx={{ display: 'block' }}>
          ⚠ Учётная запись заблокирована на 15 минут.
        </Typography>
      )}
    </>
  )

  const renderLogin = () => (
    <Box component="form" onSubmit={handleLogin} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
      <Typography variant="h5" sx={{ fontWeight: 'bold' }}>Вход</Typography>
      <Typography variant="body2" color="text.secondary">
        Для кадрового специалиста, администратора предприятия и руководителя
      </Typography>
      {emailField}
      {passwordField}
      {errorNote}
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Link
          href={'/sketch/forgot-password' + (email.trim() ? `?email=${encodeURIComponent(email.trim())}` : '')}
          variant="body2"
          underline="hover"
        >
          Забыли пароль?
        </Link>
        <Link component="button" type="button" variant="body2" underline="hover" onClick={() => toRegister()}>
          Зарегистрироваться
        </Link>
      </Box>
      <Button type="submit" variant="contained" fullWidth disabled={busy || isLocked} sx={{ py: 1.2, bgcolor: '#1e293b', '&:hover': { bgcolor: '#0f172a' } }}>
        {busy ? 'Проверка...' : 'Войти'}
      </Button>
    </Box>
  )

  const renderRegister = () => (
    <Box component="form" onSubmit={handleRegister} sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
      <Typography variant="h5" sx={{ fontWeight: 'bold' }}>Регистрация</Typography>
      <Typography variant="body2" color="text.secondary">
        Создайте учётную запись. Мы отправим код подтверждения на email.
      </Typography>
      {emailField}
      {passwordField}
      <PasswordRequirements password={password} />
      <TextField
        label="Повторите пароль" type={showPassword ? 'text' : 'password'} value={confirmPassword}
        onChange={(e) => setConfirmPassword(e.target.value)}
        fullWidth size="small"
      />
      <Box>
        <TextField
          label="Код из письма" value={code}
          onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
          fullWidth size="small"
          slotProps={{
            htmlInput: { maxLength: 6 },
            input: {
              endAdornment: (
                <InputAdornment position="end">
                  <Button
                    size="small"
                    variant="text"
                    onClick={handleSendCode}
                    disabled={sendingCode || busy}
                    sx={{ textTransform: 'none', px: 0.5 }}
                  >
                    {sendingCode ? 'Высылаем...' : 'Выслать'}
                  </Button>
                </InputAdornment>
              ),
            },
          }}
        />
        {codeSent && (
          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>
            Код отправлен на {email}. Действует 5 минут.
          </Typography>
        )}
      </Box>
      {errorNote}
      <Button type="submit" variant="contained" fullWidth disabled={busy} sx={{ py: 1.2, bgcolor: '#1e293b', '&:hover': { bgcolor: '#0f172a' } }}>
        {busy ? 'Создание...' : 'Зарегистрироваться'}
      </Button>
      <Box sx={{ display: 'flex', justifyContent: 'center', gap: 0.5 }}>
        <Typography variant="body2" color="text.secondary">Уже есть аккаунт?</Typography>
        <Link component="button" type="button" variant="body2" underline="hover" onClick={() => { setScreen('login'); setLocalError(null); clearError() }}>
          Войти
        </Link>
      </Box>
    </Box>
  )

  /** Экран «С чего начать?» для нового пользователя (Демо / Регистрация предприятия). */
  const renderStart = () => {
    const option = (key: 'demo' | 'register') => {
      const selected = choice === key
      return (
        <Box
          key={key}
          onClick={() => setChoice(selected ? null : key)}
          sx={{
            p: 2,
            border: 1,
            borderRadius: 1,
            cursor: 'pointer',
            borderColor: selected ? '#1e293b' : 'divider',
            bgcolor: selected ? 'action.selected' : 'background.paper',
            '&:hover': { bgcolor: 'action.hover' },
            flex: '1 1 0',
            minWidth: 0,
          }}
        >
          <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>
            {selected ? '✓ ' : ''}
            {key === 'demo' ? 'Демо-режим' : 'Регистрация предприятия'}
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
            {key === 'demo'
              ? 'Ознакомительное рабочее пространство без создания организации. Организация создаётся позже в «Профиле предприятия».'
              : 'Полная регистрация предприятия прямо сейчас: сведения об организации, реквизиты, тариф.'}
          </Typography>
        </Box>
      )
    }

    return (
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, width: '100%' }}>
        <Typography variant="h5" sx={{ fontWeight: 'bold' }}>С чего начать?</Typography>
        <Typography variant="body2" color="text.secondary">
          Аккаунт создан. Выберите режим:
        </Typography>
        <Box sx={{ display: 'flex', flexDirection: { xs: 'column', sm: 'row' }, gap: 1.5, width: '100%' }}>
          {option('demo')}
          {option('register')}
        </Box>
        {displayError && (
          <Typography variant="caption" color="error">⚠ {displayError}</Typography>
        )}
        <Box sx={{ display: 'flex', justifyContent: 'space-between', mt: 1 }}>
          <Button onClick={() => setScreen('register')}>Назад</Button>
          <Button
            variant="contained"
            disabled={!choice || busy}
            onClick={() =>
              choice === 'register'
                ? finishRegistration('enterprise')
                : choice === 'demo'
                  ? finishRegistration('dashboard')
                  : undefined
            }
            sx={{ bgcolor: '#1e293b', '&:hover': { bgcolor: '#0f172a' } }}
          >
            {busy ? 'Вход...' : 'Далее'}
          </Button>
        </Box>
      </Box>
    )
  }

  return (
    <Box sx={{ minHeight: '100vh', bgcolor: '#f5f5f5', display: { xs: 'block', md: 'flex' } }}>
      {leftPanel}
      <Box sx={{ flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', p: 2 }}>
        <Paper elevation={0} sx={{ p: { xs: 2, sm: 4 }, width: '100%', maxWidth: screen === 'start' ? 720 : 450, bgcolor: 'transparent' }}>
          {screen === 'login'
            ? renderLogin()
            : screen === 'register'
              ? renderRegister()
              : renderStart()}
        </Paper>
      </Box>
    </Box>
  )
}

export default SketchLoginPage