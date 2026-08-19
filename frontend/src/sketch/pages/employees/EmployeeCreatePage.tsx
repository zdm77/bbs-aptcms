import { useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Alert,
  Autocomplete,
  Box,
  Breadcrumbs,
  Button,
  CircularProgress,
  FormControl,
  Grid,
  IconButton,
  InputLabel,
  Link,
  MenuItem,
  Paper,
  Select,
  TextField,
  Typography,
} from '@mui/material'
import CloseRounded from '@mui/icons-material/CloseRounded'
import { errorMessage } from '@/sketch/services/enterprise'
import { formatFileSize } from '@/sketch/services/structure'
import {
  createEmployee,
  fetchHrDepartments,
  fetchPositions,
  uploadEmployeeDocument,
} from '@/sketch/services/hr'
import {
  EMPLOYEE_DOCUMENT_ACCEPT,
  EMPLOYEE_DOCUMENT_MAX_MB,
  type DepartmentOption,
  type EmployeeDocumentKind,
  type PositionOption,
} from './types'

interface FormState {
  fullName: string
  tabNumber: string
  position: PositionOption | string | null
  departmentId: string
  hireDate: string
  phone: string
  email: string
}

const EMPTY: FormState = {
  fullName: '',
  tabNumber: '',
  position: null,
  departmentId: '',
  hireDate: '',
  phone: '',
  email: '',
}

type Errors = Partial<Record<keyof FormState, string>>

interface DocumentsState {
  job_instruction: File | null
  employment_contract: File | null
}

