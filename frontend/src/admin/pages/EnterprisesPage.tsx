import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogContentText,
  DialogTitle,
  InputAdornment,
  Paper,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material'
import { Search as SearchIcon } from '@mui/icons-material'
import { useAdminAuth } from '../context/AdminAuthContext'
import {
  adminError,
  fetchEnterprises,
  purgeEnterprise,
  type EnterpriseListItem,
} from '../services/platform'

function formatDate(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleDateString('ru-RU')
}

function EnterprisesPage() {
  const navigate = useNavigate()
  const { operator } = useAdminAuth()
  const canDelete = operator?.role === 'superadmin'

  const [items, setItems] = useState<EnterpriseListItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [debounced, setDebounced] = useState('')

  const [target, setTarget] = useState<EnterpriseListItem | null>(null)
  const [confirmText, setConfirmText] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    const t = setTimeout(() => setDebounced(search), 400)
    return () => clearTimeout(t)
  }, [search])

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      setItems(await fetchEnterprises(debounced))
    } catch (err) {
      setError(adminError(err, 'Не удалось загрузить список предприятий'))
    } finally {
      setLoading(false)
    }
  }, [debounced])

  useEffect(() => {
    void load()
  }, [load])

  const handleDelete = async () => {
    if (!target) return
    setBusy(true)
    setError(null)
    try {
      const report = await purgeEnterprise(target.id)
      const total = Object.values(report.deleted).reduce((a, b) => a + b, 0)
      setNotice(`Предприятие «${target.name}» удалено. Затронуто записей: ${total}`)
      setTarget(null)
      setConfirmText('')
      await load()
    } catch (err) {
      setError(adminError(err, 'Не удалось удалить предприятие'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Box>
      <Alert severity="warning" sx={{ mb: 2 }}>
        Режим разработки: удаление предприятия и сотрудников выполняется без
        возможности восстановления. К продакшену это будет заменено мягким удалением
        с отложенной зачисткой.
      </Alert>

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

      <TextField
        size="small"
        placeholder="Поиск по названию или ИНН…"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        sx={{ mb: 2, width: 340 }}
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

      <TableContainer component={Paper} variant="outlined">
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Предприятие</TableCell>
              <TableCell>ИНН</TableCell>
              <TableCell>Зарегистрировано</TableCell>
              <TableCell align="right">Пользователей</TableCell>
              <TableCell align="right">Сотрудников</TableCell>
              <TableCell align="right">Подразделений</TableCell>
              <TableCell align="right">Действия</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {loading ? (
              <TableRow>
                <TableCell colSpan={7} align="center" sx={{ py: 6 }}>
                  <CircularProgress size={28} />
                </TableCell>
              </TableRow>
            ) : items.length === 0 ? (
              <TableRow>
                <TableCell colSpan={7} align="center" sx={{ py: 6 }}>
                  <Typography variant="body2" color="text.secondary">
                    Предприятий не найдено
                  </Typography>
                </TableCell>
              </TableRow>
            ) : (
              items.map((e) => (
                <TableRow key={e.id} hover>
                  <TableCell>
                    <Typography variant="body2" sx={{ fontWeight: 600 }}>
                      {e.name}
                    </Typography>
                    {e.contactEmail && (
                      <Typography variant="caption" color="text.secondary">
                        {e.contactEmail}
                      </Typography>
                    )}
                  </TableCell>
                  <TableCell>{e.inn}</TableCell>
                  <TableCell>
                    {formatDate(e.registrationDate)}
                    {e.trialEndsAt && (
                      <Chip
                        label="пробный"
                        size="small"
                        color="warning"
                        variant="outlined"
                        sx={{ ml: 1, height: 18, fontSize: '0.65rem' }}
                      />
                    )}
                  </TableCell>
                  <TableCell align="right">{e.userCount}</TableCell>
                  <TableCell align="right">{e.employeeCount}</TableCell>
                  <TableCell align="right">{e.departmentCount}</TableCell>
                  <TableCell align="right">
                    <Box sx={{ display: 'flex', gap: 1, justifyContent: 'flex-end' }}>
                      <Button size="small" onClick={() => navigate(`/admin/enterprises/${e.id}`)}>
                        Открыть
                      </Button>
                      {canDelete && (
                        <Button size="small" color="error" onClick={() => setTarget(e)}>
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

      <Dialog open={!!target} onClose={() => setTarget(null)} fullWidth maxWidth="sm">
        <DialogTitle>Полное удаление предприятия</DialogTitle>
        <DialogContent>
          <DialogContentText component="div">
            Будут безвозвратно удалены все данные предприятия «{target?.name}»:
            <Box component="ul" sx={{ mt: 1, mb: 1 }}>
              <li>учётные записи — {target?.userCount}</li>
              <li>карточки сотрудников — {target?.employeeCount}</li>
              <li>подразделения — {target?.departmentCount}</li>
              <li>должности, заметки, документы подразделений</li>
              <li>реквизиты, подписки, финансовые документы</li>
              <li>журнал операций предприятия</li>
            </Box>
            Восстановление невозможно. Запись об удалении сохранится в журнале
            администрирования.
          </DialogContentText>
          <TextField
            fullWidth
            size="small"
            sx={{ mt: 2 }}
            label="Введите ИНН предприятия для подтверждения"
            value={confirmText}
            onChange={(e) => setConfirmText(e.target.value)}
            placeholder={target?.inn}
          />
        </DialogContent>
        <DialogActions>
          <Button
            onClick={() => {
              setTarget(null)
              setConfirmText('')
            }}
            disabled={busy}
          >
            Отмена
          </Button>
          <Button
            color="error"
            variant="contained"
            onClick={handleDelete}
            disabled={busy || confirmText.trim() !== target?.inn}
          >
            Удалить безвозвратно
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}

export default EnterprisesPage
