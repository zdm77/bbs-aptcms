import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useVirtualizer } from '@tanstack/react-virtual'
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  MenuItem,
  Paper,
  TextField,
  Typography,
} from '@mui/material'
import { ArrowBack as ArrowBackIcon, ArrowDownward, ArrowUpward, Refresh as RefreshIcon } from '@mui/icons-material'
import {
  adminError,
  fetchLogDay,
  resolveLogRefs,
  type LogEntry,
  type LogResolvedUser,
} from '../services/platform'

const PAGE_SIZE = 500

// Три колонки таблицы: время, уровень, сообщение.
const FIXED_WIDTHS = { time: 84, level: 78, msg: 620 } as const

const MIN_COL_WIDTH = 40

const LEVEL_OPTIONS = [
  { value: '', label: 'Все уровни' },
  { value: 'debug', label: 'DEBUG' },
  { value: 'info', label: 'INFO' },
  { value: 'warn', label: 'WARN' },
  { value: 'error', label: 'ERROR' },
]

const LEVEL_COLORS: Record<string, string> = {
  debug: '#64748b',
  info: '#0284c7',
  warn: '#d97706',
  error: '#dc2626',
}

function levelColor(level: string): string {
  return LEVEL_COLORS[level.toLowerCase()] ?? '#334155'
}

function attrValue(v: unknown): string {
  if (v === null || v === undefined) return ''
  if (typeof v === 'object') return JSON.stringify(v)
  return String(v)
}

function formatTime(raw: string): string {
  if (!raw) return '—'
  const m = raw.match(/(\d{1,2}):(\d{2}):(\d{2})/)
  return m ? `${m[1]}:${m[2]}:${m[3]}` : raw
}

function formatFullTime(raw: string): string {
  if (!raw) return '—'
  const t = new Date(raw)
  if (Number.isNaN(t.getTime())) return raw
  return t.toLocaleString('ru-RU')
}

interface Column {
  key: string
  label: string
  width: number
}

type SortDir = 'asc' | 'desc'

// Читаемые подписи полей в карточке детализации.
const FIELD_LABELS: Record<string, string> = {
  client_ip: 'Клиент',
  enterprise_id: 'Предприятие',
  user_id: 'Пользователь',
}

function fieldLabel(key: string): string {
  return FIELD_LABELS[key] ?? key
}

// Сортировочное значение поля «Сообщение»: при error/warn — текст ошибки.
function msgText(e: LogEntry): string {
  const lvl = e.level?.toLowerCase()
  if ((lvl === 'error' || lvl === 'warn' || lvl === 'warning') && e.attrs && e.attrs.error !== undefined) {
    return attrValue(e.attrs.error)
  }
  return e.msg || '—'
}

// Вычисленные по ID данные для карточки детализации.
interface ResolvedRefs {
  loading: boolean
  user?: LogResolvedUser
  enterprise?: string
}

/**
 * Просмотр журнала за конкретный день. Слева — виртуализированная таблица
 * (только время/уровень/сообщение, сортировка и изменение ширины), справа —
 * карточка детализации выбранной строки с полями записи и вычисленными
 * по ID данными (почта/роль пользователя, название предприятия).
 */
