import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  CircularProgress,
  FormControl,
  Grid,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Typography,
} from '@mui/material'
import { errorMessage, fetchSettings, saveSettings } from '@/sketch/services/enterprise'
import type { EnterpriseSettings } from '../types'

/** Часовые пояса РФ (IANA). Значение хранится в enterprise.enterprises.timezone. */
const TIMEZONES = [
  { value: 'Europe/Kaliningrad', label: '(UTC+2) Калининград' },
  { value: 'Europe/Moscow', label: '(UTC+3) Москва, Санкт-Петербург' },
  { value: 'Europe/Samara', label: '(UTC+4) Самара, Ижевск' },
  { value: 'Asia/Yekaterinburg', label: '(UTC+5) Екатеринбург, Пермь' },
  { value: 'Asia/Omsk', label: '(UTC+6) Омск' },
  { value: 'Asia/Krasnoyarsk', label: '(UTC+7) Красноярск, Новокузнецк' },
  { value: 'Asia/Irkutsk', label: '(UTC+8) Иркутск' },
  { value: 'Asia/Yakutsk', label: '(UTC+9) Якутск, Чита' },
  { value: 'Asia/Vladivostok', label: '(UTC+10) Владивосток' },
  { value: 'Asia/Magadan', label: '(UTC+11) Магадан, Сахалин' },
  { value: 'Asia/Kamchatka', label: '(UTC+12) Петропавловск-Камчатский' },
]

interface Props {
  readOnly?: boolean
}

function ProfileSettingsTab({ readOnly = false }: Props) {
  const [loading, setLoading] = useState(true)
  const [saved, setSaved] = useState<EnterpriseSettings | null>(null)
  const [timezone, setTimezone] = useState('Europe/Moscow')
  const [language, setLanguage] = useState('ru')
  const [isSaving, setIsSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const s = await fetchSettings()
      setSaved(s)
      setTimezone(s.timezone)
      setLanguage(s.language)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить настройки'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const isDirty = useMemo(
    () => !!saved && (saved.timezone !== timezone || saved.language !== language),
    [saved, timezone, language],
  )

  // Часовой пояс может отсутствовать в списке (например, задан вручную в БД).
  const tzOptions = useMemo(() => {
    if (TIMEZONES.some((t) => t.value === timezone)) return TIMEZONES
    return [{ value: timezone, label: timezone }, ...TIMEZONES]
  }, [timezone])

  const handleSave = async () => {
    setIsSaving(true)
    setError(null)
    try {
      const s = await saveSettings({ timezone, language })
      setSaved(s)
      setSuccess(true)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось сохранить настройки'))
    } finally {
      setIsSaving(false)
    }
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
      {error && <Alert severity="error">{error}</Alert>}
      {success && <Alert severity="success">Настройки сохранены</Alert>}

      <Paper variant="outlined" sx={{ p: 3 }}>
        <Typography variant="h6" gutterBottom>
          Региональные настройки
        </Typography>

        <Grid container spacing={3} sx={{ mt: 0.5 }}>
          <Grid size={{ xs: 12, md: 6 }}>
            <FormControl fullWidth size="small" disabled={readOnly}>
              <InputLabel>Часовой пояс</InputLabel>
              <Select
                value={timezone}
                label="Часовой пояс"
                onChange={(e) => {
                  setTimezone(e.target.value)
                  setSuccess(false)
                }}
              >
                {tzOptions.map((t) => (
                  <MenuItem key={t.value} value={t.value}>
                    {t.label}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
            <Typography variant="caption" color="text.secondary">
              Применяется к дедлайнам, расписанию рассылок и меткам времени в реестрах
            </Typography>
          </Grid>

          <Grid size={{ xs: 12, md: 6 }}>
            <FormControl fullWidth size="small" disabled={readOnly}>
              <InputLabel>Язык интерфейса</InputLabel>
              <Select
                value={language}
                label="Язык интерфейса"
                onChange={(e) => {
                  setLanguage(e.target.value)
                  setSuccess(false)
                }}
              >
                <MenuItem value="ru">Русский</MenuItem>
                <MenuItem value="en">English</MenuItem>
              </Select>
            </FormControl>
            <Typography variant="caption" color="text.secondary">
              Применяется ко всем пользователям предприятия (п. 4.3)
            </Typography>
          </Grid>
        </Grid>
      </Paper>

      <Paper variant="outlined" sx={{ p: 3, bgcolor: 'action.hover' }}>
        <Typography variant="subtitle1" gutterBottom>
          В разработке
        </Typography>
        <Typography variant="body2" color="text.secondary">
          Загрузка логотипа и шаблоны уведомлений (п. 4.2.1, 4.2.9) появятся после
          подключения файлового хранилища и модуля уведомлений — сейчас в системе нет
          ни того, ни другого.
        </Typography>
      </Paper>

      {!readOnly && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 2 }}>
          <Button
            onClick={() => {
              if (saved) {
                setTimezone(saved.timezone)
                setLanguage(saved.language)
              }
              setSuccess(false)
            }}
            disabled={!isDirty || isSaving}
          >
            Отменить
          </Button>
          <Button
            variant="contained"
            onClick={handleSave}
            disabled={isSaving || !isDirty}
            startIcon={isSaving ? <CircularProgress size={20} color="inherit" /> : null}
          >
            Сохранить изменения
          </Button>
        </Box>
      )}
    </Box>
  )
}

export default ProfileSettingsTab
