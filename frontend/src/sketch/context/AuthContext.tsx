import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'

export type Role = 'enterprise_admin' | 'hr_specialist' | 'department_head' | 'employee'

export interface User {
  id: string
  email: string
  role: Role
  status?: string
  enterprise_id: string
  enterprise_name?: string
}

export const ROLE_LABELS: Record<Role, string> = {
  enterprise_admin: 'Администратор предприятия',
  hr_specialist: 'Кадровик',
  department_head: 'Руководитель подразделения',
  employee: 'Сотрудник',
}

const STORAGE_KEY = 'sketch_auth_user'
const ACCESS_KEY = 'access_token'
const REFRESH_KEY = 'refresh_token'

export interface EnterpriseRegistrationData {
  email: string
  password: string
  adminFullName: string
  adminPhone: string
  enterpriseName: string
  inn: string
  ogrn?: string
  legalAddress?: string
  actualAddress?: string
  industry?: string
  contactPhone?: string
  contactEmail?: string
  bik?: string
  bankName?: string
  correspondentAccount?: string
  checkingAccount?: string
  recipientInn?: string
  recipientName?: string
  kpp?: string
  tariffId?: string
  periodMonths?: number
  autoRenew?: boolean
}

interface AuthContextValue {
  user: User | null
  token: string | null
  error: string | null
  isCheckingEmail: boolean
  login: (email: string, password: string) => Promise<void>
  logout: () => void
  clearError: () => void
  checkEmailAndLogin: (email: string, password: string) => Promise<void>
  registerEnterprise: (data: EnterpriseRegistrationData) => Promise<void>
  /** Проверить, существует ли пользователь с этим email (без побочных эффектов). */
  checkEmailExists: (email: string) => Promise<boolean>
  /** Классическая регистрация нового пользователя (draft), подтверждаемая кодом. */
  registerDemo: (email: string, password: string, code: string) => Promise<void>
  /** Отправить одноразовый код подтверждения регистрации на email (кнопка «Выслать»). */
  sendRegistrationCode: (email: string) => Promise<void>
  completeRegistration: (data: {
    enterpriseName: string
    inn: string
    ogrn?: string
    legalAddress?: string
    actualAddress?: string
    industry?: string
    contactPhone?: string
    contactEmail?: string
    adminFullName?: string
  }) => Promise<void>
  /** Задать/сменить пароль для штатного входа. */
  setPassword: (password: string, currentPassword?: string) => Promise<void>
  /** Запросить письмо сброса пароля. */
  requestPasswordReset: (email: string) => Promise<void>
  /** Сменить пароль по токену из письма сброса. */
  resetPassword: (token: string, password: string) => Promise<void>
  failedAttempts: number
  isLocked: boolean
  registerFailedAttempt: () => void
}

