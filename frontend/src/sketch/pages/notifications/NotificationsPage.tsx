import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  Grid,
  MenuItem,
  Paper,
  Select,
  Tab,
  Tabs,
  TextField,
  Typography,
} from '@mui/material'
import { Schedule as ScheduleIcon } from '@mui/icons-material'
import { errorMessage } from '@/sketch/services/enterprise'
import { fetchHrDepartments } from '@/sketch/services/hr'
import { notificationsChanged } from '@/sketch/services/notifications'
import {
  fetchNotifications,
  fetchUnreadStats,
  markAllNotificationsRead,
  markNotificationRead,
  runNotificationAction,
} from '@/sketch/services/notifications'
import {
  type AppNotification,
  type ActionResponse,
  type GroupKey,
  type UnreadStats,
} from './types'

/** Цвет/иконка по типу уведомления (макет Е.8: красный/жёлтый/синий/серый). */
function typeMeta(type: string): { icon: string; bg: string; color: string } {
  switch (type) {
    case 'escalation':
    case 'employee_failed_test':
    case 'employee_missed_deadline':
      return { icon: '▲', bg: '#fbe4e4', color: '#b13333' }
    case 'campaign_completed':
    case 'assignment_new':
    case 'assignment_reminder':
    case 'assignment_overdue':
      return { icon: '≡', bg: '#e4edfa', color: '#2f5f9e' }
    case 'appeal_submitted':
    case 'appeal_deadline_soon':
    case 'appeal_resolved':
    case 'open_answer_review':
      return { icon: '◆', bg: '#fdf1d8', color: '#8a6416' }
    default:
      return { icon: '◷', bg: '#eceff2', color: '#5b6875' }
  }
}

// Группа → тип(ы) для клиентской фильтрации по активной вкладке.
const TAB_FILTERS: Record<GroupKey, (n: AppNotification) => boolean> = {
  all: () => true,
  unread: (n) => !n.is_read,
  escalations: (n) => ['escalation', 'employee_failed_test', 'employee_missed_deadline', 'campaign_completed'].includes(n.type),
  appeals: (n) => ['appeal_submitted', 'appeal_deadline_soon', 'appeal_resolved', 'open_answer_review'].includes(n.type),
  reminders: (n) => n.type === 'note_reminder',
  other: () => false,
}

const TABS: { key: GroupKey; label: string }[] = [
  { key: 'all', label: 'Все' },
  { key: 'unread', label: 'Непрочитанные' },
  { key: 'escalations', label: 'Эскалации' },
  { key: 'appeals', label: 'Апелляции' },
  { key: 'reminders', label: 'Напоминания' },
]

/** Время в стиле макета: сегодня HH:MM / вчера HH:MM / ДД.ММ HH:MM. */
function fmtWireTime(iso?: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const now = new Date()
  const startToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
  const t = d.getTime()
  const hm = d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
  if (t >= startToday) return `сегодня ${hm}`
  if (t >= startToday - 86400000) return `вчера ${hm}`
  const dd = String(d.getDate()).padStart(2, '0')
  const mm = String(d.getMonth() + 1).padStart(2, '0')
  return `${dd}.${mm} ${hm}`
}

function fmtDateTime(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return `${d.toLocaleDateString('ru-RU')} ${d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })}`
}

function periodFromDays(days: number): string {
  const d = new Date()
  d.setDate(d.getDate() - days)
  return d.toISOString().slice(0, 10)
}

interface SnoozeState {
  notification: AppNotification
  date: string
  intTime: string
}

