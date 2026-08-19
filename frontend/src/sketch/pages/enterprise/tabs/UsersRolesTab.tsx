import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Avatar,
  Box,
  Button,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  FormControlLabel,
  InputAdornment,
  InputLabel,
  MenuItem,
  Paper,
  Radio,
  RadioGroup,
  Select,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Typography,
  type SxProps,
} from '@mui/material'
import {
  Add as AddIcon,
  Download as DownloadIcon,
  FiberManualRecord as DotIcon,
  Remove as RemoveIcon,
  Search as SearchIcon,
} from '@mui/icons-material'
import {
  errorMessage,
  fetchDepartments,
  fetchUsers,
  updateUser,
} from '@/sketch/services/enterprise'
import {
  ROLE_LABELS,
  STATUS_LABELS,
  type DepartmentOption,
  type UserProfile,
  type UserRole,
  type UserStatus,
} from '../types'

interface Props {
  currentUserId: string
  readOnly?: boolean
}

type Notice = { severity: 'success' | 'info' | 'warning'; text: string }

/* ─────────────────────────── helpers ─────────────────────────── */

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return '?'
  return ((parts[0]?.[0] ?? '') + (parts[1]?.[0] ?? '')).toUpperCase()
}

function pluralDays(n: number): string {
  const d10 = n % 10
  const d100 = n % 100
  if (d10 === 1 && d100 !== 11) return 'день'
  if (d10 >= 2 && d10 <= 4 && (d100 < 12 || d100 > 14)) return 'дня'
  return 'дней'
}

/** «Сегодня, 09:14» / «Вчера, 17:32» / «3 дня назад» / «28.05.2026». */
function formatLastLogin(iso?: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  const now = new Date()
  const startToday = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const startDay = new Date(d.getFullYear(), d.getMonth(), d.getDate())
  const diff = Math.round((startToday.getTime() - startDay.getTime()) / 86400000)
  const time = d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
  if (diff === 0) return `Сегодня, ${time}`
  if (diff === 1) return `Вчера, ${time}`
  if (diff > 1 && diff < 7) return `${diff} ${pluralDays(diff)} назад`
  return d.toLocaleDateString('ru-RU')
}

const ROLE_CHIP_SX: Record<UserRole, SxProps> = {
  enterprise_admin: { bgcolor: '#E8EAF6', color: '#283593', fontWeight: 600 },
  hr_specialist: { bgcolor: '#E8F5E9', color: '#2E7D32' },
  department_head: { bgcolor: '#FFF3E0', color: '#E65100', fontWeight: 600 },
}

const HEAD_CELL: SxProps = {
  fontWeight: 700,
  fontSize: '0.72rem',
  letterSpacing: 0.6,
  textTransform: 'uppercase',
  color: 'text.secondary',
  whiteSpace: 'nowrap',
}

function statusChip(status: UserStatus) {
  const sx: SxProps =
    status === 'active'
      ? { bgcolor: '#E8F5E9', color: '#2E7D32' }
      : status === 'blocked'
        ? { bgcolor: '#FFEBEE', color: '#C62828' }
        : { bgcolor: '#E8EAF6', color: '#3949AB' }
  return (
    <Chip
      label={STATUS_LABELS[status] ?? status}
      size="small"
      sx={sx}
      icon={<DotIcon sx={{ fontSize: 10, color: 'inherit' }} />}
    />
  )
}

function twoFaCell(u: UserProfile) {
  if (u.status === 'invited') {
    return (
      <Typography variant="body2" sx={{ color: 'text.secondary' }}>
        —
      </Typography>
    )
  }
  return (
    <Chip
      label={u.twoFaEnabled ? 'Вкл' : 'Выкл'}
      size="small"
      sx={
        u.twoFaEnabled
          ? { bgcolor: '#E8F5E9', color: '#2E7D32' }
          : { bgcolor: '#ECEFF1', color: '#607D8B' }
      }
    />
  )
}

/* ─────────────── форма приглашения (отправка пока стаб) ─────────────── */

