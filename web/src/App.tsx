import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { Toaster } from 'sonner'
import { AuthProvider } from './lib/auth'
import { ThemeProvider, useTheme } from './lib/theme'
import AppShell, { RequireAuth } from './components/AppShell'
import LoginPage from './pages/Login'
import DashboardPage from './pages/Dashboard'
import AssetsPage from './pages/Assets'
import TasksPage from './pages/Tasks'
import TemplatesPage from './pages/Templates'
import ToolsPage from './pages/Tools'
import McpPage from './pages/Mcp'
import SchedulesPage from './pages/Schedules'

function AppToaster() {
  const { theme } = useTheme()
  return (
    <Toaster
      theme={theme}
      position="bottom-right"
      richColors
      closeButton
      toastOptions={{ style: { fontFamily: 'var(--font-sans)' } }}
    />
  )
}

export default function App() {
  return (
    <ThemeProvider>
      <AuthProvider>
        <BrowserRouter>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route
              element={
                <RequireAuth>
                  <AppShell />
                </RequireAuth>
              }
            >
              <Route path="/dashboard" element={<DashboardPage />} />
              <Route path="/assets" element={<AssetsPage />} />
              <Route path="/tasks" element={<TasksPage />} />
              <Route path="/schedules" element={<SchedulesPage />} />
              <Route path="/templates" element={<TemplatesPage />} />
              <Route path="/tools" element={<ToolsPage />} />
              <Route path="/mcp-access" element={<McpPage />} />
            </Route>
            <Route path="/" element={<Navigate to="/dashboard" replace />} />
            <Route path="*" element={<Navigate to="/dashboard" replace />} />
          </Routes>
        </BrowserRouter>
        <AppToaster />
      </AuthProvider>
    </ThemeProvider>
  )
}
