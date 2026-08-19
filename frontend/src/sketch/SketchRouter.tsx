import { Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { useAuth } from '@/sketch/context/AuthContext'
import SketchLayout from '@/sketch/components/layout/SketchLayout'
import LoginPage from '@/sketch/pages/LoginPage'
import ForgotPasswordPage from './pages/auth/ForgotPasswordPage'
import ResetPasswordPage from './pages/auth/ResetPasswordPage'
import DashboardPage from '@/sketch/pages/DashboardPage'
import {
  InstructionsPage,
  TestsPage,
  CampaignsPage,
  AnalyticsPage,
  PwaPage,
} from '@/sketch/pages/modulePlaceholders'
import NotesPage from './pages/notes/NotesPage'
import NotificationsPage from './pages/notifications/NotificationsPage'
import EnterpriseProfilePage from './pages/enterprise/EnterpriseProfilePage'
import EmployeesPage from './pages/employees/EmployeesPage'
import EmployeeCreatePage from './pages/employees/EmployeeCreatePage'
import EmployeeCardPage from './pages/employees/EmployeeCardPage'
import OrgStructurePage from './pages/structure/OrgStructurePage'
import BillingPage from './pages/billing/BillingPage'
import JournalPage from './pages/journal/JournalPage'

/**
 * Маршруты наброска фронта АСУОП.
 * Вход открыт всегда (фейковый), остальные экраны требуют авторизации.
 */
function SketchRouter() {
  const { user } = useAuth()
  const location = useLocation()

  if (!user) {
    // Не авторизован — только auth-страницы (вход, сброс пароля).
    return (
      <Routes>
        <Route path="/sketch/login" element={<LoginPage />} />
        <Route path="/sketch/forgot-password" element={<ForgotPasswordPage />} />
        <Route path="/sketch/reset-password" element={<ResetPasswordPage />} />
        <Route path="*" element={<Navigate to="/sketch/login" replace />} />
      </Routes>
    )
  }

  return (
    <Routes>
      <Route path="/sketch/login" element={<Navigate to="/sketch/dashboard" replace />} />
      <Route element={<SketchLayout />}>
        <Route path="/sketch/dashboard" element={<DashboardPage />} />
        <Route path="/sketch/structure" element={<OrgStructurePage  />} />
        {/* Сотрудники (п. 4.2.3). Порядок важен: "new" объявлен до ":id",
            иначе он будет принят за идентификатор сотрудника.
            Старый адрес /sketch/personnel сохранён как редирект — на случай
            сохранённых ссылок и закладок. */}
        <Route path="/sketch/employees" element={<EmployeesPage />} />
        <Route path="/sketch/employees/new" element={<EmployeeCreatePage />} />
        <Route path="/sketch/employees/:id" element={<EmployeeCardPage />} />
        <Route
          path="/sketch/personnel"
          element={<Navigate to="/sketch/employees" replace />}
        />
        <Route path="/sketch/instructions" element={<InstructionsPage />} />
        <Route path="/sketch/tests" element={<TestsPage />} />
        <Route path="/sketch/campaigns" element={<CampaignsPage />} />
        <Route path="/sketch/analytics" element={<AnalyticsPage />} />
        <Route path="/sketch/notes" element={<NotesPage />} />
        <Route path="/sketch/notifications" element={<NotificationsPage />} />
        <Route path="/sketch/journal" element={<JournalPage />} />
        <Route path="/sketch/billing" element={<BillingPage />} />
        <Route path="/sketch/pwa" element={<PwaPage />} />
        <Route path="/sketch/enterprise" element={<EnterpriseProfilePage />} />
        <Route path="/sketch/*" element={<Navigate to="/sketch/dashboard" replace />} />
      </Route>
      <Route
        path="*"
        element={
          <Navigate
            to="/sketch/dashboard"
            replace
            state={{ from: location }}
          />
        }
      />
    </Routes>
  )
}

export default SketchRouter