function InviteUserForm({
  departments,
  readOnly,
  onNotify,
}: {
  departments: DepartmentOption[]
  readOnly: boolean
  onNotify: (text: string) => void
}) {
  const [open, setOpen] = useState(true)
  const [email, setEmail] = useState('')
  const [departmentId, setDepartmentId] = useState('')
  const [role, setRole] = useState<UserRole>('hr_specialist')
  const [formError, setFormError] = useState<string | null>(null)

  const submit = () => {
    const clean = email.trim().toLowerCase()
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(clean)) {
      setFormError('Укажите корректный email для приглашения.')
      return
    }
    if (role === 'department_head' && !departmentId) {
      setFormError('Для роли «Руководитель подразделения» выберите подразделение.')
      return
    }
    setFormError(null)
    onNotify(
      'Рассылка писем ещё не подключена: приглашение физически не отправлено. ' +
        'После подключения почтового шлюза кнопка создаст приглашение и отправит письмо (п. 4.2.1).',
    )
  }

  return (
    <Paper variant="outlined" sx={{ p: 2.5, borderStyle: 'dashed', borderColor: 'primary.main' }}>
      <Box
        sx={{ display: 'flex', alignItems: 'center', gap: 0.75, cursor: 'pointer', userSelect: 'none' }}
        onClick={() => setOpen((v) => !v)}
      >
        {open ? (
          <RemoveIcon sx={{ fontSize: 18, color: 'primary.main' }} />
        ) : (
          <AddIcon sx={{ fontSize: 18, color: 'primary.main' }} />
        )}
        <Typography sx={{ fontWeight: 700, color: 'primary.main' }}>Пригласить пользователя</Typography>
      </Box>

      {open && (
        <Box sx={{ mt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <TextField
            label="Email для приглашения"
            placeholder="name@company.ru"
            size="small"
            fullWidth
            value={email}
            disabled={readOnly}
            onChange={(e) => setEmail(e.target.value)}
          />
          <FormControl fullWidth size="small">
            <InputLabel shrink>Подразделение (если роль «Руководитель»)</InputLabel>
            <Select
              value={departmentId}
              label={'Подразделение (если роль «Руководитель»)'}
              displayEmpty
              disabled={readOnly}
              onChange={(e) => setDepartmentId(e.target.value)}
            >
              <MenuItem value="">Не выбрано</MenuItem>
              {departments.map((d) => (
                <MenuItem key={d.id} value={d.id}>
                  {'\u00A0'.repeat((d.depth - 1) * 3)}
                  {d.name}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <Button variant="contained" fullWidth disabled={readOnly} onClick={submit}>
            Отправить приглашение
          </Button>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
            <Typography variant="body2" sx={{ color: 'text.secondary', whiteSpace: 'nowrap' }}>
              Роль * (одна из трёх):
            </Typography>
            <RadioGroup row value={role} onChange={(e) => setRole(e.target.value as UserRole)}>
              {(Object.keys(ROLE_LABELS) as UserRole[]).map((r) => (
                <FormControlLabel
                  key={r}
                  value={r}
                  disabled={readOnly}
                  control={<Radio size="small" />}
                  label={<Typography variant="body2">{ROLE_LABELS[r]}</Typography>}
                />
              ))}
            </RadioGroup>
          </Box>
          {formError && <Alert severity="error">{formError}</Alert>}
        </Box>
      )}
    </Paper>
  )
}

/* ─────────────────────────────── вкладка ─────────────────────────────── */

function UsersRolesTab({ currentUserId, readOnly = false }: Props) {
  const [loading, setLoading] = useState(true)
  const [users, setUsers] = useState<UserProfile[]>([])
  const [departments, setDepartments] = useState<DepartmentOption[]>([])
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<Notice | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)

  // Фильтры (роль, статус, поиск) работают клиентски по загруженному списку.
  const [roleFilter, setRoleFilter] = useState<UserRole | ''>('')
  const [statusFilter, setStatusFilter] = useState<UserStatus | ''>('')
  const [search, setSearch] = useState('')

  const [editing, setEditing] = useState<UserProfile | null>(null)
  const [editRole, setEditRole] = useState<UserRole>('hr_specialist')
  const [editDept, setEditDept] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [list, depts] = await Promise.all([fetchUsers(), fetchDepartments()])
      setUsers(list)
      setDepartments(depts)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить список пользователей'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return users.filter((u) => {
      if (roleFilter && u.role !== roleFilter) return false
      if (statusFilter && u.status !== statusFilter) return false
      if (q && !u.fullName.toLowerCase().includes(q) && !u.email.toLowerCase().includes(q)) {
        return false
      }
      return true
    })
  }, [users, roleFilter, statusFilter, search])

  const applyUpdate = async (id: string, payload: Parameters<typeof updateUser>[1]) => {
    setBusyId(id)
    setError(null)
    setNotice(null)
    try {
      await updateUser(id, payload)
      setUsers(await fetchUsers())
      setNotice({ severity: 'success', text: 'Изменения сохранены.' })
    } catch (err) {
      setError(errorMessage(err, 'Не удалось изменить пользователя'))
    } finally {
      setBusyId(null)
    }
  }

  const openEdit = (u: UserProfile) => {
    setEditing(u)
    setEditRole(u.role)
    setEditDept(u.departmentId ?? '')
  }

  const submitEdit = async () => {
    if (!editing) return
    const payload = {
      role: editRole,
      departmentId: editRole === 'department_head' ? editDept : null,
    }
    setEditing(null)
    await applyUpdate(editing.id, payload)
  }

  const exportCsv = () => {
    const header = ['ФИО', 'Email', 'Роль', 'Подразделение', '2FA', 'Статус', 'Последний вход']
    const rows = filtered.map((u) => [
      u.fullName || '—',
      u.email,
      ROLE_LABELS[u.role] ?? u.role,
      u.department || '',
      u.status === 'invited' ? '—' : u.twoFaEnabled ? 'Вкл' : 'Выкл',
      STATUS_LABELS[u.status] ?? u.status,
      formatLastLogin(u.lastLogin),
    ])
    const csv =
      '\uFEFF' +
      [header, ...rows]
        .map((r) => r.map((c) => '"' + String(c).replace(/"/g, '""') + '"').join(';'))
        .join('\r\n')
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'users_roles.csv'
    a.click()
    URL.revokeObjectURL(url)
    setNotice({ severity: 'info', text: `Список экспортирован: строк — ${filtered.length}.` })
  }

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 4 }}>
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
      <Alert severity="info" variant="outlined" sx={{ borderStyle: 'dashed' }}>
        Раздел доступен только роли «Администратор предприятия» — согласно матрице прав (п. 3.1).
        «Назначение прав кадровикам» относится к правам Администратора; у роли «Кадровик» доступа
        к этому разделу нет.
      </Alert>

      {error && (
        <Alert severity="error" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
      {notice && (
        <Alert severity={notice.severity} onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}

      <InviteUserForm
        departments={departments}
        readOnly={readOnly}
        onNotify={(text) => setNotice({ severity: 'warning', text })}
      />

      <Paper variant="outlined" sx={{ p: 2 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
          <Select
            size="small"
            value={roleFilter}
            displayEmpty
            sx={{ minWidth: 150 }}
            onChange={(e) => setRoleFilter(e.target.value as UserRole | '')}
          >
            <MenuItem value="">Роль</MenuItem>
            {(Object.keys(ROLE_LABELS) as UserRole[]).map((r) => (
              <MenuItem key={r} value={r}>
                {ROLE_LABELS[r]}
              </MenuItem>
            ))}
          </Select>
          <Select
            size="small"
            value={statusFilter}
            displayEmpty
            sx={{ minWidth: 150 }}
            onChange={(e) => setStatusFilter(e.target.value as UserStatus | '')}
          >
            <MenuItem value="">Статус</MenuItem>
            {(Object.keys(STATUS_LABELS) as UserStatus[]).map((s) => (
              <MenuItem key={s} value={s}>
                {STATUS_LABELS[s]}
              </MenuItem>
            ))}
          </Select>
          <TextField
            size="small"
            placeholder="ФИО, email…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            sx={{ minWidth: 240, flexGrow: 1 }}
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
          <Button
            size="small"
            variant="outlined"
            startIcon={<DownloadIcon />}
            onClick={exportCsv}
            disabled={filtered.length === 0}
          >
            Экспорт списка
          </Button>
        </Box>

        <TableContainer sx={{ mt: 2 }}>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell sx={HEAD_CELL}>Пользователь</TableCell>
                <TableCell sx={HEAD_CELL}>Роль</TableCell>
                <TableCell sx={HEAD_CELL}>2FA</TableCell>
                <TableCell sx={HEAD_CELL}>Статус</TableCell>
                <TableCell sx={HEAD_CELL}>Последний вход</TableCell>
                <TableCell sx={HEAD_CELL} align="right">Действия</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {filtered.map((u) => {
                const isSelf = u.id === currentUserId
                const busy = busyId === u.id
                return (
                  <TableRow key={u.id} hover>
                    <TableCell>
                      <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
                        <Avatar
                          sx={{
                            width: 32,
                            height: 32,
                            fontSize: '0.8rem',
                            bgcolor: u.fullName ? undefined : 'grey.400',
                          }}
                        >
                          {initials(u.fullName)}
                        </Avatar>
                        <Box>
                          <Typography variant="body2" sx={{ fontWeight: 600 }}>
                            {u.fullName || '—'}
                            {isSelf && (
                              <Typography component="span" variant="caption" sx={{ color: 'text.secondary' }}>
                                {' '}
                                (это вы)
                              </Typography>
                            )}
                          </Typography>
                          <Typography variant="caption" sx={{ color: 'text.secondary', display: 'block' }}>
                            {u.email}
                          </Typography>
                        </Box>
                      </Box>
                    </TableCell>
                    <TableCell>
                      <Chip label={ROLE_LABELS[u.role] ?? u.role} size="small" sx={ROLE_CHIP_SX[u.role]} />
                      {u.department && (
                        <Typography variant="caption" sx={{ color: 'text.secondary', display: 'block', mt: 0.5 }}>
                          {u.department}
                        </Typography>
                      )}
                    </TableCell>
                    <TableCell>{twoFaCell(u)}</TableCell>
                    <TableCell>{statusChip(u.status)}</TableCell>
                    <TableCell>
                      <Typography variant="body2" sx={{ whiteSpace: 'nowrap' }}>
                        {formatLastLogin(u.lastLogin)}
                      </Typography>
                    </TableCell>
                    <TableCell align="right" sx={{ whiteSpace: 'nowrap' }}>
                      {readOnly ? (
                        <Typography variant="caption" sx={{ color: 'text.secondary' }}>
                          —
                        </Typography>
                      ) : isSelf ? (
                        <>
                          <Button size="small" disabled sx={{ mr: 1 }}>
                            Изменить роль
                          </Button>
                          <Button size="small" color="error" disabled>
                            Заблокировать
                          </Button>
                        </>
                      ) : u.status === 'invited' ? (
                        <>
                          <Button
                            size="small"
                            sx={{ mr: 1 }}
                            onClick={() =>
                              setNotice({
                                severity: 'warning',
                                text: 'Повторная отправка приглашения будет доступна после подключения почтового шлюза: физическая рассылка пока не реализована.',
                              })
                            }
                          >
                            Отправить повторно
                          </Button>
                          <Button
                            size="small"
                            color="error"
                            onClick={() =>
                              setNotice({
                                severity: 'warning',
                                text: 'Отмена приглашения будет доступна после подключения почтового шлюза: физическая рассылка пока не реализована.',
                              })
                            }
                          >
                            Отменить
                          </Button>
                        </>
                      ) : u.status === 'blocked' ? (
                        <Button size="small" disabled={busy} onClick={() => applyUpdate(u.id, { status: 'active' })}>
                          Разблокировать
                        </Button>
                      ) : (
                        <>
                          <Button size="small" disabled={busy} sx={{ mr: 1 }} onClick={() => openEdit(u)}>
                            Изменить роль
                          </Button>
                          <Button
                            size="small"
                            color="error"
                            disabled={busy}
                            onClick={() => applyUpdate(u.id, { status: 'blocked' })}
                          >
                            Заблокировать
                          </Button>
                        </>
                      )}
                    </TableCell>
                  </TableRow>
                )
              })}
              {filtered.length === 0 && (
                <TableRow>
                  <TableCell colSpan={6}>
                    <Typography variant="body2" sx={{ color: 'text.secondary', py: 2, textAlign: 'center' }}>
                      Пользователи не найдены по заданным условиям
                    </Typography>
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </TableContainer>

        <Typography variant="caption" sx={{ color: 'text.secondary', display: 'block', mt: 1 }}>
          Показано: {filtered.length} из {users.length}. На предприятии должен оставаться хотя бы один активный
          администратор — блокировка и понижение роли последнего будут отклонены (п. 4.2.1).
        </Typography>
      </Paper>

      <Dialog open={!!editing} onClose={() => setEditing(null)} fullWidth maxWidth="xs">
        <DialogTitle>Изменение роли</DialogTitle>
        <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: 2, pt: 1 }}>
          <Typography variant="body2" sx={{ color: 'text.secondary' }}>
            {editing?.fullName || editing?.email}
          </Typography>
          <FormControl fullWidth size="small" sx={{ mt: 1 }}>
            <InputLabel>Роль</InputLabel>
            <Select
              value={editRole}
              label="Роль"
              onChange={(e) => setEditRole(e.target.value as UserRole)}
            >
              {(Object.keys(ROLE_LABELS) as UserRole[]).map((r) => (
                <MenuItem key={r} value={r}>
                  {ROLE_LABELS[r]}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          {editRole === 'department_head' && (
            <FormControl fullWidth size="small">
              <InputLabel>Подразделение</InputLabel>
              <Select value={editDept} label="Подразделение" onChange={(e) => setEditDept(e.target.value)}>
                {departments.map((d) => (
                  <MenuItem key={d.id} value={d.id}>
                    {'\u00A0'.repeat((d.depth - 1) * 3)}
                    {d.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditing(null)}>Отмена</Button>
          <Button
            variant="contained"
            onClick={submitEdit}
            disabled={editRole === 'department_head' && !editDept}
          >
            Сохранить
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}

export default UsersRolesTab