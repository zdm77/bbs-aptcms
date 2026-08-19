import { NavLink, Outlet, useLocation } from 'react-router-dom'
import {
  Avatar,
  Box,
  IconButton,
  Paper,
  Tooltip,
  Typography,
} from '@mui/material'
import {
  Business as BusinessIcon,
  Description as JournalIcon,
  Logout as LogoutIcon,
  OpenInNew as OpenInNewIcon,
  Settings as SettingsIcon,
  Menu as MenuIcon,
} from '@mui/icons-material'
import { useAdminAuth } from '../context/AdminAuthContext'
import { useSidebar } from '@/hooks/useSidebar'
import SidebarFrame from '@/components/layout/SidebarFrame'

// Навигация сгруппирована: справочники отдельно от системных разделов.
const NAV = [
  {
    group: 'Справочники',
    items: [
      { label: 'Предприятия', to: '/admin/enterprises', icon: <BusinessIcon fontSize="small" /> },
    ],
  },
{
    group: 'Система',
    items: [
      { label: 'Журнал', to: '/admin/logs', icon: <JournalIcon fontSize="small" /> },
      { label: 'Настройки', to: '/admin/settings', icon: <SettingsIcon fontSize="small" /> },
    ],
  },
]

// Плоский список — для поиска активного пункта по адресу.
const NAV_FLAT = NAV.flatMap((g) => g.items)

const ROLE_LABELS: Record<string, string> = {
  superadmin: 'Суперадминистратор',
  support: 'Поддержка',
  readonly: 'Только чтение',
}

function AdminLayout() {
  const { operator, logout } = useAdminAuth()
  const location = useLocation()
  const sb = useSidebar()

  const active = NAV_FLAT.find((n) => location.pathname.startsWith(n.to))

  // Закрываем мобильный оверлей после выбора пункта меню.
  const handleNavigate = () => {
    if (sb.isMobile) sb.closeMobile()
  }

  const renderBrand = (collapsed: boolean) => (
    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, px: collapsed ? 0 : 1.5 }}>
      <Box
        sx={{
          width: 32,
          height: 32,
          borderRadius: 1,
          bgcolor: '#f59e0b',
          color: '#0f172a',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          fontWeight: 'bold',
          fontSize: '0.8rem',
        }}
      >
        АО
      </Box>
      {!collapsed && (
        <Box>
          <Typography variant="subtitle2" sx={{ fontWeight: 700, letterSpacing: 1, lineHeight: 1.2 }}>
            АСУОП
          </Typography>
          <Typography variant="caption" sx={{ color: '#f59e0b' }}>
            Администрирование
          </Typography>
        </Box>
      )}
    </Box>
  )

  const renderNav = (collapsed: boolean) => (
    <>
      {NAV.map((group) => (
        <Box key={group.group}>
          {collapsed ? (
            <Box sx={{ mx: 2, my: 1.5, borderTop: '1px solid rgba(255,255,255,0.08)' }} />
          ) : (
            <Typography
              variant="overline"
              sx={{ px: 2, mt: 1, mb: 1, display: 'block', color: '#64748b', fontSize: '0.7rem' }}
            >
              {group.group}
            </Typography>
          )}
          {group.items.map((item) => {
            const isActive = active?.to === item.to
            const row = (
              <Box
                sx={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: collapsed ? 'center' : 'flex-start',
                  gap: collapsed ? 0 : 1.5,
                  px: collapsed ? 1.5 : 2,
                  py: collapsed ? 1.4 : 1.2,
                  cursor: 'pointer',
                  color: isActive ? '#fff' : '#a0aec0',
                  bgcolor: isActive ? 'rgba(255,255,255,0.1)' : 'transparent',
                  borderLeft: isActive ? '3px solid #f59e0b' : '3px solid transparent',
                  '&:hover': { bgcolor: 'rgba(255,255,255,0.05)', color: '#fff' },
                }}
              >
                {item.icon}
                {!collapsed && (
                  <Typography variant="body2" sx={{ fontWeight: isActive ? 600 : 400 }}>
                    {item.label}
                  </Typography>
                )}
              </Box>
            )
            return (
              <NavLink key={item.to} to={item.to} onClick={handleNavigate} style={{ textDecoration: 'none', color: 'inherit' }}>
                {collapsed ? (
                  <Tooltip title={item.label} placement="right">
                    {row}
                  </Tooltip>
                ) : (
                  row
                )}
              </NavLink>
            )
          })}
        </Box>
      ))}
    </>
  )

  const renderFooter = (collapsed: boolean) => (
    <Box
      sx={{
        display: 'flex',
        alignItems: 'center',
        justifyContent: collapsed ? 'center' : 'flex-start',
        gap: collapsed ? 0 : 1.5,
        p: 2,
        borderTop: '1px solid rgba(255,255,255,0.1)',
      }}
    >
      <Avatar sx={{ width: 36, height: 36, bgcolor: '#475569', fontSize: '0.9rem' }}>
        {operator?.email?.charAt(0).toUpperCase() ?? '?'}
      </Avatar>
      {!collapsed && (
        <Box sx={{ overflow: 'hidden', flex: 1 }}>
          <Typography variant="body2" noWrap sx={{ fontWeight: 600, lineHeight: 1.2 }}>
            {operator?.fullName || operator?.email}
          </Typography>
          <Typography variant="caption" sx={{ color: '#94a3b8' }}>
            {ROLE_LABELS[operator?.role ?? ''] ?? operator?.role}
          </Typography>
        </Box>
      )}
    </Box>
  )

  return (
    <Box sx={{ display: 'flex', minHeight: '100vh', bgcolor: '#f8fafc' }}>
      {/* Боковая панель (адаптивная). Тёмная, как в кабинете, но с другим
          акцентом — чтобы служебный контур нельзя было спутать с арендаторским. */}
      <SidebarFrame
        isMobile={sb.isMobile}
        mobileOpen={sb.mobileOpen}
        collapsed={sb.collapsed}
        pinned={sb.pinned}
        onToggleCollapsed={sb.toggleCollapsed}
        onTogglePinned={sb.togglePinned}
        onCloseMobile={sb.closeMobile}
        bgcolor="#0f172a"
        renderBrand={renderBrand}
        renderNav={renderNav}
        renderFooter={renderFooter}
      />

      <Box sx={{ flex: 1, display: 'flex', flexDirection: 'column', minWidth: 0 }}>
        <Paper
          elevation={0}
          sx={{
            p: 2,
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            borderBottom: '1px solid',
            borderColor: 'divider',
            bgcolor: '#fff',
          }}
        >
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
            {sb.isMobile && !sb.pinned && (
              <IconButton onClick={sb.openMobile}>
                <MenuIcon />
              </IconButton>
            )}
            <Box>
              <Typography variant="h5" sx={{ fontWeight: 700 }}>
                {active?.label ?? 'Администрирование'}
              </Typography>
              <Typography variant="body2" color="text.secondary">
                Служебный контур — действия применяются ко всем предприятиям
              </Typography>
            </Box>
          </Box>
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Tooltip title="Открыть кабинет предприятия">
              <IconButton component="a" href="/sketch/dashboard">
                <OpenInNewIcon />
              </IconButton>
            </Tooltip>
            <Tooltip title="Выйти">
              <IconButton onClick={logout}>
                <LogoutIcon />
              </IconButton>
            </Tooltip>
          </Box>
        </Paper>

        <Box sx={{ p: { xs: 2, md: 3 }, overflowY: 'auto', flex: 1 }}>
          <Outlet />
        </Box>
      </Box>
    </Box>
  )
}

export default AdminLayout


