import { Box, Drawer, IconButton, Tooltip } from '@mui/material'
import {
  ChevronLeft as ChevronLeftIcon,
  ChevronRight as ChevronRightIcon,
  MenuOpen as MenuOpenIcon,
  PushPin as PushPinIcon,
  PushPinOutlined as PushPinOutlinedIcon,
} from '@mui/icons-material'

/** Ширина развёрнутой панели (иконки + текст). */
export const SIDEBAR_FULL_WIDTH = 260
/** Ширина свёрнутой панели (только иконки). */
export const SIDEBAR_COLLAPSED_WIDTH = 72

interface SidebarFrameProps {
  isMobile: boolean
  mobileOpen: boolean
  collapsed: boolean
  pinned: boolean
  onToggleCollapsed: () => void
  onTogglePinned: () => void
  onCloseMobile: () => void
  /** Цвет фона панели (тёмный в обоих контурах). */
  bgcolor: string
  /** Рендер шапки (логотип + название), адаптивный к режиму collapsed. */
  renderBrand: (collapsed: boolean) => React.ReactNode
  /** Рендер пунктов меню, адаптивный к режиму collapsed. */
  renderNav: (collapsed: boolean) => React.ReactNode
  /** Низ панели (профиль пользователя / оператора). */
  renderFooter: (collapsed: boolean) => React.ReactNode
}

/**
 * Адаптивная боковая панель.
 *
 * - Десктоп: фиксированная колонка с кнопкой, которая переключает
 *   режимы «только иконки» / «иконки + текст».
 * - Мобильный: по умолчанию панель скрыта и открывается как выдвижной
 *   экран поверх контента. В режиме «только иконки» её можно закрепить
 *   (pinned), тогда она фиксируется на экране как узкая рейка.
 */
export default function SidebarFrame({
  isMobile,
  mobileOpen,
  collapsed,
  pinned,
  onToggleCollapsed,
  onTogglePinned,
  onCloseMobile,
  bgcolor,
  renderBrand,
  renderNav,
  renderFooter,
}: SidebarFrameProps) {
  const width = collapsed ? SIDEBAR_COLLAPSED_WIDTH : SIDEBAR_FULL_WIDTH

  // Показываем как оверлей только если панель не закреплена.
  const isOverlay = isMobile && !pinned

  // Содержимое панели (общая часть): шапка, меню, футер.
  const content = (
    <Box
      sx={{
        width,
        height: '100%',
        bgcolor,
        color: '#fff',
        display: 'flex',
        flexDirection: 'column',
        flexShrink: 0,
      }}
    >
      {/* Шапка: логотип + переключатель режима */}
      <Box
        sx={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: collapsed ? 'center' : 'space-between',
          gap: 1,
          py: collapsed ? 1.5 : 0.5,
          px: collapsed ? 0 : 1,
        }}
      >
        {renderBrand(collapsed)}
        {!collapsed && (
          <Tooltip title="Свернуть (только иконки)">
            <IconButton onClick={onToggleCollapsed} size="small" sx={{ color: '#94a3b8', '&:hover': { color: '#fff' } }}>
              <ChevronLeftIcon />
            </IconButton>
          </Tooltip>
        )}
      </Box>

      {/* В свёрнутом виде: кнопки «закрепить» (моб.) и «развернуть» */}
      {collapsed && (
        <Box
          sx={{
            display: 'flex',
            flexDirection: 'column',
            alignItems: 'center',
            gap: 0.5,
            pb: 1,
          }}
        >
          {isMobile && (
            <Tooltip title={pinned ? 'Открепить панель' : 'Зафиксировать панель'} placement="right">
              <IconButton
                onClick={onTogglePinned}
                size="small"
                sx={{ color: pinned ? '#60a5fa' : '#94a3b8', '&:hover': { color: '#fff' } }}
              >
                {pinned ? <PushPinIcon fontSize="inherit" /> : <PushPinOutlinedIcon fontSize="inherit" />}
              </IconButton>
            </Tooltip>
          )}
          <Tooltip title="Развернуть (иконки + текст)" placement="right">
            <IconButton onClick={onToggleCollapsed} size="small" sx={{ color: '#94a3b8', '&:hover': { color: '#fff' } }}>
              <ChevronRightIcon />
            </IconButton>
          </Tooltip>
        </Box>
      )}

      <Box sx={{ borderBottom: '1px solid rgba(255,255,255,0.1)' }} />

      {/* Навигация */}
      <Box
        sx={{
          flex: 1,
          overflowY: 'auto',
          py: 2,
          overflowX: 'hidden',
        }}
      >
        {renderNav(collapsed)}
      </Box>

      {/* Футер (профиль) */}
      {renderFooter(collapsed)}
    </Box>
  )

  // Мобильный + не закреплена: выдвижной экран поверх контента.
  if (isOverlay) {
    return (
      <Drawer
        variant="temporary"
        anchor="left"
        open={mobileOpen}
        onClose={onCloseMobile}
        ModalProps={{ keepMounted: true }}
        slotProps={{ paper: { sx: { bgcolor: 'transparent', boxShadow: 'none' } } }}
      >
        <Box sx={{ display: 'flex', height: '100%' }}>
          {content}
          <Tooltip title="Закрыть меню">
            <IconButton
              onClick={onCloseMobile}
              sx={{
                alignSelf: 'flex-start',
                m: 1,
                color: '#334155',
                bgcolor: '#e2e8f0',
                '&:hover': { bgcolor: '#cbd5e1' },
                zIndex: 2,
              }}
            >
              <MenuOpenIcon />
            </IconButton>
          </Tooltip>
        </Box>
      </Drawer>
    )
  }

  // Десктоп или закреплённая мобильная рейка: фиксированная колонка.
  return (
    <Box
      sx={{
        width,
        flexShrink: 0,
        transition: 'width 0.2s ease',
      }}
    >
      {content}
    </Box>
  )
}
