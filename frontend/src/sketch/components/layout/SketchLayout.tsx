import { useState, useEffect } from 'react'
import { Outlet, useNavigate, NavLink, useLocation } from 'react-router-dom'
import {
  Alert,
  Avatar,
  Badge,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  IconButton,
  ListItemIcon,
  ListItemText,
  Menu,
  MenuItem,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material'
import {
  Notifications as NotificationsIcon,
  Dashboard as DashboardIcon,
  AccountTree as AccountTreeIcon,
  People as PeopleIcon,
  Description as DescriptionIcon,
  Quiz as QuizIcon,
  Assessment as AssessmentIcon,
  Send as SendIcon,
  CreditCard as CreditCardIcon,
  Folder as FolderIcon,
  Business as BusinessIcon,
  Logout as LogoutIcon,
  Note as NoteIcon,
  Settings as SettingsIcon,
  Lock as LockIcon,
  Person as PersonIcon,
  Menu as MenuIcon,
} from '@mui/icons-material'
// Импортируем обновленные типы
import type { Role } from '@/sketch/context/AuthContext'
import { useAuth, ROLE_LABELS } from '@/sketch/context/AuthContext'
import { fetchUnreadStats, NOTIFICATIONS_CHANGED } from '@/sketch/services/notifications'
import NotificationToaster from '@/sketch/components/NotificationToaster'
import { useSidebar } from '@/hooks/useSidebar'
import SidebarFrame from '@/components/layout/SidebarFrame'

interface SidebarNavItem {
  label: string
  to: string
  icon: React.ReactNode
  roles?: Role[] // Теперь использует новые роли: 'enterprise_admin', 'hr_specialist', etc.
}

// Обновленный список пунктов меню с новыми ролями
const SIDEBAR_ITEMS: (SidebarNavItem | { label: string; type: 'group' })[] = [
  { 
    label: 'Дашборд', 
    to: '/sketch/dashboard', 
    icon: <DashboardIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist', 'department_head'] 
  },
  { label: 'Персонал', type: 'group' },
  { 
    label: 'Оргструктура', 
    to: '/sketch/structure', 
    icon: <AccountTreeIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { 
    label: 'Сотрудники', 
    to: '/sketch/personnel', 
    icon: <PeopleIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { 
    label: 'Заметки', 
    to: '/sketch/notes', 
    icon: <NoteIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { label: 'Обучение', type: 'group' },
  { 
    label: 'Инструкции (ИИ)', 
    to: '/sketch/instructions', 
    icon: <DescriptionIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { 
    label: 'Тесты (ИИ)', 
    to: '/sketch/tests', 
    icon: <QuizIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { 
    label: 'Реестры и аналитика', 
    to: '/sketch/analytics', 
    icon: <AssessmentIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { label: 'Коммуникация', type: 'group' },
  { 
    label: 'Рассылки', 
    to: '/sketch/campaigns', 
    icon: <SendIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { 
    label: 'Уведомления', 
    to: '/sketch/notifications', 
    icon: <NotificationBell />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { label: 'Предприятие', type: 'group' },
  { 
    label: 'Тариф и биллинг', 
    to: '/sketch/billing', 
    icon: <CreditCardIcon fontSize="small" />, 
    roles: ['enterprise_admin'] 
  },
  { 
    label: 'Документы', 
    to: '/sketch/documents', 
    icon: <FolderIcon fontSize="small" />, 
    roles: ['enterprise_admin', 'hr_specialist'] 
  },
  { 
    label: 'Профиль предприятия', 
    to: '/sketch/enterprise', 
    icon: <BusinessIcon fontSize="small" />, 
    roles: ['enterprise_admin'] 
  },
  { 
    label: 'Журнал операций', 
    to: '/sketch/journal', 
    icon: <AssessmentIcon fontSize="small" />, 
    roles: ['enterprise_admin'] 
  },
]

// --- Вспомогательные компоненты ---

/**
 * Разделы, недоступные в режиме «Попробовать» (ТЗ 00_Изменение_системы_входа):
 * исходящие рассылки, финансы/биллинг, журнал, документы и запись профиля —
 * требуют создания организации (ЕГРЮЛ-гейт).
 */
const DRAFT_RESTRICTED_PATHS = new Set<string>([
  '/sketch/campaigns',
  '/sketch/billing',
  '/sketch/documents',
  '/sketch/journal',
  '/sketch/notifications',
])

// 'Профиль предприятия' в draft-режиме не скрывается: там создаётся организация
// (заполнение сведений = регистрация, ЕГРЮЛ-проверка).

function SidebarItem({
  icon,
  label,
  active = false,
  to,
  collapsed = false,
  onNavigate,
}: {
  icon: React.ReactNode
  label: string
  active?: boolean
  to?: string
  collapsed?: boolean
  onNavigate?: () => void
}) {
  const inner = (
    <Box
      sx={{
        display: 'flex',
        flexDirection: 'row',
        alignItems: 'center',
        gap: collapsed ? 0 : 1.5,
        px: collapsed ? 1.5 : 2,
        py: collapsed ? 1.4 : 1.2,
        justifyContent: collapsed ? 'center' : 'flex-start',
        cursor: 'pointer',
        color: active ? '#fff' : '#a0aec0',
        bgcolor: active ? 'rgba(255,255,255,0.1)' : 'transparent',
        borderLeft: active ? '3px solid #60a5fa' : '3px solid transparent',
        '&:hover': { bgcolor: 'rgba(255,255,255,0.05)', color: '#fff' },
        transition: 'all 0.2s',
      }}
    >
      {icon}
      {!collapsed && (
        <Typography variant="body2" sx={{ fontWeight: active ? 600 : 400 }}>
          {label}
        </Typography>
      )}
    </Box>
  )

  let node: React.ReactNode = inner
  if (collapsed) {
    node = (
      <Tooltip title={label} placement="right">
        {inner}
      </Tooltip>
    )
  }

  if (to) {
    return (
      <NavLink
        to={to}
        onClick={onNavigate}
        style={{ width: '100%', textDecoration: 'none', color: 'inherit' }}
      >
        {node}
      </NavLink>
    )
  }
  return node
}

function GroupLabel({ children, collapsed }: { children: React.ReactNode; collapsed?: boolean }) {
  if (collapsed) {
    return <Box sx={{ mx: 2, my: 1.5, borderTop: '1px solid rgba(255,255,255,0.08)' }} />
  }
  return (
    <Typography variant="overline" sx={{ px: 2, mt: 2, mb: 1, display: 'block', color: '#64748b', fontSize: '0.7rem' }}>
      {children}
    </Typography>
  )
}

/**
 * Иконка-бейдж числа непрочитанных уведомлений в сайдбаре (п. 4.2.9).
 * Счётчик обновляется при монтировании и периодически.
 */
function NotificationBell() {
  const [count, setCount] = useState(0)

  useEffect(() => {
    let mounted = true
    const refresh = async () => {
      try {
        const s = await fetchUnreadStats()
        if (mounted) setCount(s.total)
      } catch {
        // Раздел недоступен роли / временная ошибка — молча скрываем счётчик.
      }
    }
    void refresh()
    const t = setInterval(refresh, 30000)
    const onChanged = () => void refresh()
    window.addEventListener(NOTIFICATIONS_CHANGED, onChanged)
    return () => {
      mounted = false
      clearInterval(t)
      window.removeEventListener(NOTIFICATIONS_CHANGED, onChanged)
    }
  }, [])

  return (
    <Badge badgeContent={count} color="error" invisible={count === 0}>
      <NotificationsIcon fontSize="small" />
    </Badge>
  )
}

// --- Основной компонент ---

function SketchLayout() {
  const { user, logout, setPassword } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [userMenuAnchor, setUserMenuAnchor] = useState<null | HTMLElement>(null)
  const sb = useSidebar()
  const isDraft = user?.status === 'draft'

  // Диалог задания/смены пароля (для штатного входа).
  const [passOpen, setPassOpen] = useState(false)
  const [passForm, setPassForm] = useState({ current: '', next: '', confirm: '' })
  const [passSaving, setPassSaving] = useState(false)
  const [passMsg, setPassMsg] = useState<string | null>(null)
  const [passError, setPassError] = useState<string | null>(null)

  const handleChangePassword = async () => {
    if (passForm.next.length < 6) {
      setPassError('Пароль должен быть не короче 6 символов')
      return
    }
    if (passForm.next !== passForm.confirm) {
      setPassError('Пароли не совпадают')
      return
    }
    setPassSaving(true)
    setPassError(null)
    setPassMsg(null)
    try {
      await setPassword(passForm.next, passForm.current || undefined)
      setPassMsg('Пароль сохранён')
      setPassForm({ current: '', next: '', confirm: '' })
    } catch (err: any) {
      setPassError(err.message || 'Не удалось сменить пароль')
    } finally {
      setPassSaving(false)
    }
  }

  const handleLogout = () => {
    setUserMenuAnchor(null)
    logout()
    navigate('/sketch/login')
  }

  const handleUserMenuOpen = (event: React.MouseEvent<HTMLElement>) => {
    setUserMenuAnchor(event.currentTarget)
  }

  const handleUserMenuClose = () => {
    setUserMenuAnchor(null)
  }

  // Закрываем мобильный оверлей после выбора пункта меню.
  const handleNavigate = () => {
    if (sb.isMobile) sb.closeMobile()
  }

// Получаем label роли, если она есть в ROLE_LABELS
  // user.role теперь приходит с бэкенда ('enterprise_admin' и т.д.)
  const roleTitle = (user?.role && ROLE_LABELS[user.role]) || 'Сотрудник'
  // В режиме «Попробовать» роль-лейбл не показываем (это ещё не предприятие).
  const title = isDraft ? 'Режим «Попробовать»' : roleTitle

  // Фильтрация меню по ролям
  // Если у пункта нет поля roles, он виден всем.
  // Если есть, проверяем включена ли текущая роль пользователя в список.
  const visibleSidebarItems = SIDEBAR_ITEMS.filter((item) => {
    if ('type' in item) return true // Группы видны всегда
    if (!item.roles) return true
    if (!user) return false
    if (!item.roles.includes(user.role)) return false
    // Draft-режим: скрываем разделы, требующие организации.
    if (isDraft && 'to' in item && DRAFT_RESTRICTED_PATHS.has(item.to)) return false
    return true
  })

  const renderNav = (collapsed: boolean) => (
    <>
      {visibleSidebarItems.map((item, index) => {
        if ('type' in item) {
          return (
            <GroupLabel key={`group-${index}`} collapsed={collapsed}>
              {item.label}
            </GroupLabel>
          )
        }
        const isActive = item.to === location.pathname
        return (
          <SidebarItem
            key={item.label}
            icon={item.icon}
            label={item.label}
            active={isActive}
            to={item.to}
            collapsed={collapsed}
            onNavigate={handleNavigate}
          />
        )
      })}
    </>
  )

  const renderBrand = (collapsed: boolean) => (
    <Box sx={{ display: 'flex', flexDirection: 'row', alignItems: 'center', gap: 1, px: collapsed ? 0 : 1.5 }}>
      <Box sx={{ width: 32, height: 32, borderRadius: 1, bgcolor: '#3b82f6', display: 'flex', alignItems: 'center', justifyContent: 'center', fontWeight: 'bold', fontSize: '0.8rem' }}>
        АО
      </Box>
      {!collapsed && (
        <Typography variant="h6" sx={{ fontWeight: 700, letterSpacing: 1 }}>АСУОП</Typography>
      )}
    </Box>
  )

  const renderFooter = (collapsed: boolean) => (
    <Box
      onClick={handleUserMenuOpen}
      sx={{
        display: 'flex',
        flexDirection: 'row',
        alignItems: 'center',
        justifyContent: collapsed ? 'center' : 'flex-start',
        gap: collapsed ? 0 : 1.5,
        p: 2,
        borderTop: '1px solid rgba(255,255,255,0.1)',
        cursor: 'pointer',
        '&:hover': { bgcolor: 'rgba(255,255,255,0.05)' },
        transition: 'background-color 0.2s',
      }}
    >
      <Avatar sx={{ width: 36, height: 36, bgcolor: '#475569', fontSize: '0.9rem' }}>
        {user?.email?.charAt(0).toUpperCase() ?? '?'}
      </Avatar>
      {!collapsed && (
        <Box sx={{ overflow: 'hidden', flex: 1 }}>
          <Typography variant="body2" sx={{ fontWeight: 600, lineHeight: 1.2, whiteSpace: 'nowrap', textOverflow: 'ellipsis', overflow: 'hidden' }}>
            {user?.email?.split('@')[0] ?? 'Гость'}
          </Typography>
          <Typography variant="caption" sx={{ color: '#94a3b8', display: 'block', whiteSpace: 'nowrap', textOverflow: 'ellipsis', overflow: 'hidden' }}>
            {title}
          </Typography>
        </Box>
      )}
    </Box>
  )

  return (
    <Box sx={{ display: 'flex', minHeight: '100vh', bgcolor: '#f8fafc' }}>
      {/* ЛЕВАЯ ПАНЕЛЬ (адаптивная) */}
      <SidebarFrame
        isMobile={sb.isMobile}
        mobileOpen={sb.mobileOpen}
        collapsed={sb.collapsed}
        pinned={sb.pinned}
        onToggleCollapsed={sb.toggleCollapsed}
        onTogglePinned={sb.togglePinned}
        onCloseMobile={sb.closeMobile}
        bgcolor="#1e293b"
        renderBrand={renderBrand}
        renderNav={renderNav}
        renderFooter={renderFooter}
      />

      {/* ОСНОВНОЙ КОНТЕНТ */}
      <Box sx={{ flex: 1, display: 'flex', flexDirection: 'column', minWidth: 0 }}>
        {/* Мобильная шапка с гамбургером (скрыта, когда панель закреплена) */}
        {sb.isMobile && !sb.pinned && (
          <Box
            sx={{
              display: 'flex',
              alignItems: 'center',
              gap: 1,
              px: 1,
              height: 56,
              bgcolor: '#1e293b',
              color: '#fff',
              flexShrink: 0,
            }}
          >
            <IconButton onClick={sb.openMobile} sx={{ color: '#fff' }}>
              <MenuIcon />
            </IconButton>
            <Typography variant="h6" sx={{ fontWeight: 700, letterSpacing: 1 }}>АСУОП</Typography>
          </Box>
        )}

{/* SCROLLABLE CONTENT */}
        <Box
          sx={{
            p: { xs: 2, md: 3 },
            overflowY: 'auto',
            flex: 1,
          }}
        >
          {isDraft && (
            <Alert
              severity="info"
              sx={{ mb: 2 }}
              action={
                <Button color="inherit" size="small" onClick={() => navigate('/sketch/enterprise')}>
                  Заполнить профиль
                </Button>
              }
            >
              Вы в режиме «Попробовать» — видите рабочее пространство без регистрации, но с
              ограничениями. Заполните «Профиль предприятия», чтобы создать организацию и
              открыть полный функционал (рассылки, биллинг, журнал).
            </Alert>
          )}

          {isDraft && DRAFT_RESTRICTED_PATHS.has(location.pathname) ? (
            <Box sx={{ p: 3, bgcolor: '#fff', borderRadius: 2, border: '1px solid #e2e8f0' }}>
              <Alert severity="warning">
                Раздел недоступен в режиме «Попробовать». Доступен после создания организации
                (заполнение «Профиля предприятия», ЕГРЮЛ-проверка ИНН).
              </Alert>
              <Button variant="contained" sx={{ mt: 2 }} onClick={() => navigate('/sketch/enterprise')}>
                Создать организацию
              </Button>
            </Box>
          ) : (
            <Outlet />
          )}
        </Box>
      </Box>

      <Menu
        anchorEl={userMenuAnchor}
        open={Boolean(userMenuAnchor)}
        onClose={handleUserMenuClose}
        anchorOrigin={{ vertical: 'top', horizontal: 'right' }}
        transformOrigin={{ vertical: 'bottom', horizontal: 'left' }}
        slotProps={{ paper: { sx: { minWidth: 200 } } }}
      >
        <MenuItem
          onClick={() => {
            handleUserMenuClose()
            navigate('/sketch/enterprise')
          }}
        >
          <ListItemIcon>
            <SettingsIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>Настройки</ListItemText>
        </MenuItem>
<MenuItem
          onClick={() => {
            handleUserMenuClose()
            navigate('/sketch/enterprise')
          }}
        >
          <ListItemIcon>
            <PersonIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>Профиль</ListItemText>
        </MenuItem>
        <MenuItem
          onClick={() => {
            handleUserMenuClose()
            setPassForm({ current: '', next: '', confirm: '' })
            setPassError(null)
            setPassMsg(null)
            setPassOpen(true)
          }}
        >
          <ListItemIcon>
            <LockIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>Задать / сменить пароль</ListItemText>
        </MenuItem>
        <Divider />
        <MenuItem onClick={handleLogout} sx={{ color: 'error.main' }}>
          <ListItemIcon sx={{ color: 'error.main' }}>
            <LogoutIcon fontSize="small" />
          </ListItemIcon>
          <ListItemText>Выход</ListItemText>
        </MenuItem>
      </Menu>

{/* Глобальные всплывающие плитки новых уведомлений */}
      <NotificationToaster />

      {/* Диалог задания/смены пароля для штатного входа */}
      <Dialog open={passOpen} onClose={() => setPassOpen(false)} fullWidth maxWidth="xs">
        <DialogTitle>Задать / сменить пароль</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <Typography variant="body2" color="text.secondary">
              Задайте пароль, чтобы входить по паролю и логину (после входа по коду).
            </Typography>
            <TextField
              label="Текущий пароль" type="password" fullWidth size="small"
              value={passForm.current}
              onChange={(e) => setPassForm({ ...passForm, current: e.target.value })}
              helperText="Оставьте пустым, если пароль ещё не задан (вход был по коду)"
            />
            <TextField
              label="Новый пароль" type="password" fullWidth size="small"
              value={passForm.next}
              onChange={(e) => setPassForm({ ...passForm, next: e.target.value })}
            />
            <TextField
              label="Повторите пароль" type="password" fullWidth size="small"
              value={passForm.confirm}
              onChange={(e) => setPassForm({ ...passForm, confirm: e.target.value })}
            />
            {passError && <Alert severity="error">{passError}</Alert>}
            {passMsg && <Alert severity="success">{passMsg}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setPassOpen(false)}>Закрыть</Button>
          <Button variant="contained" disabled={passSaving} onClick={handleChangePassword}>
            {passSaving ? 'Сохранение...' : 'Сохранить'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}

export default SketchLayout

