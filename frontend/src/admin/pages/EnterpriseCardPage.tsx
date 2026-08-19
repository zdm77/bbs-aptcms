import { useCallback, useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  Alert,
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
  TableContainer,
  TableHead,
  TableRow,
  Tabs,
  TextField,
  Typography,
} from '@mui/material'
import { useAdminAuth } from '../context/AdminAuthContext'
import {
  adminError,
  fetchAdminDepartments,
  fetchAdminEmployees,
  fetchAdminUsers,
  fetchEnterprise,
  purgeEmployee,
  purgeUser,
  resetUserPassword,
  saveAdminEmployee,
  saveEnterprise,
  type AdminDepartment,
  type AdminEmployee,
  type AdminUser,
  type EnterpriseDetails,
} from '../services/platform'

const STATUS_LABELS: Record<string, string> = {
  active: 'Активен',
  archived: 'В архиве',
  dismissed: 'Уволен',
}

function toDateInput(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : d.toISOString().slice(0, 10)
}

function EnterpriseCardPage() {
  const { id = '' } = useParams()
  const navigate = useNavigate()
  const { operator } = useAdminAuth()
  const canEdit = operator?.role !== 'readonly'
  const canDelete = operator?.role === 'superadmin'

  const [tab, setTab] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const [details, setDetails] = useState<EnterpriseDetails | null>(null)
  const [form, setForm] = useState<EnterpriseDetails | null>(null)
  const [employees, setEmployees] = useState<AdminEmployee[]>([])
  const [departments, setDepartments] = useState<AdminDepartment[]>([])
  const [users, setUsers] = useState<AdminUser[]>([])

  const [editing, setEditing] = useState<AdminEmployee | null>(null)
  const [empForm, setEmpForm] = useState({
    fullName: '',
    tabNumber: '',
    phone: '',
    email: '',
    positionName: '',
    departmentId: '',
    hireDate: '',
    status: 'active',
  })
  const [deleting, setDeleting] = useState<AdminEmployee | null>(null)
  const [deletingUser, setDeletingUser] = useState<AdminUser | null>(null)
  const [passwordFor, setPasswordFor] = useState<AdminEmployee | null>(null)
  const [newPassword, setNewPassword] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const [d, emp, dept, usr] = await Promise.all([
        fetchEnterprise(id),
        fetchAdminEmployees(id),
        fetchAdminDepartments(id),
        fetchAdminUsers(id),
      ])
      setDetails(d)
      setForm(d)
      setEmployees(emp)
      setDepartments(dept)
      setUsers(usr)
    } catch (err) {
      setError(adminError(err, 'Не удалось загрузить предприятие'))
    } finally {
      setLoading(false)
    }
  }, [id])

  useEffect(() => {
    void load()
  }, [load])

  const handleSaveEnterprise = async () => {
    if (!form) return
    setBusy(true)
    setError(null)
    try {
      const updated = await saveEnterprise(id, {
        name: form.name,
        ogrn: form.ogrn,
        legalAddress: form.legalAddress,
        industry: form.industry,
        contactPersonName: form.contactPersonName,
        contactPhone: form.contactPhone,
        contactEmail: form.contactEmail,
      })
      setDetails(updated)
      setForm(updated)
      setNotice('Сведения сохранены')
    } catch (err) {
      setError(adminError(err, 'Не удалось сохранить сведения'))
    } finally {
      setBusy(false)
    }
  }

  const openEmployee = (e: AdminEmployee) => {
    setEditing(e)
    setEmpForm({
      fullName: e.fullName,
      tabNumber: e.tabNumber,
      phone: e.phone,
      email: e.email,
      positionName: e.position,
      departmentId: e.departmentId,
      hireDate: toDateInput(e.hireDate),
      status: e.status,
    })
  }

  const handleSaveEmployee = async () => {
    if (!editing) return
    setBusy(true)
    setError(null)
    try {
      await saveAdminEmployee(editing.id, {
        fullName: empForm.fullName,
        tabNumber: empForm.tabNumber,
        phone: empForm.phone,
        email: empForm.email,
        positionName: empForm.positionName,
        departmentId: empForm.departmentId,
        hireDate: empForm.hireDate,
        status: empForm.status,
      })
      setEditing(null)
      setNotice('Карточка сотрудника сохранена')
      await load()
    } catch (err) {
      setError(adminError(err, 'Не удалось сохранить карточку'))
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteEmployee = async () => {
    if (!deleting) return
    setBusy(true)
    try {
      await purgeEmployee(deleting.id)
      setNotice(`Сотрудник «${deleting.fullName}» удалён вместе со всеми следами`)
      setDeleting(null)
      await load()
    } catch (err) {
      setError(adminError(err, 'Не удалось удалить сотрудника'))
    } finally {
      setBusy(false)
    }
  }

  const handleDeleteUser = async () => {
    if (!deletingUser) return
    setBusy(true)
    setError(null)
    try {
      await purgeUser(deletingUser.id)
      setNotice(`Учётная запись ${deletingUser.email} удалена`)
      setDeletingUser(null)
      await load()
    } catch (err) {
      setError(adminError(err, 'Не удалось удалить учётную запись'))
    } finally {
      setBusy(false)
    }
  }

  const handleResetPassword = async () => {
    if (!passwordFor?.accountId) return
    setBusy(true)
    try {
      await resetUserPassword(passwordFor.accountId, newPassword)
      setNotice(`Пароль для ${passwordFor.accountEmail} изменён`)
      setPasswordFor(null)
      setNewPassword('')
    } catch (err) {
      setError(adminError(err, 'Не удалось сменить пароль'))
    } finally {
      setBusy(false)
    }
  }

  if (loading || !details || !form) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
        {error ? <Alert severity="error">{error}</Alert> : <CircularProgress />}
      </Box>
    )
  }

  return (
    <Box>
      <Breadcrumbs sx={{ mb: 2 }}>
        <Link component="button" underline="hover" color="inherit" onClick={() => navigate('/admin/enterprises')}>
          Предприятия
        </Link>
        <Typography color="text.primary">{details.name}</Typography>
      </Breadcrumbs>

      {error && (
        <Alert severity="error" sx={{ mb: 2 }} onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
      {notice && (
        <Alert severity="success" sx={{ mb: 2 }} onClose={() => setNotice(null)}>
          {notice}
        </Alert>
      )}

      <Paper variant="outlined" sx={{ mb: 2 }}>
        <Tabs value={tab} onChange={(_, v) => setTab(v)} sx={{ borderBottom: 1, borderColor: 'divider' }}>
          <Tab label="Основные сведения" />
          <Tab label={`Сотрудники (${employees.length})`} />
          <Tab label={`Пользователи (${users.length})`} />
        </Tabs>
      </Paper>

      {tab === 0 && (
        <Paper variant="outlined" sx={{ p: 3 }}>
          <Grid container spacing={2}>
            <Grid size={{ xs: 12, md: 8 }}>
              <TextField
                fullWidth
                size="small"
                label="Наименование"
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                disabled={!canEdit}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField fullWidth size="small" label="ИНН" value={form.inn} disabled />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                fullWidth
                size="small"
                label="ОГРН"
                value={form.ogrn}
                onChange={(e) => setForm({ ...form, ogrn: e.target.value })}
                disabled={!canEdit}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                fullWidth
                size="small"
                label="Отрасль"
                value={form.industry}
                onChange={(e) => setForm({ ...form, industry: e.target.value })}
                disabled={!canEdit}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                fullWidth
                size="small"
                label="Тариф"
                value={form.tariffName || '—'}
                disabled
              />
            </Grid>
            <Grid size={{ xs: 12 }}>
              <TextField
                fullWidth
                size="small"
                label="Юридический адрес"
                value={form.legalAddress}
                onChange={(e) => setForm({ ...form, legalAddress: e.target.value })}
                disabled={!canEdit}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                fullWidth
                size="small"
                label="Контактное лицо"
                value={form.contactPersonName}
                onChange={(e) => setForm({ ...form, contactPersonName: e.target.value })}
                disabled={!canEdit}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                fullWidth
                size="small"
                label="Телефон"
                value={form.contactPhone}
                onChange={(e) => setForm({ ...form, contactPhone: e.target.value })}
                disabled={!canEdit}
              />
            </Grid>
            <Grid size={{ xs: 12, md: 4 }}>
              <TextField
                fullWidth
                size="small"
                label="Email"
                value={form.contactEmail}
                onChange={(e) => setForm({ ...form, contactEmail: e.target.value })}
                disabled={!canEdit}
              />
            </Grid>
          </Grid>

          <Box sx={{ display: 'flex', gap: 3, mt: 3, flexWrap: 'wrap' }}>
            <Stat label="Зарегистрировано" value={new Date(details.registrationDate).toLocaleDateString('ru-RU')} />
            <Stat label="Часовой пояс" value={details.timezone} />
            <Stat label="Язык" value={details.language} />
            <Stat label="Пользователей" value={String(details.userCount)} />
            <Stat label="Сотрудников" value={String(details.employeeCount)} />
            <Stat label="Подразделений" value={String(details.departmentCount)} />
          </Box>

          {canEdit && (
            <Box sx={{ display: 'flex', justifyContent: 'flex-end', mt: 3 }}>
              <Button variant="contained" onClick={handleSaveEnterprise} disabled={busy}>
                Сохранить
              </Button>
            </Box>
          )}
        </Paper>
      )}

      {tab === 1 && (
        <TableContainer component={Paper} variant="outlined">
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Сотрудник</TableCell>
                <TableCell>Должность</TableCell>
                <TableCell>Подразделение</TableCell>
                <TableCell>Учётная запись</TableCell>
                <TableCell>Статус</TableCell>
                <TableCell align="right">Действия</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {employees.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={6} align="center" sx={{ py: 5 }}>
                    <Typography variant="body2" color="text.secondary">
                      Сотрудников нет
                    </Typography>
                  </TableCell>
                </TableRow>
              ) : (
                employees.map((e) => (
                  <TableRow key={e.id} hover>
                    <TableCell>
                      <Typography variant="body2" sx={{ fontWeight: 600 }}>
                        {e.fullName}
                      </Typography>
                      <Typography variant="caption" color="text.secondary">
                        таб. № {e.tabNumber} · {e.phone}
                      </Typography>
                    </TableCell>
                    <TableCell>{e.position}</TableCell>
                    <TableCell>{e.department}</TableCell>
                    <TableCell>
                      {e.accountId ? (
                        <Box>
                          <Typography variant="caption">{e.accountEmail}</Typography>
                          <Chip
                            label={e.accountRole}
                            size="small"
                            variant="outlined"
                            sx={{ ml: 0.5, height: 18, fontSize: '0.65rem' }}
                          />
                        </Box>
                      ) : (
                        <Typography variant="caption" color="text.disabled">
                          нет
                        </Typography>
                      )}
                    </TableCell>
                    <TableCell>
                      <Chip
                        size="small"
                        variant="outlined"
                        label={STATUS_LABELS[e.status] ?? e.status}
                        color={e.status === 'active' ? 'success' : e.status === 'archived' ? 'default' : 'error'}
                      />
                    </TableCell>
                    <TableCell align="right">
                      <Box sx={{ display: 'flex', gap: 0.5, justifyContent: 'flex-end' }}>
                        {canEdit && (
                          <Button size="small" onClick={() => openEmployee(e)}>
                            Изменить
                          </Button>
                        )}
                        {canEdit && e.accountId && (
                          <Button size="small" onClick={() => setPasswordFor(e)}>
                            Пароль
                          </Button>
                        )}
                        {canDelete && (
                          <Button size="small" color="error" onClick={() => setDeleting(e)}>
                            Удалить
                          </Button>
                        )}
                      </Box>
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </TableContainer>
      )}

      {tab === 2 && (
        <TableContainer component={Paper} variant="outlined">
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Учётная запись</TableCell>
                <TableCell>ФИО</TableCell>
                <TableCell>Роль</TableCell>
                <TableCell>Статус</TableCell>
                <TableCell>2FA</TableCell>
                <TableCell>Подразделение</TableCell>
                <TableCell align="right">Действия</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {users.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={7} align="center" sx={{ py: 5 }}>
                    <Typography variant="body2" color="text.secondary">
                      Пользователей нет
                    </Typography>
                  </TableCell>
                </TableRow>
              ) : (
                users.map((u) => (
                  <TableRow key={u.id} hover>
                    <TableCell>
                      <Typography variant="body2" sx={{ fontWeight: 600 }}>
                        {u.email}
                      </Typography>
                    </TableCell>
                    <TableCell>{u.fullName || '—'}</TableCell>
                    <TableCell>{u.role}</TableCell>
                    <TableCell>
                      <Chip
                        size="small"
                        variant="outlined"
                        label={u.status}
                        color={u.status === 'active' ? 'success' : u.status === 'invited' ? 'warning' : 'error'}
                      />
                    </TableCell>
                    <TableCell>{u.twoFAEnabled ? 'вкл.' : '—'}</TableCell>
                    <TableCell>{u.department || '—'}</TableCell>
                    <TableCell align="right">
                      {canDelete && (
                        <Button size="small" color="error" onClick={() => setDeletingUser(u)}>
                          Удалить
                        </Button>
                      )}
                    </TableCell>
                  </TableRow>
                ))
              )}
            </TableBody>
          </Table>
        </TableContainer>
      )}
      {/* Правка карточки сотрудника */}
      <Dialog open={!!editing} onClose={() => setEditing(null)} fullWidth maxWidth="sm">
        <DialogTitle>Карточка сотрудника</DialogTitle>
        <DialogContent sx={{ pt: 1 }}>
          <Grid container spacing={2} sx={{ mt: 0 }}>
            <Grid size={{ xs: 12 }}>
              <TextField
                fullWidth
                size="small"
                label="ФИО"
                value={empForm.fullName}
                onChange={(e) => setEmpForm({ ...empForm, fullName: e.target.value })}
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                fullWidth
                size="small"
                label="Табельный номер"
                value={empForm.tabNumber}
                onChange={(e) => setEmpForm({ ...empForm, tabNumber: e.target.value })}
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                fullWidth
                size="small"
                label="Должность"
                value={empForm.positionName}
                onChange={(e) => setEmpForm({ ...empForm, positionName: e.target.value })}
                helperText="Новая должность добавится в справочник"
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                fullWidth
                size="small"
                label="Телефон"
                value={empForm.phone}
                onChange={(e) => setEmpForm({ ...empForm, phone: e.target.value })}
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                fullWidth
                size="small"
                label="Email"
                value={empForm.email}
                onChange={(e) => setEmpForm({ ...empForm, email: e.target.value })}
              />
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <FormControl fullWidth size="small">
                <InputLabel>Подразделение</InputLabel>
                <Select
                  value={empForm.departmentId}
                  label="Подразделение"
                  onChange={(e) => setEmpForm({ ...empForm, departmentId: e.target.value })}
                >
                  {departments.map((d) => (
                    <MenuItem key={d.id} value={d.id}>
                      {'\u00A0'.repeat((d.depth - 1) * 3)}
                      {d.name}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
            </Grid>
            <Grid size={{ xs: 12, sm: 6 }}>
              <TextField
                fullWidth
                size="small"
                type="date"
                label="Дата приёма"
                value={empForm.hireDate}
                onChange={(e) => setEmpForm({ ...empForm, hireDate: e.target.value })}
                slotProps={{ inputLabel: { shrink: true } }}
              />
            </Grid>
          </Grid>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditing(null)} disabled={busy}>
            Отмена
          </Button>
          <Button variant="contained" onClick={handleSaveEmployee} disabled={busy}>
            Сохранить
          </Button>
        </DialogActions>
      </Dialog>

      {/* Смена пароля учётной записи */}
      <Dialog open={!!passwordFor} onClose={() => setPasswordFor(null)} fullWidth maxWidth="xs">
        <DialogTitle>Смена пароля</DialogTitle>
        <DialogContent>
          <DialogContentText sx={{ mb: 2 }}>
            Учётная запись {passwordFor?.accountEmail}. Новый пароль вступит в силу
            немедленно, счётчик неудачных попыток и блокировка будут сброшены.
          </DialogContentText>
          <TextField
            fullWidth
            size="small"
            label="Новый пароль"
            value={newPassword}
            onChange={(e) => setNewPassword(e.target.value)}
            helperText="Требования: не менее 6 символов, латинские буквы и цифры"
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setPasswordFor(null)} disabled={busy}>
            Отмена
          </Button>
          <Button variant="contained" onClick={handleResetPassword} disabled={busy || !newPassword}>
            Сменить
          </Button>
        </DialogActions>
      </Dialog>

      {/* Удаление учётной записи */}
      <Dialog open={!!deletingUser} onClose={() => setDeletingUser(null)} fullWidth maxWidth="xs">
        <DialogTitle>Удалить учётную запись?</DialogTitle>
        <DialogContent>
          <DialogContentText>
            Учётная запись «{deletingUser?.email}» будет удалена безвозвратно
            вместе с OTP-кодами и одноразовыми токенами. Права доступа
            аннулируются немедленно. Восстановление невозможно.
            {deletingUser?.employeeId != null && (
              <Box sx={{ mt: 1 }}>
                Карточка сотрудника сохранится — разорвётся только связь с ней.
              </Box>
            )}
          </DialogContentText>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeletingUser(null)} disabled={busy}>
            Отмена
          </Button>
          <Button color="error" variant="contained" onClick={handleDeleteUser} disabled={busy}>
            Удалить
          </Button>
        </DialogActions>
      </Dialog>
      {/* Удаление сотрудника */}
      <Dialog open={!!deleting} onClose={() => setDeleting(null)} fullWidth maxWidth="xs">
        <DialogTitle>Удалить сотрудника?</DialogTitle>
        <DialogContent>
          <DialogContentText>
            «{deleting?.fullName}» будет удалён вместе с историей статусов и заметками.
            Восстановление невозможно.
            {deleting?.accountId && (
              <Box sx={{ mt: 1 }}>
                Учётная запись {deleting.accountEmail} сохранится — у неё отдельный
                жизненный цикл, разорвётся только связь с карточкой.
              </Box>
            )}
          </DialogContentText>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleting(null)} disabled={busy}>
            Отмена
          </Button>
          <Button color="error" variant="contained" onClick={handleDeleteEmployee} disabled={busy}>
            Удалить
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <Box>
      <Typography variant="caption" color="text.secondary" sx={{ textTransform: 'uppercase' }}>
        {label}
      </Typography>
      <Typography variant="body2" sx={{ fontWeight: 600 }}>
        {value}
      </Typography>
    </Box>
  )
}

export default EnterpriseCardPage
