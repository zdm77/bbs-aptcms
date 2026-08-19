import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import {
  ADMIN_OPERATOR_KEY,
  ADMIN_TOKEN_KEY,
  bootstrapOperator,
  loginOperator,
  type Operator,
} from '../services/platform'

interface AdminAuthValue {
  operator: Operator | null
  login: (email: string, password: string) => Promise<void>
  bootstrap: (email: string, password: string, fullName?: string) => Promise<void>
  logout: () => void
}

const AdminAuthContext = createContext<AdminAuthValue | null>(null)

function readStored(): Operator | null {
  try {
    const raw = localStorage.getItem(ADMIN_OPERATOR_KEY)
    return raw ? (JSON.parse(raw) as Operator) : null
  } catch {
    return null
  }
}

export function AdminAuthProvider({ children }: { children: ReactNode }) {
  const [operator, setOperator] = useState<Operator | null>(() => readStored())

  const persist = useCallback((token: string, op: Operator) => {
    localStorage.setItem(ADMIN_TOKEN_KEY, token)
    localStorage.setItem(ADMIN_OPERATOR_KEY, JSON.stringify(op))
    setOperator(op)
  }, [])

  const logout = useCallback(() => {
    localStorage.removeItem(ADMIN_TOKEN_KEY)
    localStorage.removeItem(ADMIN_OPERATOR_KEY)
    setOperator(null)
  }, [])

  useEffect(() => {
    const handler = () => setOperator(null)
    window.addEventListener('bbs-aptcms:admin-session-expired', handler)
    return () => window.removeEventListener('bbs-aptcms:admin-session-expired', handler)
  }, [])

  const login = useCallback(
    async (email: string, password: string) => {
      const r = await loginOperator({ email, password })
      persist(r.accessToken, r.operator)
    },
    [persist],
  )

  const bootstrap = useCallback(
    async (email: string, password: string, fullName?: string) => {
      const r = await bootstrapOperator({ email, password, fullName })
      persist(r.accessToken, r.operator)
    },
    [persist],
  )

  const value = useMemo<AdminAuthValue>(
    () => ({ operator, login, bootstrap, logout }),
    [operator, login, bootstrap, logout],
  )

  return <AdminAuthContext.Provider value={value}>{children}</AdminAuthContext.Provider>
}

export function useAdminAuth(): AdminAuthValue {
  const ctx = useContext(AdminAuthContext)
  if (!ctx) throw new Error('useAdminAuth должен использоваться внутри AdminAuthProvider')
  return ctx
}
