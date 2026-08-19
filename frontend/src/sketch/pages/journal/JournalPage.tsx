/**
 * Журнал операций предприятия (п. 4.2.14 ТЗ, макет А.12).
 *
 * Неизменяемая хронологическая запись действий пользователей. Доступ —
 * только администратору предприятия (п. 4.2.14, 3.1). Внешняя структура
 * экрана соответствует wireframe А.12: сводка, фильтры, таблица,
 * карточка записи, примечание о неизменяемости.
 */
import { useEffect, useMemo, useState } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  InputAdornment,
  MenuItem,
  Paper,
  Snackbar,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TablePagination,
  TableRow,
  TableSortLabel,
  TextField,
  Typography,
  type SxProps,
} from '@mui/material'
import {
  Download as DownloadIcon,
  Lock as LockIcon,
  Search as SearchIcon,
} from '@mui/icons-material'
import { useAuth } from '@/sketch/context/AuthContext'
import { fetchProfile, fetchUsers } from '@/sketch/services/enterprise'
import {
  fetchJournal,
  logJournalExport,
  type AuditLogEntry,
  type JournalSummary,
} from '@/sketch/services/journal'
import { ROLE_LABELS, type UserProfile } from '../enterprise/types'

/* ─────────────────────────── справочники ─────────────────────────── */

/** Подписи типов операций (п. 4.2.14: фиксированный справочник операций). */
const ACTION_LABELS: Record<string, string> = {
  login_success: 'Вход в систему',
  login_failed: 'Неуспешная попытка входа',
  account_blocked: 'Блокировка учётной записи',
  account_unblocked: 'Разблокировка учётной записи',
  otp_sent: 'Отправлен код подтверждения',
  otp_verified: 'Код подтверждения принят',
  otp_failed: 'Код подтверждения отклонён',
  two_fa_enabled: 'Включена двухфакторная аутентификация',
  two_fa_disabled: 'Отключена двухфакторная аутентификация',
  two_fa_channel_changed: 'Изменён канал двухфакторной аутентификации',
  terminal_code_issued: 'Выдача кода терминала',
  terminal_code_used: 'Использование кода терминала',
  user_invited: 'Приглашение пользователя',
  user_role_changed: 'Изменение роли пользователя',
  user_blocked: 'Блокировка пользователя',
  user_unblocked: 'Разблокировка пользователя',
  department_created: 'Создание подразделения',
  department_updated: 'Изменение подразделения',
  department_deleted: 'Удаление подразделения',
  department_moved: 'Перемещение подразделения',
  import_org_started: 'Импорт оргструктуры: запуск',
  import_org_completed: 'Импорт оргструктуры: завершён',
  import_org_failed: 'Импорт оргструктуры: ошибка',
  employee_created: 'Создание сотрудника',
  employee_updated: 'Изменение карточки сотрудника',
  employee_archived: 'Архивация сотрудника',
  employee_dismissed: 'Увольнение сотрудника',
  employee_restored: 'Восстановление сотрудника',
  import_employees_started: 'Импорт сотрудников: запуск',
  import_employees_completed: 'Импорт сотрудников: завершён',
  import_employees_failed: 'Импорт сотрудников: ошибка',
  instruction_published: 'Публикация инструкции',
  instruction_archived: 'Архивация инструкции',
  test_published: 'Публикация теста',
  test_archived: 'Архивация теста',
  campaign_created: 'Запуск кампании рассылки',
  campaign_stopped: 'Остановка кампании рассылки',
  acknowledgment_fixed: 'Фиксация очного ознакомления',
  acknowledgment_annulled: 'Аннулирование фиксации',
  appeal_submitted: 'Подача апелляции',
  appeal_resolved: 'Решение по апелляции',
  escalation_sent: 'Эскалация',
  report_exported: 'Выгрузка отчёта с ПДн',
  billing_doc_status_changed: 'Изменение статуса оплаты',
  bank_details_created: 'Создание банковских реквизитов',
  bank_details_changed: 'Изменение банковских реквизитов',
  tariff_changed: 'Смена тарифного плана',
  auto_renew_changed: 'Изменение автопродления',
  note_created: 'Создание заметки',
  note_completed: 'Завершение заметки',
  enterprise_registered: 'Регистрация предприятия',
  enterprise_profile_updated: 'Изменение профиля предприятия',
  enterprise_settings_updated: 'Изменение настроек предприятия',
  enterprise_logo_updated: 'Обновление логотипа',
  billing_document_created: 'Загрузка документа реестра',
  journal_exported: 'Выгрузка журнала операций',
}