const AuthContext = createContext<AuthContextValue | null>(null)
function readStoredUser(): User | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return null
    return JSON.parse(raw) as User
  } catch {
    return null
  }
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(() => readStoredUser())
  const [token, setToken] = useState<string | null>(() => localStorage.getItem(ACCESS_KEY))
  const [error, setError] = useState<string | null>(null)
  const [failedAttempts, setFailedAttempts] = useState(0)
  const [isCheckingEmail, setIsCheckingEmail] = useState(false)

  const clearError = useCallback(() => setError(null), [])
  const registerFailedAttempt = useCallback(() => setFailedAttempts((p) => p + 1), [])

  const logout = useCallback(() => {
    setUser(null)
    setToken(null)
    localStorage.removeItem(STORAGE_KEY)
    localStorage.removeItem(ACCESS_KEY)
    localStorage.removeItem(REFRESH_KEY)
  }, [])

  useEffect(() => {
    const handler = () => logout()
    window.addEventListener('bbs-aptcms:session-expired', handler)
    return () => window.removeEventListener('bbs-aptcms:session-expired', handler)
  }, [logout])

  const isLocked = failedAttempts >= 5
  useEffect(() => {
    if (isLocked) {
      const t = setTimeout(() => setFailedAttempts(0), 15 * 60 * 1000)
      return () => clearTimeout(t)
    }
  }, [isLocked])

  const saveTokens = useCallback((accessToken: string, refreshToken: string) => {
    localStorage.setItem(ACCESS_KEY, accessToken)
    localStorage.setItem(REFRESH_KEY, refreshToken)
    setToken(accessToken)
  }, [])

  const checkEmailAndLogin = useCallback(async (email: string, password: string) => {
    setError(null)
    setIsCheckingEmail(true)
    try {
      const checkResp = await fetch(`/api/auth/check-user?email=${encodeURIComponent(email)}`)
      if (!checkResp.ok) throw new Error('Ошибка проверки email')
      const checkData = await checkResp.json()
      if (checkData.exists) {
        if (isLocked) {
          setError('Учётная запись заблокирована на 15 минут.')
          return
        }
        const loginResp = await fetch('/api/auth/login', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ email, password }),
        })
        if (loginResp.status === 429) {
          setError('Учётная запись заблокирована. Попробуйте позже.')
          registerFailedAttempt()
          return
        }
        if (loginResp.status === 403) {
          // Аккаунт существует, пароль верный, но email не подтверждён.
          const d = await loginResp.json().catch(() => ({}))
          setError(d?.error || 'Подтвердите email — ссылка отправлена в письме.')
          throw new Error('email_not_confirmed')
        }
        if (loginResp.status === 401) {
          setError('Неверный email или пароль')
          registerFailedAttempt()
          return
        }
        if (!loginResp.ok) throw new Error('Ошибка входа')
        const loginData = await loginResp.json()
        if (loginData.user) {
          if (loginData.access_token && loginData.refresh_token) {
            saveTokens(loginData.access_token, loginData.refresh_token)
          }
          setUser(loginData.user)
          localStorage.setItem(STORAGE_KEY, JSON.stringify(loginData.user))
          setFailedAttempts(0)
        }
      }
    } catch (err: any) {
      if (err?.message !== 'email_not_confirmed') {
        setError(err.message || 'Ошибка соединения с сервером')
      }
      throw err
    } finally {
      setIsCheckingEmail(false)
    }
  }, [isLocked, registerFailedAttempt, saveTokens])

  const login = useCallback(async (email: string, password: string) => {
    await checkEmailAndLogin(email, password)
  }, [checkEmailAndLogin])

  const registerEnterprise = useCallback(
    async (data: EnterpriseRegistrationData): Promise<void> => {
      setError(null)
      const resp = await fetch('/api/auth/register', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(data),
      })
      if (!resp.ok) {
        const errData = await resp.json().catch(() => ({}))
        throw new Error(errData.error || 'Ошибка регистрации предприятия')
      }
      const result = await resp.json()
      if (result.access_token && result.refresh_token) {
        saveTokens(result.access_token, result.refresh_token)
      }
      if (result.user) {
        setUser(result.user)
        localStorage.setItem(STORAGE_KEY, JSON.stringify(result.user))
        setFailedAttempts(0)
      }
    },
    [saveTokens],
  )

  /** Отправить одноразовый код подтверждения регистрации на email (кнопка «Выслать»). */
  const sendRegistrationCode = useCallback(async (email: string): Promise<void> => {
    setError(null)
    const resp = await fetch('/api/auth/send-registration-code', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email }),
    })
    if (!resp.ok) {
      const d = await resp.json().catch(() => ({}))
      throw new Error(d.error || 'Не удалось отправить код')
    }
  }, [])

  /** Запросить письмо сброса пароля. */
  const requestPasswordReset = useCallback(async (email: string): Promise<void> => {
    setError(null)
    const resp = await fetch('/api/auth/request-password-reset', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ email }),
    })
    if (!resp.ok) {
      const d = await resp.json().catch(() => ({}))
      throw new Error(d.error || 'Ошибка отправки письма')
    }
  }, [])

  /** Сменить пароль по токену из письма сброса. */
  const resetPassword = useCallback(async (token: string, password: string): Promise<void> => {
    setError(null)
    const resp = await fetch('/api/auth/reset-password', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token, password }),
    })
    if (!resp.ok) {
      const d = await resp.json().catch(() => ({}))
      throw new Error(d.error || 'Ошибка сброса пароля')
    }
  }, [])

  /** Привязка «Черновик → Пробный»: создание настоящего предприятия из песочницы. */
  const completeRegistration = useCallback(
    async (data: {
      enterpriseName: string
      inn: string
      ogrn?: string
      legalAddress?: string
      actualAddress?: string
      industry?: string
      contactPhone?: string
      contactEmail?: string
      adminFullName?: string
    }) => {
      setError(null)
      const accessToken = localStorage.getItem(ACCESS_KEY)
      const resp = await fetch('/api/auth/complete-registration', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${accessToken ?? ''}`,
        },
        body: JSON.stringify(data),
      })
      if (!resp.ok) {
        const d = await resp.json().catch(() => ({}))
        throw new Error(d.error || 'Ошибка создания организации')
      }
      const result = await resp.json()
      if (result.access_token && result.refresh_token) {
        saveTokens(result.access_token, result.refresh_token)
      }
      if (result.user) {
        setUser(result.user)
        localStorage.setItem(STORAGE_KEY, JSON.stringify(result.user))
        setFailedAttempts(0)
      }
    },
    [saveTokens],
  )

  /** Задать/сменить пароль для штатного входа (после входа по коду). */
  const setPassword = useCallback(async (password: string, currentPassword?: string) => {
    setError(null)
    const accessToken = localStorage.getItem(ACCESS_KEY)
    const resp = await fetch('/api/auth/set-password', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${accessToken ?? ''}`,
      },
      body: JSON.stringify({ password, currentPassword: currentPassword ?? '' }),
    })
    if (!resp.ok) {
      const d = await resp.json().catch(() => ({}))
      throw new Error(d.error || 'Ошибка смены пароля')
    }
  }, [])

  /** Проверить существование пользователя по email (нет побочных эффектов). */
  const checkEmailExists = useCallback(async (email: string): Promise<boolean> => {
    try {
      const resp = await fetch(`/api/auth/check-user?email=${encodeURIComponent(email)}`)
      if (!resp.ok) return false
      const d = await resp.json()
      return !!d.exists
    } catch {
      return false
    }
  }, [])

  /** Классическая регистрация (draft) с подтверждением кода. Автологина нет:
      после успеха LoginPage показывает выбор «Демо / Регистрация предприятия». */
  const registerDemo = useCallback(
    async (email: string, password: string, code: string): Promise<void> => {
      setError(null)
      const resp = await fetch('/api/auth/demo-register', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email, password, code }),
      })
      if (!resp.ok) {
        const d = await resp.json().catch(() => ({}))
        throw new Error(d.error || 'Ошибка регистрации')
      }
      setFailedAttempts(0)
    },
    [],
  )

  const value = useMemo<AuthContextValue>(
    () => ({
      user, token, error, failedAttempts, isLocked, isCheckingEmail,
      login, logout, clearError, registerFailedAttempt, checkEmailAndLogin, registerEnterprise,
      completeRegistration, setPassword, registerDemo,
      checkEmailExists, sendRegistrationCode, requestPasswordReset, resetPassword,
    }),
    [user, token, error, failedAttempts, isLocked, isCheckingEmail,
     login, logout, clearError, registerFailedAttempt, checkEmailAndLogin, registerEnterprise,
     completeRegistration, setPassword, registerDemo,
     checkEmailExists, sendRegistrationCode, requestPasswordReset, resetPassword],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth должен использоваться внутри AuthProvider')
  return ctx
}