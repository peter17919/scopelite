import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import { api } from './api'

interface AuthContextValue {
  user: string | null
  loading: boolean
  login: (username: string, password: string) => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    let alive = true
    api<{ username: string }>('/api/auth/me')
      .then((data) => alive && setUser(data.username || null))
      .catch(() => alive && setUser(null))
      .finally(() => alive && setLoading(false))
    const onUnauthorized = () => setUser(null)
    window.addEventListener('sl:unauthorized', onUnauthorized)
    return () => {
      alive = false
      window.removeEventListener('sl:unauthorized', onUnauthorized)
    }
  }, [])

  const login = useCallback(async (username: string, password: string) => {
    const data = await api<{ username: string }>('/api/auth/login', {
      method: 'POST',
      body: { username, password },
    })
    setUser(data.username)
  }, [])

  const logout = useCallback(async () => {
    try {
      await api('/api/auth/logout', { method: 'POST' })
    } catch {
      /* clearing the local session is enough */
    }
    setUser(null)
  }, [])

  const value = useMemo(() => ({ user, loading, login, logout }), [user, loading, login, logout])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
