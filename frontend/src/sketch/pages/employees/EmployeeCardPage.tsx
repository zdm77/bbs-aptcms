import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  Alert,
  Autocomplete,
  Avatar,
  Box,
  Breadcrumbs,
  Button,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogContentText,
  DialogTitle,
  FormControl,
  Grid,
  InputLabel,
  Link,
  MenuItem,
  Paper,
  Select,
  Tab,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  Tabs,
  TextField,
  Typography,
} from '@mui/material'
import { errorMessage } from '@/sketch/services/enterprise'
import { useAuth } from '@/sketch/context/AuthContext'
import {
  changeEmployeeStatus,
  deleteEmployeeDocument,
  downloadEmployeeDocument,
  fetchEmployee,
  fetchEmployeeStatusHistory,
  fetchHrDepartments,
  fetchPositions,
  updateEmployee,
  uploadEmployeeDocument,
} from '@/sketch/services/hr'
import {
  completeNote,
  createNote,
  deleteNote,
  fetchNotes,
  updateNote,
} from '@/sketch/services/notes'
import NoteFormDialog from '@/sketch/pages/notes/NoteFormDialog'
import NoteList from '@/sketch/pages/notes/NoteList'
import type { Note, NotePayload } from '@/sketch/pages/notes/types'
import { Add as AddIcon } from '@mui/icons-material'
import {
  EMPLOYEE_DOCUMENT_ACCEPT,
  EMPLOYEE_DOCUMENT_LABELS,
  EMPLOYEE_DOCUMENT_MAX_MB,
  EMPLOYEE_STATUS_LABELS,
  type DepartmentOption,
  type EmployeeCard,
  type EmployeeDocumentKind,
  type EmployeeStatus,
  type EmployeeStatusHistoryItem,
  type PositionOption,
} from './types'

function initials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/).filter(Boolean)
  return ((parts[0]?.[0] ?? '?') + (parts[1]?.[0] ?? '')).toUpperCase()
}

function formatDate(iso: string | undefined | null): string {
  if (!iso) return '—'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString('ru-RU')
}

