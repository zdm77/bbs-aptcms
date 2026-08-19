import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Alert,
  Avatar,
  Box,
  Button,
  Chip,
  CircularProgress,
  FormControl,
  Grid,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TablePagination,
  TableRow,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material'
import { Add as AddIcon } from '@mui/icons-material'
import { useAuth } from '@/sketch/context/AuthContext'
import { errorMessage } from '@/sketch/services/enterprise'
import {
  changeEmployeeStatus,
  fetchEmployeeStats,
  fetchEmployees,
  fetchHrDepartments,
  fetchPositions,
} from '@/sketch/services/hr'
import {
  EMPLOYEE_STATUS_LABELS,
  type DepartmentOption,
  type EmployeeListItem,
  type EmployeeStats,
  type EmployeeStatus,
  type PositionOption,
} from './types'

function StatCard({ label, value }: { label: string; value: number | null }) {
  return (
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Typography variant="caption" color="text.secondary" sx={{ textTransform: 'uppercase' }}>
        {label}
      </Typography>
      <Typography variant="h5" sx={{ fontWeight: 700, mt: 0.5 }}>
        {value ?? '—'}
      </Typography>
    </Paper>
  )
}

function statusChip(status: EmployeeStatus) {
  const color = status === 'active' ? 'success' : status === 'archived' ? 'default' : 'error'
  return <Chip label={EMPLOYEE_STATUS_LABELS[status]} size="small" color={color} variant="outlined" />
}

function initials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean)
  return ((parts[0]?.[0] ?? '?') + (parts[1]?.[0] ?? '')).toUpperCase()
}

function formatDate(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString('ru-RU')
}