export default function NotificationsPage() {
  const navigate = useNavigate()

  const [items, setItems] = useState<AppNotification[]>([])
  const [total, setTotal] = useState(0)
  const [stats, setStats] = useState<UnreadStats>({ total: 0, escalations: 0, appeals: 0, reminders: 0, other: 0 })
  const [departments, setDepartments] = useState<{ id: string; name: string }[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const [tab, setTab] = useState<GroupKey>('all')
  const [search, setSearch] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [period, setPeriod] = useState('7') // по умолчанию — за последние 7 дней
  const [departmentId, setDepartmentId] = useState('')
  const [campaignId, setCampaignId] = useState('')

  const [snooze, setSnooze] = useState<SnoozeState | null>(null)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!notice) return
    const t = setTimeout(() => setNotice(null), 5000)
    return () => clearTimeout(t)
  }, [notice])

  const loadAux = useCallback(async () => {
    try {
      const depts = await fetchHrDepartments()
      setDepartments(depts.map((d) => ({ id: d.id, name: d.name })))
    } catch {
      /* не критично */
    }
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [list, s] = await Promise.all([
        fetchNotifications({
          search: debouncedSearch || undefined,
          departmentId: departmentId || undefined,
          campaignId: campaignId || undefined,
          from: period === 'all' ? undefined : periodFromDays(Number(period)),
          limit: 200,
        }),
        fetchUnreadStats(),
      ])
      setItems(list.items)
      setTotal(list.total)
      setStats(s)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить уведомления'))
    } finally {
      setLoading(false)
    }
  }, [debouncedSearch, departmentId, campaignId, period])

  useEffect(() => {
    const t = setTimeout(() => setDebouncedSearch(search), 400)
    return () => clearTimeout(t)
  }, [search])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    void loadAux()
  }, [loadAux])

  const unreadTotal = stats.total

  const visible = useMemo(() => {
    const f = TAB_FILTERS[tab]
    return items.filter(f)
  }, [tab, items])

  const tabLabel = (key: GroupKey) => {
    switch (key) {
      case 'all':
        return total
      case 'unread':
        return unreadTotal
      case 'escalations':
        return stats.escalations
      case 'appeals':
        return stats.appeals
      case 'reminders':
        return stats.reminders
    }
  }

  const handleMarkRead = async (n: AppNotification) => {
    setError(null)
    try {
      await markNotificationRead(n.id)
      await load()
      notificationsChanged()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось отметить уведомление прочитанным'))
    }
  }

  const handleMarkAllRead = async () => {
    setError(null)
    try {
      await markAllNotificationsRead()
      await load()
      notificationsChanged()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось отметить все уведомления прочитанными'))
    }
  }

  const handleAction = async (n: AppNotification, action: string) => {
    setError(null)
    try {
      await runNotificationAction(n.id, action)
      if (action === 'open_note') {
        notificationsChanged()
        navigate('/sketch/notes')
        return
      }
      await load()
      notificationsChanged()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось выполнить действие'))
    }
  }

  const openSnooze = (n: AppNotification) => {
    const d = new Date()
    d.setDate(d.getDate() + 3) // по макету Е.8 — «Отложить на 3 дня»
    const date = d.toISOString().slice(0, 10)
    const h = String(d.getHours()).padStart(2, '0')
    const min = String(d.getMinutes()).padStart(2, '0')
    setSnooze({ notification: n, date, intTime: `${h}:${min}` })
  }

  const confirmSnooze = async () => {
    if (!snooze) return
    setSaving(true)
    setError(null)
    try {
      const d = new Date(`${snooze.date}T${snooze.intTime}`)
      if (Number.isNaN(d.getTime())) {
        setError('Укажите корректные дату и время')
        setSaving(false)
        return
      }
      const res: ActionResponse = await runNotificationAction(
        snooze.notification.id,
        'snooze_reminder',
        { remind_at: d.toISOString() },
      )
      setSnooze(null)
      setNotice(res.remindAt ? `Напоминание перенесено на ${fmtDateTime(res.remindAt)}` : null)
      await load()
      notificationsChanged()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось отложить напоминание'))
    } finally {
      setSaving(false)
    }
  }

  const headerSub = `Центр уведомлений кадровика — ${unreadTotal} непрочитанных`

  return (
    <Box>
      {/* Шапка (макет Е.8) */}
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-end', gap: 2, flexWrap: 'wrap', mb: 2 }}>
        <Box>
          <Typography variant="h4" sx={{ fontWeight: 700 }}>
            Уведомления
          </Typography>
          <Typography variant="body2" color="text.secondary">
            {headerSub}
          </Typography>
        </Box>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button
            variant="outlined"
            disabled={unreadTotal === 0}
            onClick={handleMarkAllRead}
          >
            Отметить все прочитанными
          </Button>
          <Button variant="text" color="primary" onClick={() => setNotice('Настройки уведомлений — вне текущего этапа')}>
            Настройки уведомлений
          </Button>
        </Box>
      </Box>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
      {notice && (
        <Alert severity="success" sx={{ mb: 2 }} onClose={() => setNotice(null)}>
          {notice}
        </Alert>
      )}

      {/* Вкладки с пилюлями-счётчиками (макет Е.8) */}
      <Tabs value={tab} onChange={(_, v: GroupKey) => setTab(v)} sx={{ borderBottom: 1, borderColor: 'divider', mb: 0 }}>
        {TABS.map((t) => (
          <Tab
            key={t.key}
            value={t.key}
            label={
              <span>
                {t.label}{' '}
                <Typography component="span" variant="caption" sx={{ color: t.key === 'all' ? 'text.secondary' : 'error.main', fontWeight: 700 }}>
                  {tabLabel(t.key)}
                </Typography>
              </span>
            }
          />
        ))}
      </Tabs>

      {/* Фильтры (макет Е.8: Период / Подразделение / Кампания / Поиск).
          Три выпадающих — компактные, поиск занимает оставшуюся ширину. */}
      <Paper variant="outlined" sx={{ borderTop: 'none', borderTopLeftRadius: 0, borderTopRightRadius: 0, px: 1.5, py: 1, mb: 2 }}>
        <Box sx={{ display: 'flex', gap: 1, alignItems: 'center', flexWrap: 'wrap' }}>
          <FormControl size="small" sx={{ minWidth: 190 }}>
            <Select value={period} onChange={(e) => setPeriod(e.target.value)} displayEmpty>
              <MenuItem value="7">Период: 7 дней</MenuItem>
              <MenuItem value="30">Период: 30 дней</MenuItem>
              <MenuItem value="all">Период: все время</MenuItem>
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 190 }}>
            <Select value={departmentId} onChange={(e) => setDepartmentId(e.target.value)} displayEmpty>
              <MenuItem value="">Подразделение: все</MenuItem>
              {departments.map((d) => (
                <MenuItem key={d.id} value={d.id}>
                  {d.name}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <FormControl size="small" sx={{ minWidth: 150 }}>
            <Select value={campaignId} onChange={(e) => setCampaignId(e.target.value)} displayEmpty>
              <MenuItem value="">Кампания: все</MenuItem>
            </Select>
          </FormControl>
          <TextField
            size="small"
            placeholder="Поиск по тексту уведомления…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            sx={{ flex: 1, minWidth: 200 }}
          />
        </Box>
      </Paper>

      {/* Список уведомлений */}
      <Paper
        variant="outlined"
        sx={{
          overflow: 'hidden',
          '> :last-child': { borderRadius: '0 0 4px 4px' },
          '& .notif.unread': { bgcolor: '#f7fafd' },
        }}
      >
        {loading ? (
          <Box sx={{ p: 2 }}>
            <Typography color="text.secondary">Загрузка…</Typography>
          </Box>
        ) : visible.length === 0 ? (
          <Box sx={{ p: 2 }}>
            <Typography color="text.secondary">Уведомлений по заданным условиям нет</Typography>
          </Box>
        ) : (
          <Box>
            {visible.map((n) => (
              <NotificationRow
                key={n.id}
                n={n}
                onMarkRead={() => handleMarkRead(n)}
                onAction={(a) => handleAction(n, a)}
                onSnooze={() => openSnooze(n)}
              />
            ))}
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', px: 1.5, py: 1 }}>
              <Typography variant="caption" color="text.secondary">
                Показано {visible.length} из {total} · уведомления хранятся 90 дней
              </Typography>
            </Box>
          </Box>
        )}
      </Paper>

      <SnoozeDialog
        open={Boolean(snooze)}
        state={snooze}
        saving={saving}
        onDate={setSnooze}
        onClose={() => setSnooze(null)}
        onConfirm={confirmSnooze}
      />
    </Box>
  )
}

function NotificationRow({
  n,
  onMarkRead,
  onAction,
  onSnooze,
}: {
  n: AppNotification
  onMarkRead: () => void
  onAction: (action: string) => void
  onSnooze: () => void
}) {
  const meta = typeMeta(n.type)
  return (
    <Box
      className={!n.is_read ? 'notif unread' : 'notif'}
      sx={{
        display: 'flex',
        gap: 1.5,
        p: 1.5,
        borderBottom: '1px solid #eef1f4',
        '&:last-of-type': { borderBottom: 'none' },
        alignItems: 'flex-start',
      }}
    >
      <Box
        sx={{
          width: 26,
          height: 26,
          borderRadius: '5px',
          flexShrink: 0,
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          fontSize: 13,
          bgcolor: meta.bg,
          color: meta.color,
          mt: 0.25,
        }}
      >
        {meta.icon}
      </Box>
      <Box sx={{ flex: 1, minWidth: 0 }}>
        <Typography variant="body2" sx={{ fontWeight: n.is_read ? 500 : 700, lineHeight: 1.4 }}>
          {n.title}
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ lineHeight: 1.5, mt: 0.25, whiteSpace: 'pre-wrap' }}>
          {n.body}
        </Typography>
        <Box sx={{ display: 'flex', gap: 2, mt: 0.5, flexWrap: 'wrap', alignItems: 'center' }}>
          {!n.is_read && (
            <Button size="small" sx={{ minWidth: 0, px: 0.5 }} onClick={onMarkRead}>
              Отметить прочитанным
            </Button>
          )}
          {n.quick_actions.map((qa) =>
            qa.action === 'open_note' ? (
              <Button key={qa.action} size="small" sx={{ minWidth: 0, px: 0.5 }} onClick={() => onAction('open_note')}>
                {qa.label}
              </Button>
            ) : qa.action === 'snooze_reminder' ? (
              <Button
                key={qa.action}
                size="small"
                sx={{ minWidth: 0, px: 0.5 }}
                startIcon={<ScheduleIcon fontSize="inherit" />}
                onClick={onSnooze}
              >
                {qa.label}
              </Button>
            ) : null,
          )}
          {n.remind_at && (
            <Typography variant="caption" color="text.disabled">
              напоминание: {fmtDateTime(n.remind_at)}
            </Typography>
          )}
        </Box>
      </Box>
      <Box sx={{ pl: 1 }}>
        <Typography variant="caption" color="text.secondary" sx={{ whiteSpace: 'nowrap', fontSize: 12 }}>
          {fmtWireTime(n.created_at)}
        </Typography>
      </Box>
    </Box>
  )
}

