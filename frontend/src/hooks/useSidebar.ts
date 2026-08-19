import { useCallback, useEffect, useState } from 'react'
import { useTheme } from '@mui/material/styles'
import useMediaQuery from '@mui/material/useMediaQuery'

// Ключи в localStorage, где хранятся выбранные пользователем режимы сайдбара.
const COLLAPSED_KEY = 'bbs.sidebar.collapsed'
const PINNED_KEY = 'bbs.sidebar.pinned'

function readFlag(key: string): boolean {
  try {
    return localStorage.getItem(key) === '1'
  } catch {
    return false
  }
}

function writeFlag(key: string, value: boolean) {
  try {
    localStorage.setItem(key, value ? '1' : '0')
  } catch {
    // localStorage может быть недоступен — молча игнорируем.
  }
}

export interface UseSidebarReturn {
  /** true, если текущий экран — телефон/планшет (< md). */
  isMobile: boolean
  /** Режим «только иконки» (свёрнутая узкая панель). */
  collapsed: boolean
  toggleCollapsed: () => void
  setCollapsed: (v: boolean) => void
  /** Закреплена ли узкая панель-рейка на экране (актуально для мобильных). */
  pinned: boolean
  togglePinned: () => void
  setPinned: (v: boolean) => void
  /** Открыта ли боковая панель-оверлей на мобильном. */
  mobileOpen: boolean
  openMobile: () => void
  closeMobile: () => void
  toggleMobile: () => void
}

/**
 * Общее состояние боковой панели для левого меню.
 *
 * Позволяет:
 * - переключаться между режимами «только иконки» и «иконки + текст»
 *   (значение сохраняется в localStorage, не сбрасывается при перезагрузке);
 * - в режиме «только иконки» закреплять узкую рейку на экране (фиксировать),
 *   чтобы она оставалась видимой всегда, а не выезжала оверлеем;
 * - на мобильных открывать панель как выдвижной экран поверх контента.
 */
export function useSidebar(): UseSidebarReturn {
  const theme = useTheme()
  // 'md' (900px) считается границей перехода на «мобильный» вид.
  const isMobile = useMediaQuery(theme.breakpoints.down('md'))

  const [collapsed, setCollapsed] = useState<boolean>(() => readFlag(COLLAPSED_KEY))
  const [pinned, setPinned] = useState<boolean>(() => readFlag(PINNED_KEY))
  const [mobileOpen, setMobileOpen] = useState(false)

  useEffect(() => writeFlag(COLLAPSED_KEY, collapsed), [collapsed])
  useEffect(() => writeFlag(PINNED_KEY, pinned), [pinned])

  // При расширении окна до десктопа закрываем выдвижной экран.
  useEffect(() => {
    if (!isMobile) setMobileOpen(false)
  }, [isMobile])

  const toggleCollapsed = useCallback(() => setCollapsed((v) => !v), [])
  const togglePinned = useCallback(() => setPinned((v) => !v), [])
  const openMobile = useCallback(() => setMobileOpen(true), [])
  const closeMobile = useCallback(() => setMobileOpen(false), [])
  const toggleMobile = useCallback(() => setMobileOpen((v) => !v), [])

  return {
    isMobile,
    collapsed,
    toggleCollapsed,
    setCollapsed,
    pinned,
    togglePinned,
    setPinned,
    mobileOpen,
    openMobile,
    closeMobile,
    toggleMobile,
  }
}