const NO_DOCUMENTS: DocumentsState = {
  job_instruction: null,
  employment_contract: null,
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

interface DocumentPickerProps {
  label: string
  kind: EmployeeDocumentKind
  file: File | null
  disabled: boolean
  onSelect: (kind: EmployeeDocumentKind, file: File) => void
  onClear: (kind: EmployeeDocumentKind) => void
}

/** Зона прикрепления одного документа сотрудника (макет Б.7, п. 4.2.3). */
function DocumentPicker({ label, kind, file, disabled, onSelect, onClear }: DocumentPickerProps) {
  const inputRef = useRef<HTMLInputElement>(null)

  return (
    <Box>
      <Typography variant="subtitle2" sx={{ mb: 1 }}>
        {label}
      </Typography>

      {file ? (
        <Box
          sx={{
            display: 'flex',
            alignItems: 'center',
            gap: 1.5,
            p: 1.25,
            border: 1,
            borderColor: 'divider',
            borderRadius: 1,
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
            {file.name.split('.').pop()?.toUpperCase() ?? 'FILE'}
          </Box>
          <Box sx={{ flex: 1, minWidth: 0 }}>
            <Typography variant="body2" sx={{ fontWeight: 600, wordBreak: 'break-word' }}>
              {file.name}
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {formatFileSize(file.size)}
            </Typography>
          </Box>
          <IconButton
            size="small"
            color="error"
            disabled={disabled}
            aria-label="Убрать файл"
            onClick={() => onClear(kind)}
          >
            <CloseRounded fontSize="small" />
          </IconButton>
        </Box>
      ) : (
        <Box
          role="button"
          onClick={disabled ? undefined : () => inputRef.current?.click()}
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault()
            if (disabled) return
            const f = e.dataTransfer.files?.[0]
            if (f) onSelect(kind, f)
          }}
          sx={{
            p: 2.5,
            border: '1.5px dashed',
            borderColor: 'primary.light',
            borderRadius: 1,
            textAlign: 'center',
            bgcolor: 'action.hover',
            cursor: disabled ? 'default' : 'pointer',
          }}
        >
          <Typography variant="body2" color="text.secondary">
            📎 Перетащите файл сюда или{' '}
            <Box component="span" sx={{ color: 'primary.main', fontWeight: 700 }}>
              выберите на компьютере
            </Box>{' '}
            — PDF, JPG, PNG до {EMPLOYEE_DOCUMENT_MAX_MB} МБ
          </Typography>
        </Box>
      )}

      <input
        ref={inputRef}
        type="file"
        hidden
        accept={EMPLOYEE_DOCUMENT_ACCEPT}
        onChange={(e) => {
          const f = e.target.files?.[0]
          if (f) onSelect(kind, f)
          e.target.value = ''
        }}
      />
    </Box>
  )
}

function EmployeeCreatePage() {
  const navigate = useNavigate()

  const [form, setForm] = useState<FormState>(EMPTY)
  const [errors, setErrors] = useState<Errors>({})
  const [touched, setTouched] = useState(false)
  const [documents, setDocuments] = useState<DocumentsState>(NO_DOCUMENTS)
  const [departments, setDepartments] = useState<DepartmentOption[]>([])
  const [positions, setPositions] = useState<PositionOption[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [d, p] = await Promise.all([fetchHrDepartments(), fetchPositions()])
      setDepartments(d)
      setPositions(p)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить справочники'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const set = <K extends keyof FormState>(field: K, value: FormState[K]) => {
    setForm((prev) => {
      const next = { ...prev, [field]: value }
      if (touched) setErrors(validate(next))
      return next
    })
  }

  const handleSelectDocument = (kind: EmployeeDocumentKind, file: File) => {
    if (file.size > EMPLOYEE_DOCUMENT_MAX_MB * 1024 * 1024) {
      setError(`Файл «${file.name}» больше ${EMPLOYEE_DOCUMENT_MAX_MB} МБ`)
      return
    }
    setDocuments((prev) => ({ ...prev, [kind]: file }))
  }

  const handleClearDocument = (kind: EmployeeDocumentKind) => {
    setDocuments((prev) => ({ ...prev, [kind]: null }))
  }

  const handleSubmit = async () => {
    setTouched(true)
    const found = validate(form)
    setErrors(found)
    if (Object.keys(found).length > 0) return

    setSaving(true)
    setError(null)
    try {
      const position = form.position
      const card = await createEmployee({
        fullName: form.fullName.trim(),
        tabNumber: form.tabNumber.trim(),
        positionId: typeof position === 'object' && position ? position.id : undefined,
        positionName: typeof position === 'string' ? position.trim() : undefined,
        departmentId: form.departmentId,
        hireDate: form.hireDate,
        phone: form.phone.trim(),
        email: form.email.trim() || undefined,
      })

      // Прикрепляем выбранные документы (должностная инструкция / трудовой договор).
      const jobs: Promise<unknown>[] = []
      if (documents.job_instruction) {
        jobs.push(uploadEmployeeDocument(card.id, 'job_instruction', documents.job_instruction))
      }
      if (documents.employment_contract) {
        jobs.push(
          uploadEmployeeDocument(card.id, 'employment_contract', documents.employment_contract),
        )
      }
      if (jobs.length > 0) await Promise.all(jobs)

      // После сохранения переходим в полную карточку нового сотрудника (макет Б.8).
      navigate(`/sketch/employees/${card.id}`)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось создать карточку сотрудника'))
    } finally {
      setSaving(false)
    }
  }

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
        <CircularProgress />
      </Box>
    )
  }

  const err = (f: keyof FormState) => (touched ? errors[f] : undefined)

  return (
    <Box sx={{ maxWidth: 900 }}>
      <Breadcrumbs sx={{ mb: 2 }}>
        <Link
          component="button"
          underline="hover"
          color="inherit"
          onClick={() => navigate('/sketch/employees')}
        >
          Сотрудники
        </Link>
        <Typography color="text.primary">Новый сотрудник</Typography>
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
        <Box>
          <Typography variant="h4" sx={{ fontWeight: 700 }}>
            Новый сотрудник
          </Typography>
          <Typography variant="body2" color="text.secondary">
            Заполните обязательные поля, чтобы создать карточку
          </Typography>
        </Box>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button onClick={() => navigate('/sketch/employees')} disabled={saving}>
            Отменить
          </Button>
          <Button
            variant="contained"
            onClick={handleSubmit}
            disabled={saving}
            startIcon={saving ? <CircularProgress size={20} color="inherit" /> : null}
          >
            Создать сотрудника
          </Button>
        </Box>
      </Box>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }}>
          {error}
        </Alert>
      )}

      <Paper variant="outlined" sx={{ p: 3 }}>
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
              placeholder="Например: Иванов Иван Иванович"
              value={form.fullName}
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
              placeholder="Например: 001473"
              value={form.tabNumber}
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
              onChange={(_, v) => set('position', v)}
              onInputChange={(_, v, reason) => {
                if (reason === 'input') set('position', v)
              }}
              renderInput={(params) => (
                <TextField
                  {...params}
                  required
                  label="Должность"
                  placeholder="Выберите или введите должность"
                  error={!!err('position')}
                  helperText={err('position') ?? 'Новая должность добавится в справочник'}
                />
              )}
            />
          </Grid>

          <Grid size={{ xs: 12 }}>
            <FormControl fullWidth size="small" required error={!!err('departmentId')}>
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
              value={form.hireDate}
              onChange={(e) => set('hireDate', e.target.value)}
              slotProps={{ inputLabel: { shrink: true } }}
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
              onChange={(e) => set('phone', e.target.value)}
              error={!!err('phone')}
              helperText={err('phone') ?? 'Уникален в пределах предприятия'}
            />
          </Grid>

          <Grid size={{ xs: 12 }}>
            <TextField
              fullWidth
              size="small"
              type="email"
              label="Email"
              placeholder="name@company.ru"
              value={form.email}
              onChange={(e) => set('email', e.target.value)}
              error={!!err('email')}
              helperText={err('email') ?? (form.email ? 'Уникален в пределах предприятия' : 'Необязательно')}
            />
          </Grid>
        </Grid>
      </Paper>

      <Paper variant="outlined" sx={{ p: 3, mt: 2 }}>
        <Typography variant="subtitle1" sx={{ fontWeight: 600, mb: 0.5 }}>
          Документы (необязательно)
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          Должностная инструкция и скан трудового договора прикрепляются сразу или позже в карточке
          сотрудника. Форматы: PDF, JPG, PNG до {EMPLOYEE_DOCUMENT_MAX_MB} МБ.
        </Typography>
        <Grid container spacing={2}>
          <Grid size={{ xs: 12, md: 6 }}>
            <DocumentPicker
              label="Должностная инструкция"
              kind="job_instruction"
              file={documents.job_instruction}
              disabled={saving}
              onSelect={handleSelectDocument}
              onClear={handleClearDocument}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 6 }}>
            <DocumentPicker
              label="Трудовой договор (скан)"
              kind="employment_contract"
              file={documents.employment_contract}
              disabled={saving}
              onSelect={handleSelectDocument}
              onClear={handleClearDocument}
            />
          </Grid>
        </Grid>
      </Paper>

      <Alert severity="info" sx={{ mt: 2 }}>
        После создания карточка появляется в реестре и в дереве оргструктуры выбранного
        подразделения. Доступ к PWA и назначение первых материалов настраиваются отдельно.
      </Alert>
    </Box>
  )
}

export default EmployeeCreatePage