function SnoozeDialog({
  open,
  state,
  saving,
  onDate,
  onClose,
  onConfirm,
}: {
  open: boolean
  state: SnoozeState | null
  saving: boolean
  onDate: (s: SnoozeState | null) => void
  onClose: () => void
  onConfirm: () => void
}) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle>Отложить напоминание</DialogTitle>
      <DialogContent>
        <Grid container spacing={2} sx={{ mt: 0.5 }}>
          <Grid size={{ xs: 12, sm: 6 }}>
            <TextField
              fullWidth
              size="small"
              type="date"
              label="Дата"
              value={state?.date ?? ''}
              onChange={(e) => state && onDate({ ...state, date: e.target.value })}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Grid>
          <Grid size={{ xs: 12, sm: 6 }}>
            <TextField
              fullWidth
              size="small"
              type="time"
              label="Время"
              value={state?.intTime ?? ''}
              onChange={(e) => state && onDate({ ...state, intTime: e.target.value })}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          </Grid>
        </Grid>
      </DialogContent>
      <DialogActions sx={{ px: 3, pb: 2 }}>
        <Button onClick={onClose} disabled={saving}>
          Отмена
        </Button>
        <Button variant="contained" onClick={onConfirm} disabled={saving}>
          {saving ? 'Сохранение…' : 'Отложить'}
        </Button>
      </DialogActions>
    </Dialog>
  )
}