function formatDateTime(iso: string | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${d.toLocaleDateString('ru-RU')} ${d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })}`
}

function statusColor(status: EmployeeStatus): 'success' | 'default' | 'error' {
  return status === 'active' ? 'success' : status === 'archived' ? 'default' : 'error'
}

interface FormState {
  fullName: string
  tabNumber: string
  position: PositionOption | string | null
  departmentId: string
  hireDate: string
  phone: string
  email: string
}

type Errors = Partial<Record<keyof FormState, string>>

function toForm(card: EmployeeCard): FormState {
  return {
    fullName: card.fullName,
    tabNumber: card.tabNumber,
    position: { id: card.positionId, name: card.position },
    departmentId: card.departmentId,
    hireDate: card.hireDate.slice(0, 10),
    phone: card.phone,
    email: card.email,
  }
}

function validate(f: FormState): Errors {
  const e: Errors = {}
  if (!f.fullName.trim()) e.fullName = 'Обязательное поле'
  if (!f.tabNumber.trim()) e.tabNumber = 'Обязательное поле'
  if (!f.position) e.position = 'Выберите или введите должность'
  if (!f.departmentId) e.departmentId = 'Обязательное поле'
  if (!f.hireDate) {
    e.hireDate = 'Обязательное поле'
  } else if (new Date(f.hireDate) > new Date()) {
    e.hireDate = 'Дата приёма не может быть в будущем'
  }
  if (!f.phone.trim()) {
    e.phone = 'Обязательное поле'
  } else if (!/^\+?\d[\d\s\-()]{9,19}$/.test(f.phone.trim())) {
    e.phone = 'Например: +7 900 123-45-67'
  }
  if (f.email && !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(f.email)) e.email = 'Неверный формат'
  return e
}

const DOC_KINDS: EmployeeDocumentKind[] = ['job_instruction', 'employment_contract']

function EmployeeCardPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const { user } = useAuth()
  const canEdit = user?.role === 'enterprise_admin' || user?.role === 'hr_specialist'

  const [loading, setLoading] = useState(true)
  const [card, setCard] = useState<EmployeeCard | null>(null)
  const [departments, setDepartments] = useState<DepartmentOption[]>([])
  const [positions, setPositions] = useState<PositionOption[]>([])
  const [history, setHistory] = useState<EmployeeStatusHistoryItem[]>([])
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [uploadingKind, setUploadingKind] = useState<EmployeeDocumentKind | null>(null)
  const [cardNotes, setCardNotes] = useState<Note[]>([])
  const [cardNotesLoading, setCardNotesLoading] = useState(false)
  const [notesDialog, setNotesDialog] = useState(false)
  const [editingCardNote, setEditingCardNote] = useState<Note | null | undefined>(undefined)

  const [tab, setTab] = useState(0)
  const [form, setForm] = useState<FormState | null>(null)
  const [errors, setErrors] = useState<Errors>({})
  const [touched, setTouched] = useState(false)

  // Диалог архивации / увольнения.
  const [statusDialog, setStatusDialog] = useState<false | EmployeeStatus>(false)
  const [reason, setReason] = useState('')
  const [statusSaving, setStatusSaving] = useState(false)
  const [statusError, setStatusError] = useState<string | null>(null)

  // Скрытый файловый ввод для выбранного вида документа.
  const fileInputRef = useRef<HTMLInputElement>(null)
  const pendingKind = useRef<EmployeeDocumentKind | null>(null)

  const load = useCallback(async () => {
    if (!id) return
    setLoading(true)
    setError(null)
    try {
      const [c, d, p, n] = await Promise.all([
        fetchEmployee(id),
        fetchHrDepartments(),
        fetchPositions(),
        fetchNotes({ employeeId: id }).catch(() => []),
      ])
      setCard(c)
      setCardNotes(n ?? [])
      setDepartments(d)
      setPositions(p)
      setForm(toForm(c))
      setErrors({})
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить карточку сотрудника'))
    } finally {
      setLoading(false)
    }
  }, [id])

  useEffect(() => {
    void load()
  }, [load])

  const loadHistory = useCallback(async () => {
    if (!id) return
    try {
      setHistory(await fetchEmployeeStatusHistory(id))
    } catch {
      setHistory([])
    }
  }, [id])

  useEffect(() => {
    if (tab === 3 && id) void loadHistory()
  }, [tab, id, loadHistory])

  const set = <K extends keyof FormState>(field: K, value: FormState[K]) => {
    if (!form) return
    setForm((prev) => {
      if (!prev) return prev
      const next = { ...prev, [field]: value }
      if (touched) setErrors(validate(next))
      return next
    })
  }

  const dirty = useMemo(() => {
    if (!card || !form) return false
    const pos = typeof form.position === 'object' && form.position ? form.position.id : ''
    return (
      form.fullName !== card.fullName ||
      form.tabNumber !== card.tabNumber ||
      pos !== card.positionId ||
      form.departmentId !== card.departmentId ||
      form.hireDate !== card.hireDate.slice(0, 10) ||
      form.phone !== card.phone ||
      form.email !== card.email
    )
  }, [card, form])

  const handleSave = async () => {
    if (!form || !id) return
    setTouched(true)
    const found = validate(form)
    setErrors(found)
    if (Object.keys(found).length > 0) return

    setSaving(true)
    setError(null)
    try {
      const position = form.position
      const updated = await updateEmployee(id, {
        fullName: form.fullName.trim(),
        tabNumber: form.tabNumber.trim(),
        positionId: typeof position === 'object' && position ? position.id : undefined,
        positionName: typeof position === 'string' ? position.trim() : undefined,
        departmentId: form.departmentId,
        hireDate: form.hireDate,
        phone: form.phone.trim(),
        email: form.email.trim() || undefined,
      })
      setCard(updated)
      setForm(toForm(updated))
      setErrors({})
    } catch (err) {
      setError(errorMessage(err, 'Не удалось сохранить изменения'))
    } finally {
      setSaving(false)
    }
  }

  const pickDocument = (kind: EmployeeDocumentKind) => {
    pendingKind.current = kind
    fileInputRef.current?.click()
  }

  const handlePickFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    const kind = pendingKind.current
    pendingKind.current = null
    if (!file || !kind || !id) return
    if (file.size > EMPLOYEE_DOCUMENT_MAX_MB * 1024 * 1024) {
      setError(`Файл «${file.name}» больше ${EMPLOYEE_DOCUMENT_MAX_MB} МБ`)
      return
    }
    setUploadingKind(kind)
    setError(null)
    try {
      await uploadEmployeeDocument(id, kind, file)
      setCard(await fetchEmployee(id))
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить файл'))
    } finally {
      setUploadingKind(null)
    }
  }

  const openDocument = async (kind: EmployeeDocumentKind) => {
    if (!id) return
    try {
      const blob = await downloadEmployeeDocument(id, kind)
      const url = URL.createObjectURL(blob)
      window.open(url, '_blank')
      setTimeout(() => URL.revokeObjectURL(url), 15000)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось открыть документ'))
    }
  }

  const removeDocument = async (kind: EmployeeDocumentKind) => {
    if (!id) return
    if (!window.confirm(`Удалить документ «${EMPLOYEE_DOCUMENT_LABELS[kind]}»?`)) return
    setError(null)
    try {
      await deleteEmployeeDocument(id, kind)
      setCard(await fetchEmployee(id))
    } catch (err) {
      setError(errorMessage(err, 'Не удалось удалить документ'))
    }
  }

  const hasDocument = (kind: EmployeeDocumentKind): boolean => {
    if (!card) return false
    return kind === 'job_instruction'
      ? !!card.jobInstructionUrl
      : !!card.employmentContractUrl
  }

  const openStatusDialog = (status: EmployeeStatus) => {
    setStatusDialog(status)
    setReason('')
    setStatusError(null)
  }

  const confirmStatus = async () => {
    if (!id || !statusDialog) return
    setStatusSaving(true)
    setStatusError(null)
    try {
      await changeEmployeeStatus(id, statusDialog, reason.trim() || undefined)
      setStatusDialog(false)
      setTab(0)
      await load()
      if (statusDialog === 'dismissed') {
        // Уволен — остаёмся в карточке, статус обновляется.
      }
    } catch (err) {
      setStatusError(errorMessage(err, 'Не удалось сменить статус'))
    } finally {
      setStatusSaving(false)
    }
  }

  const loadCardNotes = useCallback(async () => {
    if (!id) return
    setCardNotesLoading(true)
    try {
      setCardNotes(await fetchNotes({ employeeId: id }))
    } catch {
      setCardNotes([])
    } finally {
      setCardNotesLoading(false)
    }
  }, [id])

  useEffect(() => {
    if (tab === 2 && id) void loadCardNotes()
  }, [tab, id, loadCardNotes])

  const submitCardNote = async (payload: NotePayload) => {
    if (editingCardNote) {
      await updateNote(editingCardNote.id, { ...payload, employeeId: id })
    } else {
      await createNote({ ...payload, employeeId: id })
    }
    setNotesDialog(false)
    await loadCardNotes()
  }

  const handleCardComplete = async (n: Note) => {
    setError(null)
    try {
      await completeNote(n.id)
      await loadCardNotes()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось отметить заметку выполненной'))
    }
  }

  const handleCardDelete = async (n: Note) => {
    if (!window.confirm('Удалить заметку?')) return
    setError(null)
    try {
      await deleteNote(n.id)
      await loadCardNotes()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось удалить заметку'))
    }
  }
  if (loading && !card) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
        <CircularProgress />
      </Box>
    )
  }

  if (!card) {
    return (
      <Box>
        <Breadcrumbs sx={{ mb: 2 }}>
          <Link
            component="button"
            underline="hover"
            color="inherit"
            onClick={() => navigate('/sketch/employees')}
          >
            Сотрудники
          </Link>
          <Typography color="text.primary">Карточка</Typography>
        </Breadcrumbs>
        <Alert severity={error ? 'error' : 'warning'}>{error ?? 'Сотрудник не найден'}</Alert>
      </Box>
    )
  }

  const err = (f: keyof FormState) => (touched ? errors[f] : undefined)

  return (
    <Box>
      <Breadcrumbs sx={{ mb: 2 }}>
        <Link
          component="button"
          underline="hover"
          color="inherit"
          onClick={() => navigate('/sketch/employees')}
        >
          Сотрудники
        </Link>
        <Typography color="text.primary">{card.fullName}</Typography>
      </Breadcrumbs>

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
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <Avatar
            src={card.photoUrl || undefined}
            sx={{ width: 64, height: 64, fontSize: '1.25rem', bgcolor: 'primary.main' }}
          >
            {initials(card.fullName)}
          </Avatar>
          <Box>
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
              <Typography variant="h5" sx={{ fontWeight: 700 }}>
                {card.fullName}
              </Typography>
              <Chip
                size="small"
                variant="outlined"
                label={EMPLOYEE_STATUS_LABELS[card.status]}
                color={statusColor(card.status)}
              />
            </Box>
            <Typography variant="body2" color="text.secondary">
              Табельный № {card.tabNumber} · {card.position} · {card.department} · с{' '}
              {formatDate(card.hireDate)}
            </Typography>
          </Box>
        </Box>
        <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap' }}>
          {canEdit && card.status === 'archived' && (             <Button variant="outlined" color="success" onClick={() => openStatusDialog('active')}>               Восстановить             </Button>           )}           {canEdit && card.status === 'active' && (             <Button variant="outlined" color="warning" onClick={() => openStatusDialog('archived')}>               Архивировать             </Button>           )}           {canEdit && card.status !== 'dismissed' && (             <Button variant="outlined" color="error" onClick={() => openStatusDialog('dismissed')}>               Уволить             </Button>           )}
          {canEdit && (
            <Button variant="contained" onClick={handleSave} disabled={saving || !dirty}>
              {saving ? 'Сохранение…' : 'Сохранить'}
            </Button>
          )}
        </Box>
      </Box>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <Tabs value={tab} onChange={(_, v) => setTab(v)} sx={{ borderBottom: 1, borderColor: 'divider', mb: 2 }}>
        <Tab label="Профиль" />
        <Tab label="Обучение" />
        <Tab label={`Заметки (${cardNotes.length})`} />
        <Tab label="История изменений" />
      </Tabs>

      {tab === 0 && form && (
        <>
          <Paper variant="outlined" sx={{ p: 3, mb: 2 }}>
            <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>
              Личные данные
            </Typography>
            <Grid container spacing={2}>
              <Grid size={{ xs: 12 }}>
                <TextField
                  fullWidth
                  required
                  size="small"
                  label="Фамилия, имя, отчество"
                  value={form.fullName}
                  disabled={!canEdit}
                  onChange={(e) => set('fullName', e.target.value)}
                  error={!!err('fullName')}
                  helperText={err('fullName')}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  fullWidth
                  required
                  size="small"
                  label="Табельный номер"
                  value={form.tabNumber}
                  disabled={!canEdit}
                  onChange={(e) => set('tabNumber', e.target.value)}
                  error={!!err('tabNumber')}
                  helperText={err('tabNumber') ?? 'Уникален в пределах предприятия'}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <Autocomplete
                  freeSolo
                  size="small"
                  options={positions}
                  getOptionLabel={(o) => (typeof o === 'string' ? o : o.name)}
                  value={form.position}
                  disabled={!canEdit}
                  onChange={(_, v) => set('position', v)}
                  onInputChange={(_, v, reason) => {
                    if (reason === 'input') set('position', v)
                  }}
                  renderInput={(params) => (
                    <TextField
                      {...params}
                      required
                      label="Должность"
                      error={!!err('position')}
                      helperText={err('position') ?? 'Новая должность добавится в справочник'}
                    />
                  )}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <FormControl fullWidth size="small" required disabled={!canEdit} error={!!err('departmentId')}>
                  <InputLabel>Подразделение</InputLabel>
                  <Select
                    value={form.departmentId}
                    label="Подразделение"
                    onChange={(e) => set('departmentId', e.target.value)}
                  >
                    {departments.map((d) => (
                      <MenuItem key={d.id} value={d.id}>
                        {'\u00A0'.repeat((d.depth - 1) * 3)}
                        {d.name}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>
                {err('departmentId') && (
                  <Typography variant="caption" color="error" sx={{ ml: 1.75 }}>
                    {err('departmentId')}
                  </Typography>
                )}
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  fullWidth
                  required
                  size="small"
                  type="date"
                  label="Дата приёма"
                  slotProps={{ inputLabel: { shrink: true } }}
                  value={form.hireDate}
                  disabled={!canEdit}
                  onChange={(e) => set('hireDate', e.target.value)}
                  error={!!err('hireDate')}
                  helperText={err('hireDate')}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  fullWidth
                  required
                  size="small"
                  label="Контактный телефон"
                  placeholder="+7 900 123-45-67"
                  value={form.phone}
                  disabled={!canEdit}
                  onChange={(e) => set('phone', e.target.value)}
                  error={!!err('phone')}
                  helperText={err('phone')}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  fullWidth
                  size="small"
                  type="email"
                  label="Email"
                  placeholder="name@company.ru"
                  value={form.email}
                  disabled={!canEdit}
                  onChange={(e) => set('email', e.target.value)}
                  error={!!err('email')}
                  helperText={err('email') ?? (form.email ? 'Уникален в пределах предприятия' : 'Необязательно')}
                />
              </Grid>
            </Grid>
          </Paper>

          <Paper variant="outlined" sx={{ p: 3 }}>
            <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 0.5 }}>
              Документы
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
              Должностная инструкция и скан трудового договора. Форматы: PDF, JPG, PNG до{' '}
              {EMPLOYEE_DOCUMENT_MAX_MB} МБ.
            </Typography>
            <Grid container spacing={2}>
              {DOC_KINDS.map((kind) => (
                <Grid key={kind} size={{ xs: 12, md: 6 }}>
                  <Box
                    sx={{
                      p: 1.25,
                      border: 1,
                      borderColor: 'divider',
                      borderRadius: 1,
                      display: 'flex',
                      alignItems: 'center',
                      gap: 1.5,
                    }}
                  >
                    <Box
                      sx={{
                        width: 32,
                        height: 32,
                        borderRadius: 1,
                        bgcolor: 'primary.main',
                        color: '#fff',
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        fontSize: '0.65rem',
                        fontWeight: 700,
                        flexShrink: 0,
                      }}
                    >
                      ФАЙЛ
                    </Box>
                    <Box sx={{ flex: 1, minWidth: 0 }}>
                      <Typography variant="body2" sx={{ fontWeight: 600 }}>
                        {EMPLOYEE_DOCUMENT_LABELS[kind]}
                      </Typography>
                      <Typography variant="caption" color="text.secondary">
                        {hasDocument(kind) ? 'Прикреплён · до 10 МБ' : 'Не прикреплён'}
                      </Typography>
                    </Box>
                    {canEdit && (
                      <Box sx={{ display: 'flex', gap: 0.5, flexShrink: 0 }}>
                        {hasDocument(kind) ? (
                          <>
                            <Button size="small" onClick={() => openDocument(kind)}>
                              Открыть
                            </Button>
                            <Button
                              size="small"
                              color="error"
                              disabled={uploadingKind === kind}
                              onClick={() => removeDocument(kind)}
                            >
                              Удалить
                            </Button>
                          </>
                        ) : (
                          <Button
                            size="small"
                            disabled={uploadingKind === kind}
                            onClick={() => pickDocument(kind)}
                          >
                            Загрузить
                          </Button>
                        )}
                      </Box>
                    )}
                    {!canEdit && hasDocument(kind) && (
                      <Button size="small" onClick={() => openDocument(kind)}>
                        Открыть
                      </Button>
                    )}
                  </Box>
                </Grid>
              ))}
            </Grid>
            {canEdit && uploadingKind && (
              <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
                Загрузка «{EMPLOYEE_DOCUMENT_LABELS[uploadingKind]}»…
              </Typography>
            )}
            {canEdit && (
              <Typography
                variant="body2"
                color="text.secondary"
                sx={{ mt: 1, border: '1.5px dashed', borderColor: 'divider', borderRadius: 1, p: 2, textAlign: 'center' }}
              >
                Кнопки «Загрузить» закрепляют файл. Файл прикрепится после выбора на компьютере (PDF,
                JPG, PNG до {EMPLOYEE_DOCUMENT_MAX_MB} МБ).
              </Typography>
            )}
            <input
              ref={fileInputRef}
              type="file"
              hidden
              accept={EMPLOYEE_DOCUMENT_ACCEPT}
              onChange={handlePickFile}
            />
          </Paper>
        </>
      )}

      {tab === 1 && (
        <Paper variant="outlined" sx={{ p: 3 }}>
          <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 1 }}>
            Обучение
          </Typography>
          <Typography variant="body2" color="text.secondary">
            Сводка по инструктажам и тестам сотрудника строится на данных реестра тестирований
            (п. 4.2.8) и доступна после реализации модуля «Обучение». Здесь появится таблица
            пройденных тестов, даты прохождения и баллы.
          </Typography>
        </Paper>
      )}

      {tab === 2 && (
        <Paper variant="outlined" sx={{ p: 3 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Typography variant="subtitle1" sx={{ fontWeight: 600 }}>
              Заметки кадровика
            </Typography>
            {canEdit && (
              <Button
                size="small"
                startIcon={<AddIcon />}
                onClick={() => {
                  setEditingCardNote(null)
                  setNotesDialog(true)
                }}
              >
                Новая заметка
              </Button>
            )}
          </Box>
          {error && (
            <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
              {error}
            </Alert>
          )}
          <NoteList
            notes={cardNotes}
            currentUserId={user?.id}
            loading={cardNotesLoading}
            emptyText="Заметок, привязанных к этому сотруднику, пока нет."
            onComplete={handleCardComplete}
            onEdit={(n) => {
              setEditingCardNote(n)
              setNotesDialog(true)
            }}
            onDelete={handleCardDelete}
          />
          <NoteFormDialog
            open={notesDialog}
            note={editingCardNote ?? null}
            employees={[{ id: card.id, name: card.fullName }]}
            departments={departments}
            onClose={() => setNotesDialog(false)}
            onSubmit={submitCardNote}
          />
        </Paper>
      )}
      {tab === 3 && (
        <Paper variant="outlined" sx={{ p: 3 }}>
          <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 2 }}>
            История изменений статуса
          </Typography>
          {history.length === 0 ? (
            <Typography variant="body2" color="text.secondary">
              Изменений статуса пока не было.
            </Typography>
          ) : (
            <Table size="small">
              <TableHead>
                <TableRow>
                  <TableCell>Дата</TableCell>
                  <TableCell>Было</TableCell>
                  <TableCell>Стало</TableCell>
                  <TableCell>Причина</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {history.map((h) => (
                  <TableRow key={h.id}>
                    <TableCell>{formatDateTime(h.changedAt)}</TableCell>
                    <TableCell>{EMPLOYEE_STATUS_LABELS[h.oldStatus]}</TableCell>
                    <TableCell>{EMPLOYEE_STATUS_LABELS[h.newStatus]}</TableCell>
                    <TableCell>{h.reason || '—'}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </Paper>
      )}

      {/* Диалог архивации / увольнения */}
      <Dialog open={!!statusDialog} onClose={() => setStatusDialog(false)} fullWidth maxWidth="sm">
        <DialogTitle>           {statusDialog === 'archived' && 'Архивировать сотрудника'}           {statusDialog === 'active' && 'Восстановить сотрудника'}           {statusDialog === 'dismissed' && 'Уволить сотрудника'}         </DialogTitle>         <DialogContent>           {statusDialog === 'active' ? (             <DialogContentText sx={{ mb: 2 }}>               Сотрудник вернётся в статус «Активен»: доступ к материалам возобновится, история               сохранений и статусов сохранится.             </DialogContentText>           ) : statusDialog === 'dismissed' ? (             <DialogContentText sx={{ mb: 2 }}>               Увольнение необратимо: доступ к материалам закрывается, карточка переходит в статус               «Уволен». История трудоустройства сохраняется.             </DialogContentText>           ) : (             <DialogContentText sx={{ mb: 2 }}>               Сотрудник перейдёт в статус «В архиве»: доступ к материалам будет приостановлен               (обратимо). Чтобы восстановить, используйте кнопку «Восстановить».             </DialogContentText>           )}
          <TextField
            fullWidth
            size="small"
            label="Причина (необязательно)"
            multiline
            minRows={2}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
          {statusError && (
            <Alert severity="error" sx={{ mt: 2 }}>
              {statusError}
            </Alert>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setStatusDialog(false)} disabled={statusSaving}>
            Отмена
          </Button>
          <Button
            variant="contained"
            color={statusDialog === 'dismissed' ? 'error' : statusDialog === 'active' ? 'success' : 'warning'}
            onClick={confirmStatus}
            disabled={statusSaving}
          >
            {statusSaving ? 'Сохранение…' : statusDialog === 'active' ? 'Восстановить' : statusDialog === 'dismissed' ? 'Уволить' : 'Архивировать'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}

export default EmployeeCardPage
