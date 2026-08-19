/**
 * Глобальный тостер новых уведомлений.
 * Показывает только «новые» уведомления текущего пользователя (созданные после
 * последнего виденного). Плитки накапливаются одной под другой сверху справа;
 * не закрываются автоматически — только по крестику, клику или при переходе
 * в раздел «Уведомления».
 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { Box, Grow, IconButton, Paper, Typography } from '@mui/material'
import CloseIcon from '@mui/icons-material/Close'
import { useAuth } from '@/sketch/context/AuthContext'
import { fetchNotifications, markNotificationRead } from '@/sketch/services/notifications'
import type { AppNotification } from '@/sketch/pages/notifications/types'

interface Toast {
  key: string
  n: AppNotification
}

const POLL_MS = 25000
const NOTIFICATIONS_PATH = '/sketch/notifications'

function fmtTime(iso?: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
}

/** Цвет/иконка по типу уведомления (по макету Е.8). */
function typeBadge(type: string): { icon: string; bg: string; color: string } {
  switch (type) {
    case 'escalation':
    case 'employee_failed_test':
    case 'employee_missed_deadline':
    case 'campaign_completed':
      return { icon: '▲', bg: '#fbe4e4', color: '#b13333' }
    case 'appeal_submitted':
    case 'appeal_deadline_soon':
    case 'appeal_resolved':
    case 'open_answer_review':
      return { icon: '◆', bg: '#fdf1d8', color: '#8a6416' }
    default:
      return { icon: '◷', bg: '#eceff2', color: '#5b6875' }
  }
}

function ToastCard({ toast, onClose, onOpen }: { toast: Toast; onClose: () => void; onOpen: () => void }) {
  const badge = typeBadge(toast.n.type)
  return (
    <Paper
      onClick={onOpen}
      elevation={3}
      sx={{
        p: 1.5,
        display: 'flex',
        gap: 1.5,
        alignItems: 'flex-start',
        cursor: 'pointer',
        // Полностью непрозрачная, «монолитная» плитка поверх фона.
        bgcolor: '#ffffff',
        opacity: 1,
        '&:hover': { bgcolor: '#fafafa' },
      }}
    >
      <Box
        sx={{
          width: 28,
          height: 28,
          borderRadius: '6px',
          flexShrink: 0,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          fontSize: 14,
          bgcolor: badge.bg,
          color: badge.color,
          mt: 0.25,
        }}
      >
        {badge.icon}
      </Box>
      <Box sx={{ flex: 1, minWidth: 0 }}>
        <Typography variant="body2" sx={{ fontWeight: 600, lineHeight: 1.3, color: 'text.primary' }}>
          {toast.n.title}
        </Typography>
        <Typography variant="caption" color="text.secondary" sx={{ display: 'block', lineHeight: 1.4, mt: 0.5 }}>
          {toast.n.body}
        </Typography>
        <Typography variant="caption" color="text.disabled" sx={{ display: 'block', mt: 0.5 }}>
          {fmtTime(toast.n.created_at)}
        </Typography>
      </Box>
      <IconButton size="small" edge="end" sx={{ ml: 'auto', flexShrink: 0, mt: -0.5, mr: -0.5 }} onClick={(e) => { e.stopPropagation(); onClose() }}>
        <CloseIcon fontSize="small" />
      </IconButton>
    </Paper>
  )
}

export default function NotificationToaster() {
  const { user } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [toasts, setToasts] = useState<Toast[]>([])
  const shownRef = useRef<Set<string>>(new Set())
  const cursorRef = useRef<string | null>(null)
  const prevPathRef = useRef(location.pathname)

  const storageKey = user?.id ? `bbs-notif-lastseen-${user.id}` : null

  const dismiss = useCallback((key: string) => {
    setToasts((prev) => prev.filter((t) => t.key !== key))
  }, [])

  // Сброс состояния при смене пользователя.
  useEffect(() => {
    shownRef.current = new Set()
    cursorRef.current = null
    if (storageKey) {
      try {
        cursorRef.current = localStorage.getItem(storageKey)
      } catch {
        cursorRef.current = null
      }
    }
  }, [storageKey])

  // Переход в раздел «Уведомления» — закрываем все накопленные плитки.
  useEffect(() => {
    if (location.pathname === NOTIFICATIONS_PATH && prevPathRef.current !== NOTIFICATIONS_PATH) {
      setToasts([])
    }
    prevPathRef.current = location.pathname
  }, [location.pathname])

  useEffect(() => {
    if (!user) return

    const tick = async () => {
      try {
        const list = await fetchNotifications({ since: cursorRef.current ?? undefined, limit: 20 })
        // Первый запуск без курсора — только задаём нижнюю границу, ничего не тостим.
        if (cursorRef.current == null) {
          if (list.items.length > 0) {
            const newest = list.items[0].created_at
            cursorRef.current = newest
            if (storageKey) {
              try {
                localStorage.setItem(storageKey, newest)
              } catch {
                /* ignore */
              }
            }
          }
          return
        }

        const fresh = list.items.filter((n) => !shownRef.current.has(n.id))
        if (fresh.length === 0) return

        // Накопление: новые плитки кладём сверху стека, саму стеку не ограничиваем.
        setToasts((prev) => [...fresh.map((n) => ({ key: n.id, n } as Toast)), ...prev])
        const newest = fresh.reduce(
          (max, n) => (n.created_at > max ? n.created_at : max),
          fresh[0].created_at,
        )
        fresh.forEach((n) => shownRef.current.add(n.id))
        cursorRef.current = newest
        if (storageKey) {
          try {
            localStorage.setItem(storageKey, newest)
          } catch {
            /* ignore */
          }
        }
      } catch {
        // Сетевая/ресурсовая ошибка — пробуем на следующем тике.
      }
    }

    void tick()
    const timer = window.setInterval(tick, POLL_MS)
    return () => window.clearInterval(timer)
  }, [user, storageKey])

  const openToast = async (toast: Toast) => {
    const isNote = toast.n.related_entity_type === 'note'
    try {
      await markNotificationRead(toast.n.id)
    } catch {
      /* не блокируем переход при ошибке отметки */
    }
    dismiss(toast.key)
    navigate(isNote ? '/sketch/notes' : NOTIFICATIONS_PATH)
  }

  if (toasts.length === 0) return null

  return (
    <Box
      sx={{
        position: 'fixed',
        top: 16,
        right: 16,
        // Максимально возможный z-index: монолитно поверх всех слоёв (модалки,
        // меню, другого контента). Верхняя граница int32 по CSS — 2147483647.
        zIndex: 2147483000,
        display: 'flex',
        flexDirection: 'column',
        gap: 1,
        width: 340,
        maxWidth: 'calc(100vw - 32px)',
        maxHeight: 'calc(100vh - 32px)',
        overflowY: 'auto',
      }}
    >
      {toasts.map((t) => (
        <Grow key={t.key} in timeout={200}>
          <Box>
            <ToastCard
              toast={t}
              onClose={() => dismiss(t.key)}
              onOpen={() => openToast(t)}
            />
          </Box>
        </Grow>
      ))}
    </Box>
  )
}