import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  FormControl,
  Grid,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Switch,
  Tab,
  Tabs,
  TextField,
  Typography,
} from '@mui/material'
import { Add as AddIcon } from '@mui/icons-material'
import { useAuth } from '@/sketch/context/AuthContext'
import { errorMessage } from '@/sketch/services/enterprise'
import { fetchHrDepartments, fetchEmployees } from '@/sketch/services/hr'
import {
  completeNote,
  createNote,
  deleteNote,
  fetchNotes,
  updateNote,
} from '@/sketch/services/notes'
import { notificationsChanged } from '@/sketch/services/notifications'
import type { DepartmentOption } from '@/sketch/pages/employees/types'
import NoteFormDialog, { type EmployeeOption } from './NoteFormDialog'
import NoteList from './NoteList'
import type { Note } from './types'

function StatCard({ label, value, danger }: { label: string; value: number; danger?: boolean }) {
  return (
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Typography variant="caption" color="text.secondary" sx={{ textTransform: 'uppercase' }}>
        {label}
      </Typography>
      <Typography variant="h5" sx={{ fontWeight: 700, mt: 0.5, color: danger ? 'error.main' : 'inherit' }}>
        {value}
      </Typography>
    </Paper>
  )
}

export default function NotesPage() {
  const { user } = useAuth()
  const currentUserId = user?.id

  const [notes, setNotes] = useState<Note[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [employees, setEmployees] = useState<EmployeeOption[]>([])
  const [departments, setDepartments] = useState<DepartmentOption[]>([])

  const [search, setSearch] = useState('')
  const [debouncedSearch, setDebouncedSearch] = useState('')
  const [departmentFilter, setDepartmentFilter] = useState('')
  const [employeeFilter, setEmployeeFilter] = useState('')
  const [onlyMine, setOnlyMine] = useState(false)
  const [tab, setTab] = useState(0)

  const [dialogOpen, setDialogOpen] = useState(false)
  const [editingNote, setEditingNote] = useState<Note | null | undefined>(undefined)

  const loadAux = useCallback(async () => {
    try {
      const [depts, emps] = await Promise.all([
        fetchHrDepartments(),
        fetchEmployees({ page: 1, pageSize: 200 }),
      ])
      setDepartments(depts)
      setEmployees(emps.items.map((e) => ({ id: e.id, name: e.fullName })))
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить справочники'))
    }
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const items = await fetchNotes({
        text: debouncedSearch,
        departmentId: departmentFilter || undefined,
        employeeId: employeeFilter || undefined,
        authorId: onlyMine ? currentUserId : undefined,
      })
      setNotes(items)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить заметки'))
    } finally {
      setLoading(false)
    }
  }, [debouncedSearch, departmentFilter, employeeFilter, onlyMine, currentUserId])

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

  const counts = useMemo(() => {
    const active = notes.filter((n) => n.status === 'active').length
    const overdue = notes.filter((n) => n.status === 'overdue').length
    const completed = notes.filter((n) => n.status === 'completed').length
    return { total: notes.length, active, overdue, completed }
  }, [notes])

  const visible = useMemo(() => {
    switch (tab) {
      case 1:
        return notes.filter((n) => n.status === 'active')
      case 2:
        return notes.filter((n) => n.status !== 'completed' && !!n.remindAt)
      case 3:
        return notes.filter((n) => n.status === 'completed')
      default:
        return notes
    }
  }, [notes, tab])

  const openCreate = () => {
    setEditingNote(null)
    setDialogOpen(true)
  }
  const openEdit = (n: Note) => {
    setEditingNote(n)
    setDialogOpen(true)
  }

  const handleSubmit = async (payload: any) => {
    if (editingNote) {
      await updateNote(editingNote.id, payload)
    } else {
      await createNote(payload)
    }
    setDialogOpen(false)
    await load()
    notificationsChanged()
  }

  const handleComplete = async (n: Note) => {
    setError(null)
    try {
      await completeNote(n.id)
      await load()
      notificationsChanged()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось отметить заметку выполненной'))
    }
  }

  const handleDelete = async (n: Note) => {
    if (!window.confirm('Удалить заметку?')) return
    setError(null)
    try {
      await deleteNote(n.id)
      await load()
      notificationsChanged()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось удалить заметку'))
    }
  }

  return (
    <Box>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 2, flexWrap: 'wrap', mb: 3 }}>
        <Box>
          <Typography variant="h4" sx={{ fontWeight: 700 }}>
            Заметки и напоминания
          </Typography>
          <Typography variant="body2" color="text.secondary">
            Общий рабочий инструмент кадровой службы — заметки не видны сотрудникам
          </Typography>
        </Box>
        <Button variant="contained" startIcon={<AddIcon />} onClick={openCreate}>
          Новая заметка
        </Button>
      </Box>

      <Grid container spacing={2} sx={{ mb: 3 }}>
        <Grid size={{ xs: 6, md: 3 }}>
          <StatCard label="Всего заметок" value={counts.total} />
        </Grid>
        <Grid size={{ xs: 6, md: 3 }}>
          <StatCard label="Активных" value={counts.active} />
        </Grid>
        <Grid size={{ xs: 6, md: 3 }}>
          <StatCard label="Просроченных" value={counts.overdue} danger={counts.overdue > 0} />
        </Grid>
        <Grid size={{ xs: 6, md: 3 }}>
          <StatCard label="Выполненных" value={counts.completed} />
        </Grid>
      </Grid>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <Tabs value={tab} onChange={(_, v) => setTab(v)} sx={{ borderBottom: 1, borderColor: 'divider', mb: 2 }}>
        <Tab label={`Все (${counts.total})`} />
        <Tab label={`Активные (${counts.active})`} />
        <Tab label={`С напоминаниями (${counts.overdue + notes.filter((n) => n.status === 'active' && !!n.remindAt).length})`} />
        <Tab label={`Выполненные (${counts.completed})`} />
      </Tabs>

      <Paper variant="outlined" sx={{ p: 2, mb: 2 }}>
        <Grid container spacing={2} sx={{ alignItems: "center" }}>
          <Grid size={{ xs: 12, md: 4 }}>
            <TextField
              fullWidth
              size="small"
              placeholder="Поиск по тексту заметки…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 3 }}>
            <FormControl fullWidth size="small">
              <InputLabel>Подразделение</InputLabel>
              <Select value={departmentFilter} label="Подразделение" onChange={(e) => setDepartmentFilter(e.target.value)}>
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
              <InputLabel>Сотрудник</InputLabel>
              <Select value={employeeFilter} label="Сотрудник" onChange={(e) => setEmployeeFilter(e.target.value)}>
                <MenuItem value="">Все</MenuItem>
                {employees.map((e) => (
                  <MenuItem key={e.id} value={e.id}>
                    {e.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Grid>
          <Grid size={{ xs: 12, md: 2 }}>
            <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'flex-end', gap: 1 }}>
              <Typography variant="body2">Только мои</Typography>
              <Switch checked={onlyMine} onChange={(e) => setOnlyMine(e.target.checked)} />
            </Box>
          </Grid>
        </Grid>
      </Paper>

      <Paper variant="outlined" sx={{ p: 2 }}>
        <NoteList
          notes={visible}
          currentUserId={currentUserId}
          loading={loading}
          emptyText="Заметок по заданным условиям нет"
          onComplete={handleComplete}
          onEdit={openEdit}
          onDelete={handleDelete}
        />
      </Paper>

      <NoteFormDialog
        open={dialogOpen}
        note={editingNote ?? null}
        employees={employees}
        departments={departments}
        onClose={() => setDialogOpen(false)}
        onSubmit={handleSubmit}
      />
    </Box>
  )
}