function LogsDetailPage() {
  const { date = '' } = useParams<{ date: string }>()

  const [level, setLevel] = useState('')
  const [entries, setEntries] = useState<LogEntry[]>([])
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [loading, setLoading] = useState(true)
  const [loadingMore, setLoadingMore] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // Выбранная строка (индекс в отсортированном списке) и её карточка.
  const [selIndex, setSelIndex] = useState<number | null>(null)
  const [resolved, setResolved] = useState<ResolvedRefs>({ loading: false })

  const scrollRef = useRef<HTMLDivElement>(null)
  const dragRef = useRef<{ key: string; startX: number; startW: number } | null>(null)

  const [sortKey, setSortKey] = useState<string | null>(null)
  const [sortDir, setSortDir] = useState<SortDir>('asc')
  const [widths, setWidths] = useState<Record<string, number>>({})

  const colWidth = (key: string): number =>
    widths[key] ?? (key === 'time' ? FIXED_WIDTHS.time : key === 'level' ? FIXED_WIDTHS.level : FIXED_WIDTHS.msg)

  useEffect(() => {
    const move = (e: MouseEvent) => {
      const d = dragRef.current
      if (!d) return
      setWidths((prev) => ({ ...prev, [d.key]: Math.max(MIN_COL_WIDTH, d.startW + e.clientX - d.startX) }))
    }
    const up = () => {
      dragRef.current = null
      document.body.style.cursor = ''
    }
    window.addEventListener('mousemove', move)
    window.addEventListener('mouseup', up)
    return () => {
      window.removeEventListener('mousemove', move)
      window.removeEventListener('mouseup', up)
    }
  }, [])

  const handleSort = (key: string) => {
    if (sortKey === key) setSortDir((p) => (p === 'asc' ? 'desc' : 'asc'))
    else {
      setSortKey(key)
      setSortDir('asc')
    }
  }

  const startResize = (key: string) => (e: React.MouseEvent) => {
    e.preventDefault()
    dragRef.current = { key, startX: e.clientX, startW: colWidth(key) }
    document.body.style.cursor = 'col-resize'
  }

  const load = useCallback(
    async (start: number, append: boolean) => {
      if (start === 0) setLoading(true)
      setError(null)
      try {
        const res = await fetchLogDay(date, { level: level || undefined, offset: start, limit: PAGE_SIZE })
        setTotal(res.pagination.total)
        setOffset(start + res.entries.length)
        setEntries((prev) => (append ? [...prev, ...res.entries] : res.entries))
      } catch (err) {
        setError(adminError(err, 'Не удалось прочитать журнал'))
      } finally {
        setLoading(false)
        setLoadingMore(false)
      }
    },
    [date, level],
  )

  useEffect(() => {
    setEntries([])
    setOffset(0)
    setSelIndex(null)
    setResolved({ loading: false })
    if (scrollRef.current) scrollRef.current.scrollTop = 0
    void load(0, false)
  }, [load])

  const reload = () => {
    setEntries([])
    setOffset(0)
    setSelIndex(null)
    setResolved({ loading: false })
    setLevel(level)
    void load(0, false)
  }

  const columns = useMemo<Column[]>(
    () => [
      { key: 'time', label: 'Время', width: colWidth('time') },
      { key: 'level', label: 'Уровень', width: colWidth('level') },
      { key: 'msg', label: 'Сообщение', width: colWidth('msg') },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [widths],
  )

  const COL_BY_KEY = useMemo(() => new Map(columns.map((c) => [c.key, c])), [columns])

  const sortedEntries = useMemo(() => {
    if (!sortKey) return entries
    const col = COL_BY_KEY.get(sortKey)
    if (!col) return entries
    const dir = sortDir === 'asc' ? 1 : -1
    return [...entries].sort((a, b) => {
      const av = col.key === 'msg' ? msgText(a) : col.key === 'time' ? a.time : a.level
      const bv = col.key === 'msg' ? msgText(b) : col.key === 'time' ? b.time : b.level
      const an = Number(av)
      const bn = Number(bv)
      const cmp = Number.isFinite(an) && Number.isFinite(bn) && av.trim() !== '' ? an - bn : av.localeCompare(bv, 'ru', { numeric: true })
      return cmp * dir
    })
  }, [entries, sortKey, sortDir, COL_BY_KEY])

  // Последняя колонка гибкая: заполняет оставшуюся ширину, чтобы справа не было
// пустой области без заголовка и данных.
  const gridTemplate = columns
    .map((c, i) => (i === columns.length - 1 ? `minmax(${c.width}px, 1fr)` : `${c.width}px`))
    .join(' ')

  const rowVirtualizer = useVirtualizer({
    count: sortedEntries.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => 48,
    measureElement: (el) => el.getBoundingClientRect().height,
    overscan: 10,
    getItemKey: (i) => i,
  })

  const selected = selIndex !== null ? sortedEntries[selIndex] : undefined

  // Вычисляем данные по ID (user_id / enterprise_id) выбранной записи.
  const loadResolved = useCallback(async (e: LogEntry) => {
    const uid = e.attrs ? attrValue(e.attrs.user_id) : ''
    const ent = e.attrs ? attrValue(e.attrs.enterprise_id) : ''
    if (!uid && !ent) {
      setResolved({ loading: false })
      return
    }
    setResolved({ loading: true })
    try {
      const { users, enterprises } = await resolveLogRefs({
        userIds: uid ? [uid] : [],
        enterpriseIds: ent ? [ent] : [],
      })
      setResolved({ loading: false, user: uid ? users[uid] : undefined, enterprise: ent ? enterprises[ent] : undefined })
    } catch {
      setResolved({ loading: false })
    }
  }, [])

  useEffect(() => {
    if (!selected) {
      setResolved({ loading: false })
      return
    }
    void loadResolved(selected)
  }, [selected, loadResolved])

  const hasMore = entries.length < total
  const empty = !loading && entries.length === 0

  const detailAttrs = useMemo(() => {
    if (!selected || !selected.attrs) return []
    return Object.keys(selected.attrs)
      .filter((k) => k !== 'error')
      .sort()
      .map((k) => ({ key: k, label: fieldLabel(k), value: attrValue(selected.attrs![k]) }))
  }, [selected])

  return (
    <Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 2 }}>
        <Button size="small" component={Link} to="/admin/logs" startIcon={<ArrowBackIcon />}>
          К списку дней
        </Button>
        <Button size="small" startIcon={<RefreshIcon />} onClick={reload} disabled={loading || loadingMore}>
          Обновить
        </Button>
        <Typography variant="subtitle1" sx={{ ml: 1 }}>
          Журнал за {date}
        </Typography>
      </Box>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, mb: 1 }}>
        <TextField
          select
          size="small"
          label="Уровень журналирования"
          value={level}
          onChange={(e) => setLevel(e.target.value)}
          sx={{ width: 220 }}
        >
          {LEVEL_OPTIONS.map((o) => (
            <MenuItem key={o.value} value={o.value}>
              {o.label}
            </MenuItem>
          ))}
        </TextField>
        <Typography variant="body2" color="text.secondary">
          Показано записей: {entries.length} из {total}
        </Typography>
      </Box>

      {empty ? (
        <Paper variant="outlined" sx={{ p: 6, textAlign: 'center' }}>
          <Typography variant="body2" color="text.secondary">
            Записей не найдено
          </Typography>
        </Paper>
      ) : (
        <Box sx={{ display: 'flex', gap: 2, alignItems: 'flex-start' }}>
          {/* Левая часть — таблица. */}
          <Box sx={{ flex: 1, minWidth: 0 }}>
            {loading ? (
              <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
                <CircularProgress size={28} />
              </Box>
            ) : (
              <Paper variant="outlined" sx={{ overflow: 'hidden', height: 'max(380px, calc(100vh - 340px))' }}>
                <Box
                  ref={scrollRef}
                  sx={{ height: '100%', overflow: 'auto', position: 'relative', bgcolor: '#fff' }}
                >
                  <Box sx={{ width: 'max-content', minWidth: '100%', position: 'relative' }}>
                    <Box
                      sx={{
                        position: 'sticky',
                        top: 0,
                        zIndex: 2,
                        display: 'grid',
                        gridTemplateColumns: gridTemplate,
                        bgcolor: '#f1f5f9',
                        borderBottom: '1px solid',
                        borderColor: 'divider',
                      }}
                    >
                      {columns.map((c) => (
                        <Box
                          key={c.key}
                          title={c.label}
                          onClick={() => handleSort(c.key)}
                          sx={{
                            px: 1,
                            py: 0.75,
                            display: 'flex',
                            alignItems: 'center',
                            gap: 0.5,
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                            whiteSpace: 'nowrap',
                            fontWeight: 600,
                            fontSize: '0.72rem',
                            color: 'text.secondary',
                            cursor: 'pointer',
                            userSelect: 'none',
                            boxSizing: 'border-box',
                            borderRight: '1px solid',
                            borderColor: 'divider',
                            position: 'relative',
                            '&:hover': { bgcolor: '#e2e8f0' },
                          }}
                        >
                          <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{c.label}</span>
                          {sortKey === c.key &&
                            (sortDir === 'asc' ? <ArrowUpward sx={{ fontSize: 14 }} /> : <ArrowDownward sx={{ fontSize: 14 }} />)}
                          <Box
                            onMouseDown={startResize(c.key)}
                            onClick={(e) => e.stopPropagation()}
                            sx={{
                              position: 'absolute',
                              top: 0,
                              right: 0,
                              height: '100%',
                              width: 6,
                              cursor: 'col-resize',
                              '&:hover': { bgcolor: '#94a3b8' },
                            }}
                          />
                        </Box>
                      ))}
                    </Box>

                    <Box sx={{ height: rowVirtualizer.getTotalSize(), position: 'relative' }}>
                      {rowVirtualizer.getVirtualItems().map((vr) => {
                        const e = sortedEntries[vr.index]
                        const isSel = vr.index === selIndex
                        return (
                          <Box
                            key={vr.key}
                            ref={rowVirtualizer.measureElement}
                            data-index={vr.index}
                            onClick={() => setSelIndex(isSel ? null : vr.index)}
                            title={isSel ? 'Нажмите, чтобы закрыть детализацию' : 'Нажмите для просмотра записи'}
                            sx={{
                              position: 'absolute',
                              top: 0,
                              left: 0,
                              width: '100%',
                              transform: `translateY(${vr.start}px)`,
                              display: 'grid',
                              gridTemplateColumns: gridTemplate,
                              borderBottom: '1px solid',
                              borderColor: 'divider',
                              cursor: 'pointer',
                              bgcolor: isSel ? '#eef2ff' : 'transparent',
                              '&:hover': { bgcolor: isSel ? '#e0e7ff' : '#f8fafc' },
                            }}
                          >
                            <Box
                              title={formatFullTime(e.time)}
                              sx={{
                                px: 1,
                                display: 'flex',
                                alignItems: 'center',
                                overflow: 'hidden',
                                textOverflow: 'ellipsis',
                                whiteSpace: 'nowrap',
                                fontFamily: 'monospace',
                                fontSize: '0.72rem',
                                boxSizing: 'border-box',
                                borderRight: '1px solid',
                                borderColor: 'divider',
                              }}
                            >
                              {formatTime(e.time)}
                            </Box>
                            <Box
                              sx={{
                                px: 1,
                                display: 'flex',
                                alignItems: 'center',
                                overflow: 'hidden',
                                textOverflow: 'ellipsis',
                                whiteSpace: 'nowrap',
                                color: levelColor(e.level),
                                fontWeight: 600,
                                fontSize: '0.72rem',
                                boxSizing: 'border-box',
                                borderRight: '1px solid',
                                borderColor: 'divider',
                              }}
                            >
                              {e.level}
                            </Box>
                            <Box
                              title={msgText(e)}
                              sx={{
                                px: 1,
                                py: 0.5,
                                display: 'flex',
                                alignItems: 'flex-start',
                                whiteSpace: 'normal',
                                wordBreak: 'break-word',
                                fontFamily: 'monospace',
                                fontSize: '0.72rem',
                                boxSizing: 'border-box',
                                borderRight: '1px solid',
                                borderColor: 'divider',
                              }}
                            >
                              {msgText(e)}
                            </Box>
                          </Box>
                        )
                      })}
                    </Box>
                  </Box>
                </Box>

                {hasMore && (
                  <Box sx={{ p: 1.5, display: 'flex', justifyContent: 'center', borderTop: '1px solid', borderColor: 'divider', bgcolor: '#fff' }}>
                    <Button
                      size="small"
                      variant="outlined"
                      onClick={() => {
                        setLoadingMore(true)
                        void load(offset, true)
                      }}
                      disabled={loadingMore}
                    >
                      {loadingMore ? 'Загрузка…' : `Загрузить ещё (осталось ${total - entries.length})`}
                    </Button>
                  </Box>
                )}
              </Paper>
            )}
          </Box>

          {/* Правая часть — карточка детализации. */}
          <Box sx={{ width: 400, flexShrink: 0 }}>
            {!selected ? (
              <Paper variant="outlined" sx={{ p: 3, textAlign: 'center', height: 'max(380px, calc(100vh - 340px))', display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
                <Typography variant="body2" color="text.secondary">
                  Выберите запись из журнала слева, чтобы увидеть её детализацию и данные по ID.
                </Typography>
              </Paper>
            ) : (
              <Paper variant="outlined" sx={{ p: 2, height: 'max(380px, calc(100vh - 340px))', overflowY: 'auto' }}>
                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 1 }}>
                  <Chip label={selected.level} size="small" color={selected.level.toLowerCase() === 'error' ? 'error' : selected.level.toLowerCase() === 'warn' ? 'warning' : selected.level.toLowerCase() === 'debug' ? 'default' : 'info'} sx={{ height: 20, fontSize: '0.65rem' }} />
                  <Typography variant="body2" sx={{ fontFamily: 'monospace' }} color="text.secondary">
                    {formatFullTime(selected.time)}
                  </Typography>
                </Box>

                <Typography variant="body2" sx={{ mb: 2, wordBreak: 'break-word', whiteSpace: 'pre-wrap' }}>
                  {msgText(selected)}
                </Typography>

                <Typography variant="overline" sx={{ color: 'text.secondary', display: 'block', mb: 1 }}>
                  Поля записи
                </Typography>
                <Box sx={{ display: 'flex', flexDirection: 'column' }}>
                  {detailAttrs.map(({ key, label, value }) => (
                    <Box key={key} sx={{ py: 0.5, borderBottom: '1px dashed', borderColor: 'divider' }}>
                      <Typography variant="caption" sx={{ color: 'text.secondary', fontWeight: 700, display: 'block' }}>
                        {label}
                      </Typography>
                      <Typography variant="body2" sx={{ fontFamily: 'monospace', wordBreak: 'break-word' }}>
                        {value}
                      </Typography>
                      {key === 'user_id' && resolved.user && (
                        <Typography variant="caption" sx={{ color: '#0284c7' }}>
                          {resolved.user.email} · {resolved.user.role}
                        </Typography>
                      )}
                      {key === 'enterprise_id' && resolved.enterprise && (
                        <Typography variant="caption" sx={{ color: '#0284c7' }}>
                          {resolved.enterprise}
                        </Typography>
                      )}
                    </Box>
                  ))}
                  {resolved.loading && (
                    <Box sx={{ display: 'flex', justifyContent: 'center', p: 2 }}>
                      <CircularProgress size={20} />
                    </Box>
                  )}
                </Box>
              </Paper>
            )}
          </Box>
        </Box>
      )}
    </Box>
  )
}

export default LogsDetailPage