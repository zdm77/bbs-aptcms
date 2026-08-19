import { useLocation } from 'react-router-dom'
import SketchRouter from '@/sketch/SketchRouter'
import { AuthProvider } from '@/sketch/context/AuthContext'
import AdminRouter from '@/admin/AdminRouter'
//
// ФАЙЛ ОРИГИНАЛЬНЫХ СТРАНИЦ (сохранены, вызовы закомментированы по требованию ТЗ):
// «что есть сейчас не удаляй, а закомментировать вызовы компонент»
//
// import Layout from '@/components/layout/Layout'
// import HomePage from '@/pages/HomePage'
// import AboutPage from '@/pages/AboutPage'
// import BackendPage from '@/pages/BackendPage'
// import AdminkaPage from '@/pages/AdminkaPage'
// import NotFoundPage from '@/pages/NotFoundPage'

function App() {
  const { pathname } = useLocation()

  // Служебный контур администрирования отделён от кабинета предприятия
  // до отрисовки, а не через <Route>. Две причины:
  //   1. SketchRouter содержит catch-all "*" → /sketch/dashboard, который
  //      перехватил бы /admin;
  //   2. обернуть SketchRouter в <Route path="/*"> нельзя: внутри него
  //      маршруты заданы абсолютными путями, а React Router v6 запрещает
  //      абсолютные пути во вложенных Routes под "/*".
  // Побочный плюс: AdminRouter не оказывается внутри AuthProvider кабинета,
  // у админки собственная авторизация и собственный токен.
  if (pathname.startsWith('/admin')) {
    return <AdminRouter />
  }

  return (
    // Набросок фронта АСУОП. Подключён auth-контекст.
    <AuthProvider>
      <SketchRouter />
    </AuthProvider>
  )

  // ===== Оригинальная маршрутизация (закомментирована, не удалена) =====
  // <Routes>
  //   <Route path="/" element={<Layout />}>
  //     <Route index element={<HomePage />} />
  //     <Route path="about" element={<AboutPage />} />
  //     <Route path="backend" element={<BackendPage />} />
  //     <Route path="adminka" element={<AdminkaPage />} />
  //     <Route path="*" element={<NotFoundPage />} />
  //   </Route>
  // </Routes>
}

export default App
