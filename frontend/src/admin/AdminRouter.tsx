import { Navigate, Route, Routes } from 'react-router-dom'
import { AdminAuthProvider, useAdminAuth } from './context/AdminAuthContext'
import AdminLayout from './components/AdminLayout'
import AdminLoginPage from './pages/AdminLoginPage'
import EnterprisesPage from './pages/EnterprisesPage'
import EnterpriseCardPage from './pages/EnterpriseCardPage'
import SettingsPage from './pages/SettingsPage'
import LogsPage from './pages/LogsPage'
import LogsDetailPage from './pages/LogsDetailPage'

/**
 * Служебный контур администрирования платформы.
 * Полностью отделён от кабинета предприятия: своя авторизация,
 * свой токен в localStorage, свой набор маршрутов под /admin.
 */
function AdminRoutes() {
  const { operator } = useAdminAuth()

  if (!operator) {
    return (
      <Routes>
        <Route path="/admin/*" element={<AdminLoginPage />} />
      </Routes>
    )
  }

  return (
    <Routes>
      <Route element={<AdminLayout />}>
        <Route path="/admin/enterprises" element={<EnterprisesPage />} />
        <Route path="/admin/enterprises/:id" element={<EnterpriseCardPage />} />
        <Route path="/admin/settings" element={<SettingsPage />} />
        <Route path="/admin/logs" element={<LogsPage />} />
        <Route path="/admin/logs/:date" element={<LogsDetailPage />} />
        <Route path="/admin/*" element={<Navigate to="/admin/enterprises" replace />} />
      </Route>
    </Routes>
  )
}

function AdminRouter() {
  return (
    <AdminAuthProvider>
      <AdminRoutes />
    </AdminAuthProvider>
  )
}

export default AdminRouter
