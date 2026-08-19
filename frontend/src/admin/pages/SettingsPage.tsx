import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  FormControlLabel,
  Link,
  MenuItem,
  Paper,
  Switch,
  Tab,
  Tabs,
  TextField,
  Typography,
} from '@mui/material'
import { useAdminAuth } from '../context/AdminAuthContext'
import {
  adminError,
  clearSetting,
  fetchSettings,
  saveSettings,
  type SettingItem,
} from '../services/platform'
import ServerSettingsPanel from './ServerSettingsPanel'
import BillingSettingsPanel from './BillingSettingsPanel'

const CATEGORIES = [
  { key: 'keys', label: 'Ключи' },
  { key: 'storage', label: 'Хранилище' },
  { key: 'billing', label: 'Биллинг' },
  { key: 'server', label: 'Сервер' },
]

function SettingsPage() {
  const { operator } = useAdminAuth()
  const canEdit = operator?.role !== 'readonly'
  const canClear = operator?.role === 'superadmin'

  const [tab, setTab] = useState(0)
  const [items, setItems] = useState<SettingItem[]>([])
  const [draft, setDraft] = useState<Record<string, string>>({})
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)

  const category = CATEGORIES[tab]?.key ?? 'keys'

  const load = useCallback(async () => {
    // Вкладки «Сервер» и «Биллинг» рендерят отдельные панели со своей загрузкой.
    if (category === 'server' || category === 'billing') {
      return
    }
    setLoading(true)
    setError(null)
    try {
      const data = await fetchSettings(category)
      setItems(data)
      // Секретные поля начинаются пустыми: значение с сервера не приходит.
      const initial: Record<string, string> = {}
      for (const i of data) initial[i.key] = i.isSecret ? '' : i.value
      setDraft(initial)
    } catch (err) {
      setError(adminError(err, 'Не удалось загрузить настройки'))
    } finally {
      setLoading(false)
    }
  }, [category])

  useEffect(() => {
    void load()
  }, [load])

  const dirty = useMemo(
    () =>
      items.some((i) =>
        i.isSecret ? (draft[i.key] ?? '') !== '' : (draft[i.key] ?? '') !== i.value,
      ),
    [items, draft],
  )

  const handleSave = async () => {
    setSaving(true)
    setError(null)
    try {
      const updated = await saveSettings(category, draft)
      setItems(updated)
      const reset: Record<string, string> = {}
      for (const i of updated) reset[i.key] = i.isSecret ? '' : i.value
      setDraft(reset)
      setNotice('Настройки сохранены')
    } catch (err) {
      setError(adminError(err, 'Не удалось сохранить настройки'))
    } finally {
      setSaving(false)
    }
  }

  const handleClear = async (key: string) => {
    setSaving(true)
    try {
      await clearSetting(key)
      setNotice('Значение удалено')
      await load()
    } catch (err) {
      setError(adminError(err, 'Не удалось удалить значение'))
    } finally {
      setSaving(false)
    }
  }

  const isServer = category === 'server'

  if (loading && !isServer && category !== 'billing') {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box>
      {error && !isServer && category !== 'billing' && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
      {notice && !isServer && category !== 'billing' && (
        <Alert severity="success" sx={{ mb: 2 }} onClose={() => setNotice(null)}>
          {notice}
        </Alert>
      )}

      <Paper variant="outlined" sx={{ mb: 2 }}>
        <Tabs value={tab} onChange={(_, v) => setTab(v)} sx={{ borderBottom: 1, borderColor: 'divider' }}>
          {CATEGORIES.map((c) => (
            <Tab key={c.key} label={c.label} />
          ))}
        </Tabs>
      </Paper>

      {isServer ? (
        <ServerSettingsPanel />
      ) : category === 'billing' ? (
        <BillingSettingsPanel />
      ) : (
      <Paper variant="outlined" sx={{ p: 3, maxWidth: 760 }}>
          {category === 'keys' && (
            <Alert severity="info" sx={{ mb: 3 }}>
              Ключ сервиса{' '}
              <Link href="https://dadata.ru/api/find-party/" target="_blank" rel="noreferrer">
                dadata.ru
              </Link>{' '}
              используется для проверки организации по ИНН и банка по БИК. Регистрация
              бесплатна, суточный лимит — 10 000 обращений. Ключ хранится только на сервере
              и наружу не отдаётся: в этой форме показываются лишь последние символы.
            </Alert>
          )}

        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
          {items.map((item) => (
            <Box key={item.key}>
              {item.valueType === 'bool' ? (
                <FormControlLabel
                  control={
                    <Switch
                      checked={(draft[item.key] ?? 'false') === 'true'}
                      onChange={(e) =>
                        setDraft({ ...draft, [item.key]: e.target.checked ? 'true' : 'false' })
                      }
                      disabled={!canEdit || (item.key.startsWith('storage.') && operator?.role !== 'superadmin')}
                    />
                  }
                  label={item.label}
                />
              ) : item.valueType === 'select' ? (
                <TextField
                  select
                  fullWidth
                  size="small"
                  label={item.label}
                  value={draft[item.key] ?? ''}
                  onChange={(e) => setDraft({ ...draft, [item.key]: e.target.value })}
                  disabled={!canEdit || (item.key.startsWith('storage.') && operator?.role !== 'superadmin')}
                >
                  {(item.options ?? []).map((opt) => (
                    <MenuItem key={opt} value={opt}>
                      {opt}
                    </MenuItem>
                  ))}
                </TextField>
              ) : (
                <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 1 }}>
                  <TextField
                    fullWidth
                    size="small"
                    type={item.valueType === 'int' ? 'number' : 'text'}
                    label={item.label}
                    value={draft[item.key] ?? ''}
                    onChange={(e) => setDraft({ ...draft, [item.key]: e.target.value })}
                    disabled={!canEdit || (item.key.startsWith('storage.') && operator?.role !== 'superadmin')}
                    placeholder={
                      item.isSecret
                        ? item.isSet
                          ? `Сохранён ${item.hint ?? ''} — введите новый, чтобы заменить`
                          : 'Не задан'
                        : undefined
                    }
                  />
                  {item.isSecret && item.isSet && (
                    <Chip label="задан" size="small" color="success" variant="outlined" sx={{ mt: 0.75 }} />
                  )}
                  {item.isSecret && item.isSet && canClear && (
                    <Button size="small" color="error" sx={{ mt: 0.25 }} onClick={() => handleClear(item.key)}>
                      Удалить
                    </Button>
                  )}
                </Box>
              )}

              {item.description && (
                <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>
                  {item.description}
                </Typography>
              )}
            </Box>
          ))}
        </Box>

        {canEdit && (
          <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 2, mt: 4 }}>
            <Button onClick={load} disabled={saving || !dirty}>
              Отменить
            </Button>
            <Button variant="contained" onClick={handleSave} disabled={saving || !dirty}>
              Сохранить
            </Button>
          </Box>
        )}
      </Paper>
      )}
    </Box>
  )
}

export default SettingsPage