function EmployeesPage() {
  const navigate = useNavigate()
  const { user } = useAuth()
  const canEdit = user?.role === 'enterprise_admin' || user?.role === 'hr_specialist'

  const [loading, setLoading] = useState(true)
  const [items, setItems] = useState<EmployeeListItem[]>([])
  const [total, setTotal] = useState(0)
  const [stats, setStats] = useState<EmployeeStats | null>(null)
  const [departments, setDepartments] = useState<DepartmentOption[]>([])
  const [positions, setPositions] = useState<PositionOption[]>([])
  const [error, setError] = useState<string | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)

  const [search, setSearch] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [departmentId, setDepartmentId] = useState('')
  const [positionId, setPositionId] = useState('')
  const [status, setStatus] = useState<EmployeeStatus | ''>('')
  const [page, setPage] = useState(0)
  const [pageSize, setPageSize] = useState(10)

  // Поиск отправляем не на каждое нажатие клавиши.
  useEffect(() => {
    const t = setTimeout(() => {
      setDebouncedSearch(search)
      setPage(0)
    }, 400)
    return () => clearTimeout(t)
  }, [search])

  const loadList = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const resp = await fetchEmployees({
        search: debouncedSearch,
        departmentId,
        positionId,
        status,
        page: page + 1,
        pageSize,
      })
      setItems(resp.items)
      setTotal(resp.total)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить список сотрудников'))
    } finally {
      setLoading(false)
    }
  }, [debouncedSearch, departmentId, positionId, status, page, pageSize])

  const loadAux = useCallback(async () => {
    try {
      const [s, d, p] = await Promise.all([
        fetchEmployeeStats(),
        fetchHrDepartments(),
        fetchPositions(),
      ])
      setStats(s)
      setDepartments(d)
      setPositions(p)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить справочники'))
    }
  }, [])

  useEffect(() => {
    void loadList()
  }, [loadList])

  useEffect(() => {
    void loadAux()
  }, [loadAux])

  const handleStatus = async (id: string, next: EmployeeStatus) => {
    setBusyId(id)
    setError(null)
    try {
      await changeEmployeeStatus(id, next)
      await Promise.all([loadList(), loadAux()])
    } catch (err) {
      setError(errorMessage(err, 'Не удалось изменить статус'))
    } finally {
      setBusyId(null)
    }
  }

  const enterpriseName = user?.enterprise_name ?? ''
  const hasFilters = useMemo(
    () => !!(debouncedSearch || departmentId || positionId || status),
    [debouncedSearch, departmentId, positionId, status],
  )

  return (
    <Box>
      <Box
        sx={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'flex-start',
          gap: 2,
          flexWrap: 'wrap',
          mb: 3,
        }}
      >
        <Box>
          <Typography variant="h4" sx={{ fontWeight: 700 }}>
            Сотрудники
          </Typography>
          <Typography variant="body2" color="text.secondary">
            Реестр карточек сотрудников{enterpriseName ? ` — ${enterpriseName}` : ''}
          </Typography>
        </Box>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Tooltip title="Массовый импорт (п. 4.2.3) пока не реализован">
              <span>
                <Button variant="outlined" disabled>
                  Импорт из CSV/Excel
                </Button>
              </span>
            </Tooltip>
            <Button
              variant="contained"
              startIcon={<AddIcon />}
              onClick={() => navigate('/sketch/employees/new')}
            >
              Добавить сотрудника
            </Button>
          </Box>
        )}
      </Box>

      <Grid container spacing={2} sx={{ mb: 3 }}>
        <Grid size={{ xs: 6, md: 3 }}>
          <StatCard label="Всего сотрудников" value={stats?.total ?? null} />
        </Grid>
        <Grid size={{ xs: 6, md: 3 }}>
          <StatCard label="Активных" value={stats?.active ?? null} />
        </Grid>
        <Grid size={{ xs: 6, md: 3 }}>
          <StatCard label="В архиве" value={stats?.archived ?? null} />
        </Grid>
        <Grid size={{ xs: 6, md: 3 }}>
          <StatCard label="Уволено (за 90 дн.)" value={stats?.dismissedLast90d ?? null} />
        </Grid>
      </Grid>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }}>
          {error}
        </Alert>
      )}

      <Paper variant="outlined" sx={{ p: 2, mb: 2 }}>
        <Grid container spacing={2}>
          <Grid size={{ xs: 12, md: 3 }}>
            <FormControl fullWidth size="small">
              <InputLabel>Подразделение</InputLabel>
              <Select
                value={departmentId}
                label="Подразделение"
                onChange={(e) => {
                  setDepartmentId(e.target.value)
                  setPage(0)
                }}
              >
                <MenuItem value="">Все</MenuItem>
                {departments.map((d) => (
                  <MenuItem key={d.id} value={d.id}>
                    {'\u00A0'.repeat((d.depth - 1) * 3)}
                    {d.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Grid>
          <Grid size={{ xs: 12, md: 3 }}>
            <FormControl fullWidth size="small">
              <InputLabel>Должность</InputLabel>
              <Select
                value={positionId}
                label="Должность"
                onChange={(e) => {
                  setPositionId(e.target.value)
                  setPage(0)
                }}
              >
                <MenuItem value="">Все</MenuItem>
                {positions.map((p) => (
                  <MenuItem key={p.id} value={p.id}>
                    {p.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Grid>
          <Grid size={{ xs: 12, md: 2 }}>
            <FormControl fullWidth size="small">
              <InputLabel>Статус</InputLabel>
              <Select
                value={status}
                label="Статус"
                onChange={(e) => {
                  setStatus(e.target.value as EmployeeStatus | '')
                  setPage(0)
                }}
              >
                <MenuItem value="">Все</MenuItem>
                <MenuItem value="active">Активен</MenuItem>
                <MenuItem value="archived">В архиве</MenuItem>
                <MenuItem value="dismissed">Уволен</MenuItem>
              </Select>
            </FormControl>
          </Grid>
          <Grid size={{ xs: 12, md: 4 }}>
            <TextField
              fullWidth
              size="small"
              placeholder="ФИО, табельный номер, телефон, email…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </Grid>
        </Grid>
      </Paper>

      <TableContainer component={Paper} variant="outlined">
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Сотрудник</TableCell>
              <TableCell>Табельный №</TableCell>
              <TableCell>Должность</TableCell>
              <TableCell>Подразделение</TableCell>
              <TableCell>Дата приёма</TableCell>
              <TableCell>Телефон</TableCell>
              <TableCell>Статус</TableCell>
              <TableCell align="right">Действия</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {loading ? (
              <TableRow>
                <TableCell colSpan={8} align="center" sx={{ py: 6 }}>
                  <CircularProgress size={28} />
                </TableCell>
              </TableRow>
            ) : items.length === 0 ? (
              <TableRow>
                <TableCell colSpan={8} align="center" sx={{ py: 6 }}>
                  <Typography variant="body2" color="text.secondary">
                    {hasFilters
                      ? 'По заданным условиям сотрудники не найдены'
                      : 'Сотрудников пока нет — добавьте первую карточку'}
                  </Typography>
                </TableCell>
              </TableRow>
            ) : (
              items.map((e) => (
                <TableRow key={e.id} hover>
                  <TableCell>
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
                      <Avatar src={e.photoUrl || undefined} sx={{ width: 32, height: 32, fontSize: '0.8rem' }}>
                        {initials(e.fullName)}
                      </Avatar>
                      <Box>
                        <Typography variant="body2" sx={{ fontWeight: 600 }}>
                          {e.fullName}
                        </Typography>
                        {e.email && (
                          <Typography variant="caption" color="text.secondary">
                            {e.email}
                          </Typography>
                        )}
                      </Box>
                    </Box>
                  </TableCell>
                  <TableCell>{e.tabNumber}</TableCell>
                  <TableCell>{e.position}</TableCell>
                  <TableCell>{e.department}</TableCell>
                  <TableCell>{formatDate(e.hireDate)}</TableCell>
                  <TableCell>{e.phone || '—'}</TableCell>
                  <TableCell>{statusChip(e.status)}</TableCell>
                  <TableCell align="right">
                    <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 1 }}>
                      <Button size="small" onClick={() => navigate(`/sketch/employees/${e.id}`)}>
                          Открыть
                        </Button>
                      {canEdit && e.status === 'active' && (
                        <Button
                          size="small"
                          disabled={busyId === e.id}
                          onClick={() => handleStatus(e.id, 'archived')}
                        >
                          Архив
                        </Button>
                      )}
                      {canEdit && e.status === 'archived' && (
                        <Button
                          size="small"
                          disabled={busyId === e.id}
                          onClick={() => handleStatus(e.id, 'active')}
                        >
                          Восстановить
                        </Button>
                      )}
                    </Box>
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>

        <TablePagination
          component="div"
          count={total}
          page={page}
          onPageChange={(_, p) => setPage(p)}
          rowsPerPage={pageSize}
          onRowsPerPageChange={(e) => {
            setPageSize(parseInt(e.target.value, 10))
            setPage(0)
          }}
          rowsPerPageOptions={[5, 10, 25, 50]}
          labelRowsPerPage="Строк на странице:"
          labelDisplayedRows={({ from, to, count }) => `Показано ${from}–${to} из ${count}`}
        />
      </TableContainer>
    </Box>
  )
}

export default EmployeesPage
