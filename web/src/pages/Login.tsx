import { useState, type FormEvent } from 'react'
import { Navigate, useLocation, useNavigate } from 'react-router-dom'
import { ArrowRight, Radar } from 'lucide-react'
import { useAuth } from '../lib/auth'
import { errorMessage } from '../lib/api'
import { Button, Field, Input, Spinner } from '../components/ui'

export default function LoginPage() {
  const { user, login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [username, setUsername] = useState('admin')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  if (user) return <Navigate to="/dashboard" replace />

  const from = (location.state as { from?: string } | null)?.from || '/dashboard'

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      await login(username.trim(), password)
      navigate(from, { replace: true })
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="relative flex min-h-screen items-center justify-center overflow-hidden bg-background px-4 py-10">
      <div aria-hidden="true" className="sl-dotgrid absolute inset-0 opacity-60" />
      <div aria-hidden="true" className="sl-aurora absolute inset-x-0 top-0 h-[420px]" />

      <div className="relative z-10 w-full max-w-sm">
        <div className="mb-6 flex items-center gap-2.5">
          <span className="flex size-10 items-center justify-center rounded-xl bg-gradient-to-br from-[#4f7df5] to-[#22b8d9] text-white shadow-sm">
            <Radar className="size-5" strokeWidth={2.2} />
          </span>
          <span className="grid leading-tight">
            <span className="text-lg font-semibold tracking-tight lowercase">scopelite</span>
            <span className="mt-0.5 text-[9px] font-semibold tracking-[0.24em] text-muted-foreground uppercase">
              attack surface
            </span>
          </span>
        </div>

        <div className="rounded-2xl border border-border/70 bg-card p-6 shadow-xl shadow-primary/5 sm:p-7">
          <div className="mb-5">
            <div className="mb-1.5 text-[10px] font-medium tracking-[0.22em] text-muted-foreground/80 uppercase">
              SIGN IN
            </div>
            <h1 className="text-xl font-semibold tracking-tight">欢迎回来</h1>
            <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">
              登录后管理资产、发起扫描并配置模板与工具。
            </p>
          </div>

          <form onSubmit={submit} className="space-y-4">
            <Field label="用户名" required>
              <Input
                autoComplete="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="admin"
                required
              />
            </Field>
            <Field label="密码" required>
              <Input
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="请输入密码"
                autoFocus
                required
              />
            </Field>

            {error && (
              <div role="alert" className="rounded-lg border border-destructive/25 bg-destructive/10 px-3 py-2 text-xs text-destructive">
                {error}
              </div>
            )}

            <Button type="submit" className="w-full" disabled={busy}>
              {busy ? <Spinner className="size-4" /> : null}
              登录
              {!busy && <ArrowRight className="size-4" />}
            </Button>
          </form>
        </div>

        <p className="mt-4 text-center text-xs text-muted-foreground">
          初始管理员账号与密码见服务端首次启动日志
        </p>
      </div>
    </div>
  )
}
