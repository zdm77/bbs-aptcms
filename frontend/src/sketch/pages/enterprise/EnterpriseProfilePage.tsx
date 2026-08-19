import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Alert, Box, Chip, CircularProgress, Paper, Tab, Tabs, Typography } from '@mui/material'
import { useAuth } from '@/sketch/context/AuthContext'
import GeneralDataTab from './tabs/GeneralDataTab'
import BankDetailsTab from './tabs/BankDetailsTab'
import ProfileSettingsTab from './tabs/ProfileSettingsTab'
import UsersRolesTab from './tabs/UsersRolesTab'
import EnterpriseRegistrationWizard from '../registration/EnterpriseRegistrationWizard'
import { errorMessage, fetchProfile, saveProfile } from '@/sketch/services/enterprise'
import type { EnterpriseProfile, EnterpriseProfileUpdate } from './types'

/** Вкладки, доступные только администратору предприятия (п. 3.1). */
const ADMIN_ONLY = new Set(['bank', 'settings', 'users'])

type TabKey = 'general' | 'bank' | 'settings' | 'users'

const TABS: { key: TabKey; label: string }[] = [
  { key: 'general', label: 'Общие данные' },
  { key: 'bank', label: 'Банковские реквизиты' },
  { key: 'settings', label: 'Настройки профиля' },
  { key: 'users', label: 'Пользователи и роли' },
]

function EnterpriseProfilePage() {
  const { user } = useAuth()
  const navigate = useNavigate()
  const isAdmin = user?.role === 'enterprise_admin'
  // Режим «Попробовать»: организация ещё не создана — переиспользуем существующий
  // мастер регистрации (вкладки, проверка ИНН по ЕГРЮЛ и подстановка данных).
  // Заполнение = регистрация организации через complete-registration.
  const isDraft = user?.status === 'draft'

  if (isDraft) {
    return (
      <Box sx={{ mx: 'auto', maxWidth: 1020 }}>
        <Box sx={{ mb: 2 }}>
          <Typography variant="h4" sx={{ fontWeight: 700 }}>
            Профиль предприятия
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
            Организация ещё не создана. Заполните сведения на вкладках — это создаст
            организацию и откроет полный функционал.
          </Typography>
        </Box>
        <Paper sx={{ p: 3 }}>
          <EnterpriseRegistrationWizard
            asDraft
            onBack={() => navigate('/sketch/dashboard')}
            initialEmail={user?.email ?? ''}
            initialPassword=""
          />
        </Paper>
      </Box>
    )
  }

  const visibleTabs = useMemo(
    () => TABS.filter((t) => isAdmin || !ADMIN_ONLY.has(t.key)),
    [isAdmin],
  )

  const [tab, setTab] = useState(0)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [profile, setProfile] = useState<EnterpriseProfile | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(null)
    try {
      setProfile(await fetchProfile())
    } catch (err) {
      setLoadError(errorMessage(err, 'Не удалось загрузить профиль предприятия'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const handleSaveGeneral = useCallback(async (data: EnterpriseProfileUpdate) => {
    setProfile(await saveProfile(data))
  }, [])

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
        <CircularProgress />
      </Box>
    )
  }

  if (loadError || !profile) {
    return <Alert severity="error">{loadError ?? 'Профиль предприятия недоступен'}</Alert>
  }

  const activeKey = visibleTabs[tab]?.key ?? 'general'

  return (
    <Box sx={{ mx: 'auto' }}>
      <Box sx={{ mb: 3 }}>
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5, flexWrap: 'wrap' }}>
          <Typography variant="h4" sx={{ fontWeight: 700 }}>
            {profile.name}
          </Typography>
          <Chip label={`ИНН ${profile.inn}`} size="small" variant="outlined" />
          {profile.trialEndsAt && (
            <Chip
              label={`Пробный тариф до ${formatDate(profile.trialEndsAt)}`}
              size="small"
              color="warning"
              variant="outlined"
            />
          )}
        </Box>
        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
          Реквизиты, часовой пояс, язык интерфейса и пользователи предприятия
        </Typography>
      </Box>

      {profile.readOnly && (
        <Alert severity="warning" sx={{ mb: 2 }}>
          Предприятие переведено в режим «только чтение» — изменения не сохраняются.
          Обратитесь к поставщику услуг для возобновления подписки.
        </Alert>
      )}

      {!isAdmin && (
        <Alert severity="info" sx={{ mb: 2 }}>
          Реквизиты, настройки профиля и управление пользователями доступны только роли
          «Администратор предприятия» (п. 3.1).
        </Alert>
      )}

      <Paper sx={{ width: '100%', mb: 2 }}>
        <Tabs
          value={tab}
          onChange={(_, v) => setTab(v)}
          aria-label="Разделы профиля предприятия"
          variant="scrollable"
          scrollButtons="auto"
          sx={{ borderBottom: 1, borderColor: 'divider' }}
        >
          {visibleTabs.map((t) => (
            <Tab key={t.key} label={t.label} />
          ))}
        </Tabs>
      </Paper>

      <Paper sx={{ p: 3 }}>
        {activeKey === 'general' && (
          <GeneralDataTab data={profile} onSave={handleSaveGeneral} readOnly={!isAdmin || profile.readOnly} />
        )}
        {activeKey === 'bank' && <BankDetailsTab readOnly={profile.readOnly} />}
        {activeKey === 'settings' && <ProfileSettingsTab readOnly={profile.readOnly} />}
        {activeKey === 'users' && <UsersRolesTab currentUserId={user?.id ?? ''} readOnly={profile.readOnly} />}
      </Paper>
    </Box>
  )
}

function formatDate(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString('ru-RU')
}

export default EnterpriseProfilePage
