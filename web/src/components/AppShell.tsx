import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { NavLink, Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  CalendarClock,
  KeyRound,
  LayoutDashboard,
  LayoutTemplate,
  LogOut,
  Menu,
  Moon,
  Network,
  Plug,
  Radar,
  Search,
  Sun,
  Wrench,
  X,
  type LucideIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAuth } from '../lib/auth'
import { useTheme } from '../lib/theme'
import { api, errorMessage } from '../lib/api'
import { cn } from '../lib/utils'
import { Button, Dialog, Field, Input, Spinner } from './ui'

const NAV: { label: string; items: { to: string; label: string; icon: LucideIcon }[] }[] = [
  {
    label: '工作台',
    items: [
      { to: '/dashboard', label: '总览', icon: LayoutDashboard },
      { to: '/assets', label: '资产', icon: Network },
      { to: '/tasks', label: '扫描任务', icon: Radar },
      { to: '/schedules', label: '计划任务', icon: CalendarClock },
    ],
  },
  {
    label: '配置',
    items: [
      { to: '/templates', label: '扫描模板', icon: LayoutTemplate },
      { to: '/tools', label: '工具配置', icon: Wrench },
      { to: '/mcp-access', label: 'MCP 接入', icon: Plug },
    ],
  },
]

function Brand() {
  return (
    <div className="flex items-center gap-2.5 px-2">
      <span className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-[#4f7df5] to-[#22b8d9] text-white shadow-sm">
        <Radar className="size-5" strokeWidth={2.2} />
      </span>
      <span className="grid min-w-0 leading-tight">
        <span className="text-[17px] font-semibold tracking-tight lowercase">scopelite</span>
        <span className="mt-0.5 text-[9px] font-semibold tracking-[0.24em] text-muted-foreground uppercase">
          attack surface
        </span>
      </span>
    </div>
  )
}

function SidebarBody({ onNavigate }: { onNavigate?: () => void }) {
  const { user, logout } = useAuth()
  const navigate = useNavigate()
  const [pwOpen, setPwOpen] = useState(false)
  const [oldPassword, setOldPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [saving, setSaving] = useState(false)

  async function changePassword(e: FormEvent) {
    e.preventDefault()
    if (newPassword.length < 8) {
      toast.error('新密码至少需要 8 位')
      return
    }
    if (newPassword !== confirmPassword) {
      toast.error('两次输入的新密码不一致')
      return
    }
    setSaving(true)
    try {
      await api('/api/auth/password', { method: 'POST', body: { oldPassword, newPassword } })
      toast.success('密码已更新')
      setPwOpen(false)
      setOldPassword('')
      setNewPassword('')
      setConfirmPassword('')
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function handleLogout() {
    await logout()
    navigate('/login', { replace: true })
  }

  return (
    <>
      <div className="px-1 pt-2 pb-1">
        <Brand />
      </div>
      <nav className="mt-5 flex-1 space-y-5 overflow-y-auto px-1">
        {NAV.map((group) => (
          <div key={group.label}>
            <div className="px-2.5 pb-1.5 text-[10px] font-medium tracking-[0.2em] text-muted-foreground/75 uppercase">
              {group.label}
            </div>
            <div className="space-y-0.5">
              {group.items.map((item) => {
                const Icon = item.icon
                return (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    onClick={onNavigate}
                    className={({ isActive }) =>
                      cn(
                        'flex h-9 items-center gap-2.5 rounded-lg px-2.5 text-sm transition-colors',
                        isActive
                          ? 'bg-sidebar-accent font-medium text-sidebar-accent-foreground shadow-[inset_0_0_0_1px] shadow-sidebar-border/70'
                          : 'text-sidebar-foreground/75 hover:bg-sidebar-accent/60 hover:text-sidebar-accent-foreground',
                      )
                    }
                  >
                    <Icon className="size-4 shrink-0" strokeWidth={1.9} />
                    {item.label}
                  </NavLink>
                )
              })}
            </div>
          </div>
        ))}
      </nav>

      <div className="mt-3 border-t border-sidebar-border/70 px-1 pt-3">
        <div className="flex items-center gap-2.5 rounded-xl px-2 py-2">
          <span className="flex size-8 shrink-0 items-center justify-center rounded-full bg-primary/12 text-xs font-semibold text-primary uppercase">
            {(user ?? '?').slice(0, 1)}
          </span>
          <span className="grid min-w-0 flex-1 leading-tight">
            <span className="truncate text-sm font-medium">{user}</span>
            <span className="text-[11px] text-muted-foreground">管理员</span>
          </span>
          <button
            type="button"
            title="修改密码"
            aria-label="修改密码"
            onClick={() => setPwOpen(true)}
            className="inline-flex size-8 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground"
          >
            <KeyRound className="size-4" />
          </button>
          <button
            type="button"
            title="退出登录"
            aria-label="退出登录"
            onClick={handleLogout}
            className="inline-flex size-8 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground"
          >
            <LogOut className="size-4" />
          </button>
        </div>
      </div>

      <Dialog
        open={pwOpen}
        onClose={() => setPwOpen(false)}
        title="修改密码"
        description="更新当前管理员账号的登录密码。"
      >
        <form onSubmit={changePassword} className="space-y-3.5">
          <Field label="原密码" required>
            <Input
              type="password"
              autoComplete="current-password"
              value={oldPassword}
              onChange={(e) => setOldPassword(e.target.value)}
              required
            />
          </Field>
          <Field label="新密码" hint="至少 8 位">
            <Input
              type="password"
              autoComplete="new-password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              required
            />
          </Field>
          <Field label="确认新密码">
            <Input
              type="password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              required
            />
          </Field>
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="outline" onClick={() => setPwOpen(false)}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving && <Spinner className="size-3.5" />}
              保存
            </Button>
          </div>
        </form>
      </Dialog>
    </>
  )
}

function currentLabel(pathname: string): string {
  for (const group of NAV) {
    for (const item of group.items) {
      if (pathname === item.to || pathname.startsWith(item.to + '/')) return item.label
    }
  }
  return '总览'
}

export default function AppShell() {
  const { theme, toggle } = useTheme()
  const navigate = useNavigate()
  const location = useLocation()
  const [mobileOpen, setMobileOpen] = useState(false)
  const [term, setTerm] = useState('')
  const searchRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        searchRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    setMobileOpen(false)
  }, [location.pathname])

  function submitSearch(e: FormEvent) {
    e.preventDefault()
    const q = term.trim()
    navigate(q ? `/assets?view=flat&q=${encodeURIComponent(q)}` : '/assets')
    setTerm('')
  }

  return (
    <div className="flex h-screen w-full overflow-hidden bg-sidebar text-sidebar-foreground">
      <aside className="hidden w-64 shrink-0 flex-col px-3 pb-3 lg:flex">
        <SidebarBody />
      </aside>

      {mobileOpen && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <div className="sl-overlay absolute inset-0 bg-black/40" onClick={() => setMobileOpen(false)} />
          <aside className="sl-sheet absolute inset-y-0 left-0 flex w-72 flex-col bg-sidebar px-3 pb-3 shadow-2xl">
            <button
              type="button"
              aria-label="关闭菜单"
              onClick={() => setMobileOpen(false)}
              className="absolute top-4 right-3 inline-flex size-8 items-center justify-center rounded-lg text-muted-foreground hover:bg-sidebar-accent"
            >
              <X className="size-4" />
            </button>
            <SidebarBody onNavigate={() => setMobileOpen(false)} />
          </aside>
        </div>
      )}

      <div className="flex min-w-0 flex-1 p-0 pb-2 lg:py-2 lg:pr-2 lg:pl-0">
        <div className="relative flex min-w-0 flex-1 flex-col overflow-hidden border-y border-border/60 bg-background shadow-sm lg:rounded-2xl lg:border">
          <div aria-hidden="true" className="sl-aurora pointer-events-none absolute inset-x-0 top-0 h-72" />

          <header className="relative z-10 flex h-14 shrink-0 items-center gap-3 px-4 sm:px-6">
            <button
              type="button"
              aria-label="打开菜单"
              onClick={() => setMobileOpen(true)}
              className="inline-flex size-9 items-center justify-center rounded-lg text-muted-foreground hover:bg-muted lg:hidden"
            >
              <Menu className="size-4" />
            </button>

            <div className="hidden items-center gap-1.5 text-sm sm:flex">
              <span className="text-muted-foreground/70">scopelite</span>
              <span className="text-muted-foreground/40">/</span>
              <span className="font-medium text-foreground">{currentLabel(location.pathname)}</span>
            </div>

            <form onSubmit={submitSearch} className="relative ml-auto w-full max-w-[260px] sm:ml-4 md:max-w-[300px]">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
              <input
                ref={searchRef}
                value={term}
                onChange={(e) => setTerm(e.target.value)}
                placeholder="搜索资产…"
                aria-label="搜索资产"
                className="h-8 w-full rounded-lg border border-transparent bg-sidebar pr-12 pl-8 text-sm text-foreground outline-none transition placeholder:text-muted-foreground/70 focus:border-ring focus:bg-card focus:ring-2 focus:ring-ring/20"
              />
              <span className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 rounded border border-border bg-card px-1.5 py-0.5 font-mono text-[10px] leading-none text-muted-foreground">
                ⌘K
              </span>
            </form>

            <button
              type="button"
              onClick={toggle}
              title={theme === 'dark' ? '切换到浅色主题' : '切换到深色主题'}
              aria-label="切换主题"
              className="ml-auto inline-flex size-9 shrink-0 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground sm:ml-0"
            >
              {theme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}
            </button>
          </header>

          <main className="relative z-10 flex-1 overflow-y-auto">
            <div className="mx-auto w-full max-w-[1400px] px-4 pt-1 pb-10 sm:px-6">
              <Outlet />
            </div>
          </main>
        </div>
      </div>
    </div>
  )
}

/** Route guard: shows a tiny splash while the session is being probed. */
export function RequireAuth({ children }: { children: ReactNode }) {
  const { user, loading } = useAuth()
  const location = useLocation()
  if (loading) {
    return (
      <div className="flex h-screen items-center justify-center bg-background">
        <Spinner className="size-5 text-muted-foreground" />
      </div>
    )
  }
  if (!user) return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />
  return <>{children}</>
}
