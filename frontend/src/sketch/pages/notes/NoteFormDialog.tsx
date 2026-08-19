import { useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Autocomplete,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  Grid,
  InputLabel,
  MenuItem,
  Select,
  Switch,
  TextField,
  Typography,
} from '@mui/material'
import { NOTE_MAX_TEXT_LEN, type Note, type NotePayload } from './types'

/** Разбивает ISO-дату(время) на локальные компоненты 'YYYY-MM-DD' и 'HH:MM'. */
function toParts(iso?: string | null): { date: string; time: string } {
  if (!iso) return { date: '', time: '' }
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return { date: '', time: '' }
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  const h = String(d.getHours()).padStart(2, '0')
  const min = String(d.getMinutes()).padStart(2, '0')
  return { date: `${y}-${m}-${day}`, time: `${h}:${min}` }
}

/** Собирает локальную дату+время в ISO (RFC3339, UTC). */
function toIso(date: string, time: string): string | null {
  if (!date || !time) return null
  const d = new Date(`${date}T${time}`)
  return Number.isNaN(d.getTime()) ? null : d.toISOString()
}

function fmtDateTime(iso?: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return `${d.toLocaleDateString('ru-RU')} ${d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })}`
}

export interface EmployeeOption {
  id: string
  name: string
}

export interface NoteFormDialogProps {
  open: boolean
  /** null = создание, иначе редактирование. */
  note?: Note | null
  employees: EmployeeOption[]
  departments: { id: string; name: string; depth: number }[]
  onClose: () => void
  onSubmit: (payload: NotePayload) => Promise<void>
  /** Передаётся при редактировании — «Удалить заметку» в подвале. */
  onDelete?: (note: Note) => void
}

function NoteFormDialog({ open, note, employees, departments, onClose, onSubmit, onDelete }: NoteFormDialogProps) {
  const editing = Boolean(note)
  const [text, setText] = useState('')
  const [employeeId, setEmployeeId] = useState<string | null>(null)
  const [departmentId, setDepartmentId] = useState('')
  const [remindEnabled, setRemindEnabled] = useState(false)
  const [remindDate, setRemindDate] = useState('')
  const [remindTime, setRemindTime] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    setError(null)
    setText(note?.text ?? '')
    setEmployeeId(note?.employeeId ?? null)
    setDepartmentId(note?.departmentId ?? '')
    const hasReminder = Boolean(note?.remindAt)
    setRemindEnabled(hasReminder)
    const parts = toParts(note?.remindAt)
    setRemindDate(parts.date)
    setRemindTime(parts.time)
  }, [open, note])

  const selectedEmployee = useMemo(
    () => employees.find((e) => e.id === employeeId) ?? null,
    [employees, employeeId],
  )

  const canSubmit = useMemo(
    () => text.trim().length > 0 && text.trim().length <= NOTE_MAX_TEXT_LEN,
    [text],
  )

  const handleSave = async () => {
    if (!canSubmit || saving) return
    setSaving(true)
    setError(null)
    const payload: NotePayload = {
      text: text.trim(),
      employeeId: employeeId ?? null,
      departmentId: departmentId || null,
      remindAt: remindEnabled ? toIso(remindDate, remindTime) : null,
    }
    try {
      await onSubmit(payload)
    } catch (err: any) {
      setError(err?.message ?? 'Не удалось сохранить заметку')
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle sx={{ paddingBottom: 1 }}>
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
          <Typography variant="h6">{editing ? 'Редактирование заметки' : 'Новая заметка'}</Typography>
          <Typography variant="caption" color="text.secondary">
            {editing && note ? `Создано ${fmtDateTime(note.createdAt)} · ${note.authorName || 'кадровик'}` : 'Персональный инструмент кадровой службы — заметки видны только кадровикам'}
          </Typography>
        </Box>
      </DialogTitle>

      <DialogContent>
        {error && (
          <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
            {error}
          </Alert>
        )}

        <TextField
          fullWidth
          required
          label="Текст заметки"
          multiline
          minRows={3}
          value={text}
          onChange={(e) => setText(e.target.value)}
          helperText={`${text.length} / ${NOTE_MAX_TEXT_LEN}`}
          slotProps={{ htmlInput: { maxLength: NOTE_MAX_TEXT_LEN } }}
          sx={{ mb: 2 }}
        />

        {/* Привязки — две колонки (макет В.2) */}
        <Grid container spacing={2} sx={{ mb: 2 }}>
          <Grid size={{ xs: 12, md: 6 }}>
            <Autocomplete
              size="small"
              options={employees}
              getOptionLabel={(o) => o.name}
              value={selectedEmployee}
              onChange={(_, v) => setEmployeeId(v?.id ?? null)}
              renderInput={(params) => (
                <TextField {...params} label="Сотрудник" placeholder="Не выбран" />
              )}
            />
          </Grid>
          <Grid size={{ xs: 12, md: 6 }}>
            <FormControl fullWidth size="small">
              <InputLabel>Подразделение</InputLabel>
              <Select value={departmentId} label="Подразделение" onChange={(e) => setDepartmentId(e.target.value)}>
                <MenuItem value="">Не выбрано</MenuItem>
                {departments.map((d) => (
                  <MenuItem key={d.id} value={d.id}>
                    {'\u00A0'.repeat((d.depth - 1) * 3)}
                    {d.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Grid>
        </Grid>

        {/* Напоминание — переключатель + Дата/Время в две колонки (макет В.2) */}
        <Box sx={{ border: '1px dashed', borderColor: 'divider', borderRadius: 1, p: 2 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', mb: remindEnabled ? 1.5 : 0 }}>
            <Typography variant="body2">Напоминание</Typography>
            <Switch checked={remindEnabled} onChange={(e) => setRemindEnabled(e.target.checked)} />
          </Box>
          {remindEnabled && (
            <Grid container spacing={2}>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  fullWidth
                  size="small"
                  type="date"
                  label="Дата"
                  value={remindDate}
                  onChange={(e) => setRemindDate(e.target.value)}
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
              <Grid size={{ xs: 12, sm: 6 }}>
                <TextField
                  fullWidth
                  size="small"
                  type="time"
                  label="Время"
                  value={remindTime}
                  onChange={(e) => setRemindTime(e.target.value)}
                  slotProps={{ inputLabel: { shrink: true } }}
                />
              </Grid>
            </Grid>
          )}
          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 1 }}>
            При наступлении даты и времени — уведомление в интерфейсе кадровика.
          </Typography>
        </Box>
      </DialogContent>

      <DialogActions sx={{ justifyContent: 'space-between', px: 3, pb: 2 }}>
        {editing && onDelete && note ? (
          <Button color="error" disabled={saving} onClick={() => onDelete(note)}>
            Удалить заметку
          </Button>
        ) : (
          <Box />
        )}
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button onClick={onClose} disabled={saving}>
            Отмена
          </Button>
          <Button variant="contained" onClick={handleSave} disabled={!canSubmit || saving}>
            {saving ? 'Сохранение…' : 'Сохранить'}
          </Button>
        </Box>
      </DialogActions>
    </Dialog>
  )
}

export default NoteFormDialog