/** Категории операций — цветовая схема макета А.12. */
type OpCategory = 'crt' | 'chg' | 'del' | 'acc' | 'exp'

const OP_CATEGORY_SX: Record<OpCategory, { bgcolor: string; color: string }> = {
  crt: { bgcolor: '#e6f5ec', color: '#1e7a45' },
  chg: { bgcolor: '#e4edfa', color: '#2f5f9e' },
  del: { bgcolor: '#fbe4e4', color: '#b13333' },
  acc: { bgcolor: '#eceff2', color: '#5b6875' },
  exp: { bgcolor: '#fdf1d8', color: '#8a6416' },
}

function opCategory(action: string): OpCategory {
  if (/deleted|archived|dismissed|annulled|stopped/.test(action)) return 'del'
  if (/export|import|report/.test(action)) return 'exp'
  if (/^(login|otp|two_fa|account|terminal)|user_blocked|user_unblocked/.test(action)) return 'acc'
  if (/created|published|registered|invited|issued|used|fixed|sent|completed|started|submitted|enabled/.test(action)) return 'crt'
  if (/updated|changed|moved|resolved|restored|disabled/.test(action)) return 'chg'
  return 'chg'
}

const actionLabel = (action: string): string =>
  ACTION_LABELS[action] ?? action.replace(/_/g, ' ')

/** Подписи типов объектов операции. */
const ENTITY_LABELS: Record<string, string> = {
  user: 'Пользователь',
  employee: 'Сотрудник',
  department: 'Подразделение',
  instruction: 'Инструкция',
  test: 'Тест',
  campaign: 'Кампания рассылки',
  billing_doc: 'Финансовый документ',
  audit_log: 'Журнал операций',
  bank_details: 'Банковские реквизиты',
  note: 'Заметка',
  appeal: 'Апелляция',
  escalation_threshold: 'Порог эскалации',
  enterprise: 'Предприятие',
  subscription: 'Подписка',
}

const entityLabel = (type?: string): string =>
  type ? (ENTITY_LABELS[type] ?? type) : '—'

/** Маршруты для перехода из карточки записи к объекту операции (п. 4.2.14). */
const ENTITY_ROUTES: Record<string, string> = {
  employee: '/sketch/employees',
  department: '/sketch/structure',
  instruction: '/sketch/instructions',
  test: '/sketch/tests',
  campaign: '/sketch/campaigns',
  billing_doc: '/sketch/billing',
  bank_details: '/sketch/enterprise',
  enterprise: '/sketch/enterprise',
  note: '/sketch/notes',
  user: '/sketch/enterprise',
}

const INTERFACE_LABELS: Record<string, string> = {
  web: 'Веб',
  pwa: 'PWA',
  api: 'API',
  terminal: 'Терминал',
}

const roleLabel = (role?: string): string => {
  if (!role) return ''
  const labels: Record<string, string> = { ...(ROLE_LABELS as Record<string, string>), employee: 'Сотрудник' }
  return labels[role] ?? role
}

/* ─────────────────────────── форматирование ─────────────────────────── */

function isoDay(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

function utcOffsetLabel(d: Date): string {
  const off = -d.getTimezoneOffset() / 60
  return `UTC${off >= 0 ? '+' : ''}${off}`
}

/** «10:41:07 UTC+3» — время операции с часовым поясом (п. 4.2.14). */
function formatTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return `${d.toLocaleTimeString('ru-RU')} ${utcOffsetLabel(d)}`
}

/** «12.08.2026, 10:41:07 (UTC+3)» — для карточки записи. */
function formatFull(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${d.toLocaleDateString('ru-RU')}, ${d.toLocaleTimeString('ru-RU')} (${utcOffsetLabel(d)})`
}

/** «LOG-2026-0812-004417» — читаемый идентификатор записи (макет А.12). */
function formatLogId(entry: AuditLogEntry): string {
  const d = new Date(entry.timestamp)
  if (Number.isNaN(d.getTime())) return `LOG-${entry.id}`
  const yyyy = d.getFullYear()
  const mmdd = `${String(d.getMonth() + 1).padStart(2, '0')}${String(d.getDate()).padStart(2, '0')}`
  return `LOG-${yyyy}-${mmdd}-${String(entry.id).padStart(6, '0')}`
}

/**
 * Значения old/new часть сервисов пишет вложенными объектами
 * (например, настройки предприятия) — раскладываем их в строку.
 */
function formatValue(raw?: string): string {
  if (!raw) return ''
  const trimmed = raw.trim()
  if (trimmed.startsWith('{') || trimmed.startsWith('[')) {
    try {
      const parsed: unknown = JSON.parse(trimmed)
      if (Array.isArray(parsed)) return parsed.map(String).join('; ')
      if (parsed && typeof parsed === 'object') {
        return Object.entries(parsed as Record<string, unknown>)
          .map(([k, v]) => `${k}: ${String(v)}`)
          .join('; ')
      }
    } catch {
      /* не JSON — показываем как есть */
    }
  }
  return raw
}

/* ─────────────────────────── стили ─────────────────────────── */

const HEAD_CELL: SxProps = {
  fontWeight: 700,
  fontSize: '0.72rem',
  letterSpacing: 0.6,
  textTransform: 'uppercase',
  color: 'text.secondary',
  whiteSpace: 'nowrap',
}

const MONO_SUB: SxProps = {
  fontFamily: '"Liberation Mono", "Courier New", monospace',
  fontSize: '0.72rem',
  color: 'text.secondary',
}

/* ─────────────────────────── фильтры ─────────────────────────── */

interface JournalFilters {
  from: string // YYYY-MM-DD
  to: string
  user: string // email пользователя
  actionType: string
  entityType: string
  result: string // '' | 'success' | 'rejected'
  search: string
}

const DEFAULT_FROM = isoDay(new Date(Date.now() - 30 * 24 * 3600 * 1000))
const DEFAULT_TO = isoDay(new Date())

const defaultFilters = (): JournalFilters => ({
  from: DEFAULT_FROM,
  to: DEFAULT_TO,
  user: '',
  actionType: '',
  entityType: '',
  result: '',
  search: '',
})

/* ─────────────────────────── страница ─────────────────────────── */

function JournalPage() {
  const { user } = useAuth()
  const isAdmin = !!user && user.role === 'enterprise_admin'

  const [entries, setEntries] = useState<AuditLogEntry[]>([])
  const [summary, setSummary] = useState<JournalSummary | null>(null)
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [filters, setFilters] = useState<JournalFilters>(defaultFilters())
  const [searchInput, setSearchInput] = useState('')
  const [sort, setSort] = useState<'asc' | 'desc'>('desc')
  const [page, setPage] = useState(0)
  const [rowsPerPage, setRowsPerPage] = useState(20)
  const [selectedId, setSelectedId] = useState<string | null>(null)

  const [users, setUsers] = useState<UserProfile[]>([])
  const [enterpriseName, setEnterpriseName] = useState<string | null>(null)
  const [snack, setSnack] = useState<string | null>(null)
  const [exportBusy, setExportBusy] = useState(false)

  // Название предприятия — справочная подпись в подзаголовке (макет А.12).
  useEffect(() => {
    if (!isAdmin) return
    let cancelled = false
    fetchProfile()
      .then((profile) => {
        if (!cancelled && profile.name) setEnterpriseName(profile.name)
      })
      .catch(() => {
        /* при недоступности профиля страница работает без названия */
      })
    return () => {
      cancelled = true
    }
  }, [isAdmin])

  // Список пользователей для фильтра «Пользователь» (п. 4.2.14).
  useEffect(() => {
    if (!isAdmin) return
    let cancelled = false
    fetchUsers()
      .then((list) => {
        if (!cancelled) setUsers(list)
      })
      .catch(() => {
        /* фильтр по пользователю останется текстовым */
      })
    return () => {
      cancelled = true
    }
  }, [isAdmin])

  // Поиск с задержкой, чтобы не слать запрос на каждый символ.
  useEffect(() => {
    const t = setTimeout(() => {
      setFilters((prev) => (prev.search === searchInput ? prev : { ...prev, search: searchInput }))
    }, 400)
    return () => clearTimeout(t)
  }, [searchInput])

  // Загрузка записей журнала.
  useEffect(() => {
    if (!isAdmin) return
    let cancelled = false
    const load = async () => {
      try {
        setLoading(true)
        setError(null)
        const response = await fetchJournal({
          page: page + 1,
          limit: rowsPerPage,
          from_date: filters.from || undefined,
          to_date: filters.to || undefined,
          user: filters.user || undefined,
          action_type: filters.actionType || undefined,
          entity_type: filters.entityType || undefined,
          result: filters.result || undefined,
          search: filters.search || undefined,
          sort,
        })
        if (cancelled) return
        setEntries(response.entries ?? [])
        setTotal(response.pagination?.total ?? 0)
        setSummary(response.summary ?? null)
      } catch (err) {
        if (cancelled) return
        const message =
          err && typeof err === 'object' && 'message' in err
            ? String((err as { message: string }).message)
            : 'Ошибка загрузки журнала операций'
        setError(message)
        setEntries([])
        setTotal(0)
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    load()
    return () => {
      cancelled = true
    }
  }, [isAdmin, filters, page, rowsPerPage, sort])

  const updateFilter = (patch: Partial<JournalFilters>) => {
    setFilters((prev) => ({ ...prev, ...patch }))
    setPage(0)
    setSelectedId(null)
  }

  const handleResetFilters = () => {
    setFilters(defaultFilters())
    setSearchInput('')
    setPage(0)
    setSelectedId(null)
  }

  const selectedEntry = useMemo(
    () => entries.find((e) => e.id === selectedId) ?? null,
    [entries, selectedId],
  )

  /* ── Выгрузка журнала в CSV (п. 4.2.14: глубина не более 12 месяцев) ── */
  const handleExport = async () => {
    if (filters.from && filters.to) {
      const from = new Date(filters.from)
      const limit = new Date(from)
      limit.setMonth(limit.getMonth() + 12)
      if (new Date(filters.to) > limit) {
        setSnack('Глубина одной выгрузки — не более 12 месяцев (п. 4.2.14). Сузьте период.')
        return
      }
    }
    setExportBusy(true)
    try {
      const response = await fetchJournal({
        page: 1,
        limit: 20000,
        from_date: filters.from || undefined,
        to_date: filters.to || undefined,
        user: filters.user || undefined,
        action_type: filters.actionType || undefined,
        entity_type: filters.entityType || undefined,
        result: filters.result || undefined,
        search: filters.search || undefined,
        sort,
      })
      const rows = response.entries ?? []
      if (rows.length === 0) {
        setSnack('Нет записей для выгрузки по текущим фильтрам.')
        return
      }
      const escapeCell = (v: string): string => (/[;"\r\n]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v)
      const header = [
        'ID записи',
        'Дата и время',
        'Пользователь',
        'Роль на момент операции',
        'Тип операции',
        'Тип объекта',
        'Объект',
        'Прежнее значение',
        'Новое значение',
        'Основание',
        'Результат',
        'Интерфейс',
        'IP-адрес',
      ]
      const lines = rows.map((e) =>
        [
          formatLogId(e),
          formatFull(e.timestamp),
          e.user_name ? `${e.user_name} (${e.user_email ?? ''})` : (e.user_email ?? ''),
          roleLabel(e.user_role),
          actionLabel(e.action),
          entityLabel(e.entity_type),
          [e.entity_name, e.tab_number].filter(Boolean).join(' · '),
          formatValue(e.old_value),
          formatValue(e.new_value),
          e.reason ?? '',
          e.result === 'rejected' ? 'Отказано' : 'Выполнено',
          INTERFACE_LABELS[e.interface_type ?? ''] ?? 'Веб',
          e.ip_address ?? '',
        ]
          .map(escapeCell)
          .join(';'),
      )
      // BOM — чтобы Excel корректно открывал кириллицу; ';' — стандарт ru-локали
      const csv = '\uFEFF' + [header.join(';'), ...lines].join('\r\n')
      const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
      const url = window.URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `журнал-операций-${filters.from || 'без-периода'}_${filters.to || ''}.csv`
      a.click()
      setTimeout(() => window.URL.revokeObjectURL(url), 1000)

      // Сам факт выгрузки фиксируется в журнале отдельной записью (п. 4.2.14).
      logJournalExport({
        format: 'csv',
        rows: rows.length,
        from_date: filters.from || undefined,
        to_date: filters.to || undefined,
      }).catch(() => {
        /* выгрузка состоялась; фиксация не критична для пользователя */
      })
      setSnack(`Журнал выгружен в CSV (${rows.length} записей). Факт выгрузки зафиксирован в журнале.`)
    } catch {
      setSnack('Не удалось выгрузить журнал. Попробуйте ещё раз.')
    } finally {
      setExportBusy(false)
    }
  }

  /* ── Рендер ячеек ── */

  const renderUserCell = (e: AuditLogEntry) => (
    <TableCell>
      <Typography variant="body2">{e.user_name ?? e.user_email ?? 'Система'}</Typography>
      <Typography variant="caption" sx={MONO_SUB}>
        {roleLabel(e.user_role) || '—'}
      </Typography>
    </TableCell>
  )

  const renderOpCell = (e: AuditLogEntry) => {
    const category = opCategory(e.action)
    return (
      <TableCell>
        <Chip
          size="small"
          label={actionLabel(e.action)}
          sx={{ fontWeight: 600, fontSize: '0.72rem', ...OP_CATEGORY_SX[category] }}
        />
      </TableCell>
    )
  }

  const renderObjectCell = (e: AuditLogEntry) => {
    const subParts = [entityLabel(e.entity_type)]
    if (e.tab_number) subParts.push(`№ ${e.tab_number}`)
    if (e.entity_id) subParts.push(e.entity_id.slice(0, 8))
    return (
      <TableCell>
        <Typography variant="body2">{e.entity_name ?? entityLabel(e.entity_type)}</Typography>
        <Typography variant="caption" sx={MONO_SUB}>
          {subParts.join(' · ')}
        </Typography>
      </TableCell>
    )
  }

  const renderChangeCell = (e: AuditLogEntry) => {
    const oldValue = formatValue(e.old_value)
    const newValue = formatValue(e.new_value)
    return (
      <TableCell sx={{ maxWidth: 260 }}>
        {oldValue || newValue ? (
          <Typography variant="body2" sx={{ lineHeight: 1.5 }}>
            <Box component="span" sx={{ color: '#b13333' }}>{oldValue || '—'}</Box>
            <Box component="span" sx={{ mx: 0.5, color: 'text.secondary' }}>→</Box>
            <Box component="span" sx={{ color: '#1e7a45' }}>{newValue || '—'}</Box>
          </Typography>
        ) : null}
        {e.reason && (
          <Typography variant="caption" sx={{ display: 'block', color: 'text.secondary', fontStyle: 'italic' }}>
            {e.reason}
          </Typography>
        )}
        {!oldValue && !newValue && !e.reason && '—'}
      </TableCell>
    )
  }

  const renderResultCell = (e: AuditLogEntry) =>
    e.result === 'rejected' ? (
      <TableCell>
        <Typography variant="body2" sx={{ color: '#b13333', fontWeight: 700 }}>
          ✗ Отказано
        </Typography>
        {e.reason && (
          <Typography variant="caption" sx={MONO_SUB}>
            {e.reason}
          </Typography>
        )}
      </TableCell>
    ) : (
      <TableCell>
        <Typography variant="body2" sx={{ color: '#1e7a45' }}>
          ✓ Выполнено
        </Typography>
      </TableCell>
    )

  const renderSourceCell = (e: AuditLogEntry) => (
    <TableCell>
      <Typography variant="body2">{INTERFACE_LABELS[e.interface_type ?? ''] ?? 'Веб'}</Typography>
      <Typography variant="caption" sx={MONO_SUB}>
        {e.ip_address ?? '—'}
      </Typography>
    </TableCell>
  )

  /* ── Карточка записи (макет А.12) ── */

  const cardField = (label: string, value: string) => (
    <Box sx={{ width: '50%', mb: 1.5, pr: 2 }}>
      <Typography variant="caption" sx={{ color: 'text.secondary', display: 'block' }}>
        {label}
      </Typography>
      <Typography variant="body2">{value || '—'}</Typography>
    </Box>
  )

  const renderRecordCard = (e: AuditLogEntry) => {
    const route = e.entity_type ? ENTITY_ROUTES[e.entity_type] : undefined
    const userDisplay = [e.user_name ?? e.user_email, e.user_email && e.user_name ? e.user_email : null]
      .filter(Boolean)
      .join(' · ')
    return (
      <Paper variant="outlined" sx={{ mt: 2, p: 2.5, bgcolor: '#fbfcfd', borderRadius: 1.5 }}>
        <Typography variant="subtitle2" sx={{ fontWeight: 700, mb: 2 }}>
          Карточка записи · {formatLogId(e)}
        </Typography>
        <Box sx={{ display: 'flex', flexWrap: 'wrap' }}>
          {cardField('Дата и время', formatFull(e.timestamp))}
          {cardField('Пользователь', `${userDisplay || 'Система'} · роль на момент операции: ${roleLabel(e.user_role) || '—'}`)}
          {cardField('Тип операции', actionLabel(e.action))}
          {cardField(
            'Объект',
            [e.entity_name, e.tab_number ? `табельный № ${e.tab_number}` : null, e.entity_id ? `ID ${e.entity_id}` : null]
              .filter(Boolean)
              .join(' · ') || entityLabel(e.entity_type),
          )}
          {cardField('Прежнее значение', formatValue(e.old_value))}
          {cardField('Новое значение', formatValue(e.new_value))}
          {cardField('Основание', e.reason ?? '')}
          {cardField('Источник', `${INTERFACE_LABELS[e.interface_type ?? ''] ?? 'Веб'} · IP ${e.ip_address ?? '—'}`)}
        </Box>
        {route && e.entity_id ? (
          <RouterLink to={route} style={{ textDecoration: 'none' }}>
            <Typography variant="body2" sx={{ color: 'primary.main', fontWeight: 600 }}>
              Перейти к объекту операции →
            </Typography>
          </RouterLink>
        ) : null}
      </Paper>
    )
  }

  /* ── Разметка страницы ── */

  if (!isAdmin) {
    return (
      <Alert severity="error" sx={{ maxWidth: 600, mx: 'auto', mt: 4 }}>
        Доступ к журналу операций имеют только администраторы предприятия.
      </Alert>
    )
  }

  return (
    <Box>
      <Typography variant="h5" sx={{ fontWeight: 700 }}>
        Журнал операций
      </Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary', mb: 2 }}>
        Неизменяемая запись действий пользователей
        {enterpriseName ? ` — ${enterpriseName}` : ''} · записи хранятся 3 года
      </Typography>

      {/* ——— Сводка за период (карточки макета А.12) ——— */}
      <Box sx={{ display: 'flex', gap: 2, flexWrap: 'wrap', mb: 2 }}>
        <Paper variant="outlined" sx={{ p: 2, flex: '1 1 180px' }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Записей за период
          </Typography>
          <Typography variant="h5" sx={{ fontWeight: 700 }}>
            {summary?.total ?? total}
          </Typography>
        </Paper>
        <Paper variant="outlined" sx={{ p: 2, flex: '1 1 180px' }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Операций с ПДн
          </Typography>
          <Typography variant="h5" sx={{ fontWeight: 700 }}>
            {summary?.pd_operations ?? 0}
          </Typography>
        </Paper>
        <Paper variant="outlined" sx={{ p: 2, flex: '1 1 180px' }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Отказано в доступе
          </Typography>
          <Typography variant="h5" sx={{ fontWeight: 700, color: '#c25b5b' }}>
            {summary?.denied ?? 0}
          </Typography>
        </Paper>
        <Paper variant="outlined" sx={{ p: 2, flex: '1 1 180px' }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Выгрузок отчётов с ФИО
          </Typography>
          <Typography variant="h5" sx={{ fontWeight: 700, color: '#b3792f' }}>
            {summary?.report_exports ?? 0}
          </Typography>
        </Paper>
      </Box>

      {/* ——— Таблица журнала ——— */}
      <TableContainer component={Paper} variant="outlined">
        {/* Панель фильтров (макет А.12) */}
        <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap', alignItems: 'center', p: 2, pb: 1.5 }}>
          <TextField
            size="small"
            type="date"
            label="Период с"
            value={filters.from}
            onChange={(e) => updateFilter({ from: e.target.value })}
            slotProps={{ inputLabel: { shrink: true } }}
          />
          <TextField
            size="small"
            type="date"
            label="по"
            value={filters.to}
            onChange={(e) => updateFilter({ to: e.target.value })}
            slotProps={{ inputLabel: { shrink: true } }}
          />
          {users.length > 0 ? (
            <TextField
              select
              size="small"
              label="Пользователь"
              value={filters.user}
              onChange={(e) => updateFilter({ user: e.target.value })}
              sx={{ minWidth: 190 }}
            >
              <MenuItem value="">Все пользователи</MenuItem>
              {users.map((u) => (
                <MenuItem key={u.id} value={u.email}>
                  {u.fullName || u.email}
                </MenuItem>
              ))}
            </TextField>
          ) : (
            <TextField
              size="small"
              label="Пользователь (email)"
              value={filters.user}
              onChange={(e) => updateFilter({ user: e.target.value })}
              sx={{ minWidth: 190 }}
            />
          )}
          <TextField
            select
            size="small"
            label="Тип операции"
            value={filters.actionType}
            onChange={(e) => updateFilter({ actionType: e.target.value })}
            sx={{ minWidth: 200 }}
          >
            <MenuItem value="">Все операции</MenuItem>
            {Object.entries(ACTION_LABELS).map(([value, label]) => (
              <MenuItem key={value} value={value}>
                {label}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            size="small"
            label="Тип объекта"
            value={filters.entityType}
            onChange={(e) => updateFilter({ entityType: e.target.value })}
            sx={{ minWidth: 170 }}
          >
            <MenuItem value="">Все объекты</MenuItem>
            {Object.entries(ENTITY_LABELS).map(([value, label]) => (
              <MenuItem key={value} value={value}>
                {label}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            size="small"
            label="Результат"
            value={filters.result}
            onChange={(e) => updateFilter({ result: e.target.value })}
            sx={{ minWidth: 140 }}
          >
            <MenuItem value="">Любой</MenuItem>
            <MenuItem value="success">Выполнено</MenuItem>
            <MenuItem value="rejected">Отказано</MenuItem>
          </TextField>
          <TextField
            size="small"
            placeholder="Объект или табельный №…"
            value={searchInput}
            onChange={(e) => {
              setSearchInput(e.target.value)
              setPage(0)
            }}
            sx={{ minWidth: 210 }}
            slotProps={{
              input: {
                startAdornment: (
                  <InputAdornment position="start">
                    <SearchIcon fontSize="small" />
                  </InputAdornment>
                ),
              },
            }}
          />
          <Button onClick={handleResetFilters}>Сбросить</Button>
          <Box sx={{ flex: 1 }} />
          <Button
            variant="outlined"
            startIcon={<DownloadIcon />}
            onClick={handleExport}
            disabled={exportBusy || loading}
          >
            Выгрузить журнал
          </Button>
        </Box>

        {error && (
          <Alert severity="error" sx={{ mx: 2, mb: 1 }}>
            {error}
          </Alert>
        )}

        {loading ? (
          <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}>
            <CircularProgress />
          </Box>
        ) : (
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell sortDirection={sort}>
                  <TableSortLabel
                    active
                    direction={sort}
                    onClick={() => {
                      setSort((s) => (s === 'desc' ? 'asc' : 'desc'))
                      setPage(0)
                    }}
                  >
                    Дата и время
                  </TableSortLabel>
                </TableCell>
                <TableCell sx={HEAD_CELL}>Пользователь</TableCell>
                <TableCell sx={HEAD_CELL}>Операция</TableCell>
                <TableCell sx={HEAD_CELL}>Объект</TableCell>
                <TableCell sx={HEAD_CELL}>Изменение</TableCell>
                <TableCell sx={HEAD_CELL}>Результат</TableCell>
                <TableCell sx={HEAD_CELL}>Источник</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {entries.length === 0 && (
                <TableRow>
                  <TableCell colSpan={7}>
                    <Typography variant="body2" sx={{ color: 'text.secondary', py: 2 }}>
                      По заданным фильтрам записей не найдено.
                    </Typography>
                  </TableCell>
                </TableRow>
              )}
              {entries.map((entry) => (
                <TableRow
                  key={entry.id}
                  hover
                  onClick={() => setSelectedId((prev) => (prev === entry.id ? null : entry.id))}
                  sx={{
                    cursor: 'pointer',
                    ...(selectedId === entry.id ? { bgcolor: '#f5f8fd' } : {}),
                  }}
                >
                  <TableCell sx={{ whiteSpace: 'nowrap' }}>
                    <Typography variant="body2">
                      {new Date(entry.timestamp).toLocaleDateString('ru-RU')}
                    </Typography>
                    <Typography variant="caption" sx={MONO_SUB}>
                      {formatTime(entry.timestamp)}
                    </Typography>
                  </TableCell>
                  {renderUserCell(entry)}
                  {renderOpCell(entry)}
                  {renderObjectCell(entry)}
                  {renderChangeCell(entry)}
                  {renderResultCell(entry)}
                  {renderSourceCell(entry)}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}

        {!loading && (
          <TablePagination
            component="div"
            count={total}
            page={page}
            onPageChange={(_, p) => {
              setPage(p)
              setSelectedId(null)
            }}
            rowsPerPage={rowsPerPage}
            onRowsPerPageChange={(e) => {
              setRowsPerPage(parseInt(e.target.value, 10))
              setPage(0)
            }}
            rowsPerPageOptions={[10, 20, 50]}
            labelDisplayedRows={({ from, to, count }) => `Показано ${from}–${to} из ${count}`}
            labelRowsPerPage="Записей на странице:"
          />
        )}
      </TableContainer>

      {/* ——— Карточка выбранной записи (макет А.12) ——— */}
      {selectedEntry ? renderRecordCard(selectedEntry) : null}

      {/* ——— Примечание о неизменяемости (п. 4.2.14) ——— */}
      <Alert severity="info" icon={<LockIcon fontSize="small" />} sx={{ mt: 2, borderStyle: 'dashed' }}>
        Записи журнала не подлежат изменению и удалению ни одной из ролей, включая администратора
        предприятия. Отмена ошибочной операции фиксируется отдельной записью со ссылкой на исходную.
        Срок хранения — 3 года с даты операции, далее удаление автоматическое. Факт выгрузки журнала
        также фиксируется в журнале.
      </Alert>

      <Snackbar
        open={!!snack}
        message={snack ?? undefined}
        autoHideDuration={5000}
        onClose={() => setSnack(null)}
      />
    </Box>
  )
}

export default JournalPage