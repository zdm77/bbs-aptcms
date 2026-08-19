import { useEffect, useMemo, useState } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import {
  Alert,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogContentText,
  DialogTitle,
  IconButton,
  MenuItem,
  Paper,
  Snackbar,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TablePagination,
  TableRow,
  TableSortLabel,
  TextField,
  Typography,
} from '@mui/material'
import {
  Add as AddIcon,
  AttachFile as AttachFileIcon,
  Delete as DeleteIcon,
  Download as DownloadIcon,
} from '@mui/icons-material'
import { 
  fetchBillingDocuments, 
  createBillingDocument,  
  deleteBillingDocument,
  generateInvoice,
  downloadBillingDocumentFile,  
  type BillingDocument,
  type CreateBillingDocumentRequest
} from '@/sketch/services/billing'
import {
  DOC_TYPE_LABELS,
  DOC_TYPE_SHORT,
  PAYMENT_STATUS_LABELS,
  formatDate,
  formatRub,
} from '../types'
import type { BillingDocType, PaymentStatus } from '../types'

const ROWS_PER_PAGE = 7

/** Цвета бейджей типов документов — по макету А.10. */
const DOC_TYPE_BG: Record<BillingDocType, string> = {
  invoice: '#5b7fd4',
  upd: '#8e6fd4',
  contract: '#4c9e6a',
  supplement: '#3aa6a6',
  act: '#d49a3a',
}

/** Цветовая индикация статуса оплаты (ТЗ п. 4.2.11). */
const STATUS_BG: Record<PaymentStatus, string> = {
  paid: '#e2f2e7',
  partially_paid: '#fdf3dc',
  unpaid: '#fde7e7',
}
const STATUS_FG: Record<PaymentStatus, string> = {
  paid: '#2f7d4f',
  partially_paid: '#b07d1e',
  unpaid: '#c0392b',
}

type SortKey = 'docType' | 'docNumber' | 'issuedAt' | 'amountRub' | 'paymentStatus' | 'paidAt'

function compareDocs(a: BillingDocument, b: BillingDocument, key: SortKey): number {
  switch (key) {
    case 'amountRub':
      // Handle null values by treating them as 0 for sorting purposes
      const aAmount = a.amountRub ?? 0
      const bAmount = b.amountRub ?? 0
      return aAmount - bAmount
    case 'issuedAt':
    case 'paidAt':
      return (a[key] ?? '').localeCompare(b[key] ?? '')
    default:
      return String(a[key]).localeCompare(String(b[key]), 'ru')
  }
}

interface UploadForm {
  type: BillingDocType
  number: string
  issuedAt: string
  amount: string
  comment: string
  parentDocId: string
  file: File | null
  fileName: string
}

const EMPTY_FORM: UploadForm = {
  type: 'invoice',
  number: '',
  issuedAt: '',
  amount: '',
  comment: '',
  parentDocId: '',
  file: null,
  fileName: '',
}

/** Вкладка «Реестр документов» — wireframe А.10. */
function DocumentsRegistryTab() {
  const [docs, setDocs] = useState<BillingDocument[]>([])
  const [typeFilter, setTypeFilter] = useState<'all' | BillingDocType>('all')
  const [statusFilter, setStatusFilter] = useState<'all' | PaymentStatus>('all')
  const [dateFrom, setDateFrom] = useState('')
  const [dateTo, setDateTo] = useState('')
  const [search, setSearch] = useState('')
  const [sortKey, setSortKey] = useState<SortKey>('issuedAt')
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('desc')
  const [page, setPage] = useState(0)
  const [uploadOpen, setUploadOpen] = useState(false)
  const [generating, setGenerating] = useState(false)
  const [form, setForm] = useState<UploadForm>(EMPTY_FORM)
  const [uploadError, setUploadError] = useState<string | null>(null)
  const [snack, setSnack] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<BillingDocument | null>(null)
  const [deleteBusy, setDeleteBusy] = useState(false)

  useEffect(() => {
    const loadDocuments = async () => {
      try {
        const data = await fetchBillingDocuments()
        setDocs(data)
      } catch (err) {
        console.error('Failed to fetch billing documents:', err)
      }
    }
    
    loadDocuments()
  }, [])

  const summary = useMemo(() => {
    const s = { total: docs.length, paid: 0, unpaid: 0, partially: 0 }
    for (const doc of docs) {
      if (doc.paymentStatus === 'paid') s.paid += 1
      else if (doc.paymentStatus === 'unpaid') s.unpaid += 1
      else s.partially += 1
    }
    return s
  }, [docs])

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return docs.filter((doc) => {
      if (typeFilter !== 'all' && doc.docType !== typeFilter) return false
      if (statusFilter !== 'all' && doc.paymentStatus !== statusFilter) return false
      if (dateFrom && doc.issuedAt < dateFrom) return false
      if (dateTo && doc.issuedAt > dateTo) return false
      if (q) {
        const byNumber = doc.docNumber.toLowerCase().includes(q)
        const byAmount = doc.amountRub !== null && String(doc.amountRub).includes(q)
        if (!byNumber && !byAmount) return false
      }
      return true
    })
  }, [docs, typeFilter, statusFilter, dateFrom, dateTo, search])

  const sorted = useMemo(() => {
    const list = [...filtered]
    list.sort((a, b) => compareDocs(a, b, sortKey))
    if (sortDir === 'desc') list.reverse()
    return list
  }, [filtered, sortKey, sortDir])

  const pageRows = sorted.slice(page * ROWS_PER_PAGE, (page + 1) * ROWS_PER_PAGE)

  const requestSort = (key: SortKey) => {
    if (sortKey === key) {
      setSortDir((d) => (d === 'asc' ? 'desc' : 'asc'))
    } else {
      setSortKey(key)
      setSortDir('asc')
    }
  }

  const handleGenerate = async () => {
    setGenerating(true)
    try {
      const doc = await generateInvoice()
      setDocs((prev) => [doc, ...prev])
      setSnack(`Счёт ${doc.docNumber} сформирован.`)
    } catch (err) {
      const e = err as any
      const backendMsg = e?.response?.data?.error
      const status = e?.response?.status ? ` (HTTP ${e.response.status})` : ''
      setSnack(backendMsg ? backendMsg + status : e?.message || 'Не удалось сформировать счёт.')
    } finally {
      setGenerating(false)
    }
  }
  const handleUpload = async () => {
    if (!form.issuedAt) {
      setUploadError('Заполните дату выставления.')
      return
    }
    
    // Validate amount is required
    if (form.amount === '') {
      setUploadError('Введите сумму.')
      return
    }

    try {
      setUploadError(null)
      
      const uploadData: CreateBillingDocumentRequest = {
        doc_type: form.type,
        ...(form.number && { doc_number: form.number.trim() }), // Optional: Auto-numbering if empty
        issued_at: form.issuedAt,
        amount_rub: form.amount,
        comment: form.comment.trim() || undefined,
        ...(form.parentDocId && { parent_doc_id: form.parentDocId }),
      }
      
      // Include file if provided
      if (form.file) {
        uploadData.file = form.file
      }
      
      const newDoc = await createBillingDocument(uploadData)
      setDocs((prev) => [newDoc, ...prev])
      setUploadOpen(false)
      setForm(EMPTY_FORM)
      setSnack('Документ создан.')
    } catch (err) {
      setUploadError('Не удалось создать документ. Проверьте введённые данные.')
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    setDeleteBusy(true)
    try {
      await deleteBillingDocument(deleteTarget.id)
      setDocs((prev) => prev.filter((d) => d.id !== deleteTarget.id))
      setDeleteTarget(null)
      setSnack('Документ удалён.')
    } catch (err) {
      setDeleteTarget(null)
      setSnack('Не удалось удалить документ.')
    } finally {
      setDeleteBusy(false)
    }
  }

  /** Экспорт реестра в CSV: выгружаются строки с учётом активных фильтров и сортировки. */
  const handleExport = () => {
    if (sorted.length === 0) {
      setSnack('Нет документов для экспорта по текущим фильтрам.')
      return
    }
    const escapeCell = (v: string): string => (/[;"\r\n]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v)
    const header = ['Тип документа', 'Номер документа', 'Дата выставления', 'Сумма, руб.', 'Статус оплаты', 'Дата оплаты', 'Комментарий', 'Файл']
    const lines = sorted.map((d) =>
      [
        DOC_TYPE_LABELS[d.docType],
        d.docNumber,
        formatDate(d.issuedAt),
        d.amountRub != null ? String(d.amountRub) : '',
        PAYMENT_STATUS_LABELS[d.paymentStatus],
        d.paidAt ? formatDate(d.paidAt) : '',
        d.comment ?? '',
        d.fileName ?? '',
      ]
        .map(escapeCell)
        .join(';'),
    )
    // BOM — чтобы Excel корректно открывал кириллицу; разделитель ';' — стандарт ru-локали
    const csv = '\uFEFF' + [header.join(';'), ...lines].join('\r\n')
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
    const url = window.URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `реестр-документов-${new Date().toISOString().slice(0, 10)}.csv`
    a.click()
    // Откладываем revoke, иначе браузер (особенно Edge) не успевает начать скачивание blob
    setTimeout(() => window.URL.revokeObjectURL(url), 1000)
    setSnack('Реестр выгружен в CSV.')
  }

  const headCell = (key: SortKey, label: string) => (
    <TableCell sortDirection={sortKey === key ? sortDir : false}>
      <TableSortLabel
        active={sortKey === key}
        direction={sortKey === key ? sortDir : 'asc'}
        onClick={() => requestSort(key)}
      >
        {label}
      </TableSortLabel>
    </TableCell>
  )

  return (
    <Box>
      {/* ——— Сводка ——— */}
      <Box sx={{ display: 'flex', gap: 2, flexWrap: 'wrap', mb: 2 }}>
        <Paper variant="outlined" sx={{ p: 2, flex: '1 1 180px' }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Документов всего
          </Typography>
          <Typography variant="h5" sx={{ fontWeight: 700 }}>
            {summary.total}
          </Typography>
        </Paper>
        <Paper variant="outlined" sx={{ p: 2, flex: '1 1 180px' }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Оплачено
          </Typography>
          <Typography variant="h5" sx={{ fontWeight: 700, color: STATUS_FG.paid }}>
            {summary.paid}
          </Typography>
        </Paper>
        <Paper variant="outlined" sx={{ p: 2, flex: '1 1 180px' }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Не оплачено
          </Typography>
          <Typography variant="h5" sx={{ fontWeight: 700, color: STATUS_FG.unpaid }}>
            {summary.unpaid}
          </Typography>
        </Paper>
        <Paper variant="outlined" sx={{ p: 2, flex: '1 1 180px' }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Частично оплачено
          </Typography>
          <Typography variant="h5" sx={{ fontWeight: 700, color: STATUS_FG.partially_paid }}>
            {summary.partially}
          </Typography>
        </Paper>
      </Box>

      <Alert
        severity="info"
        sx={{ mb: 2, borderStyle: 'dashed' }}
        action={
          <RouterLink to="/sketch/enterprise" style={{ textDecoration: 'none' }}>
            <Typography variant="body2" sx={{ fontWeight: 700, whiteSpace: 'nowrap' }}>
              Реквизиты →
            </Typography>
          </RouterLink>
        }
      >
        Банковские реквизиты предприятия используются при выставлении счетов на оплату и продление тарифа.
      </Alert>

      {/* ——— Панель фильтров ——— */}
      <Box sx={{ display: 'flex', gap: 1, flexWrap: 'wrap', alignItems: 'center', mb: 2 }}>
        <TextField
          select
          size="small"
          label="Тип документа"
          value={typeFilter}
          onChange={(e) => {
            setTypeFilter(e.target.value as 'all' | BillingDocType)
            setPage(0)
          }}
          sx={{ minWidth: 170 }}
        >
          <MenuItem value="all">Все типы</MenuItem>
          {(Object.keys(DOC_TYPE_LABELS) as BillingDocType[]).map((t) => (
            <MenuItem key={t} value={t}>
              {DOC_TYPE_LABELS[t]}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          select
          size="small"
          label="Статус оплаты"
          value={statusFilter}
          onChange={(e) => {
            setStatusFilter(e.target.value as 'all' | PaymentStatus)
            setPage(0)
          }}
          sx={{ minWidth: 170 }}
        >
          <MenuItem value="all">Все статусы</MenuItem>
          {(Object.keys(PAYMENT_STATUS_LABELS) as PaymentStatus[]).map((s) => (
            <MenuItem key={s} value={s}>
              {PAYMENT_STATUS_LABELS[s]}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          size="small"
          type="date"
          label="Период с"
          value={dateFrom}
          onChange={(e) => {
            setDateFrom(e.target.value)
            setPage(0)
          }}
          slotProps={{ inputLabel: { shrink: true } }}
        />
        <TextField
          size="small"
          type="date"
          label="по"
          value={dateTo}
          onChange={(e) => {
            setDateTo(e.target.value)
            setPage(0)
          }}
          slotProps={{ inputLabel: { shrink: true } }}
        />
        <TextField
          size="small"
          placeholder="Номер, сумма…"
          value={search}
          onChange={(e) => {
            setSearch(e.target.value)
            setPage(0)
          }}
          sx={{ minWidth: 160 }}
        />
        <Box sx={{ flex: 1 }} />
        <Button
          variant="outlined"
          startIcon={<DownloadIcon />}
          onClick={handleExport}
        >
          Экспорт
        </Button>
        <Button
          variant="outlined"
          disabled={generating}
          onClick={handleGenerate}
          sx={{ textTransform: 'uppercase', mr: 1 }}
        >
          {generating ? 'Формируем счёт...' : 'Сформировать счёт'}
        </Button>
        <Button
          variant="contained"
          startIcon={<AddIcon />}
          onClick={() => setUploadOpen(true)}
          sx={{ textTransform: 'uppercase' }}
        >
          Загрузить
        </Button>
      </Box>

      {/* ——— Таблица ——— */}
      <TableContainer component={Paper} variant="outlined">
        <Table size="small">
          <TableHead>
            <TableRow>
              {headCell('docType', 'Тип документа')}
              {headCell('docNumber', '№ документа')}
              {headCell('issuedAt', 'Дата выставления')}
              {headCell('amountRub', 'Сумма')}
              {headCell('paymentStatus', 'Статус оплаты')}
              {headCell('paidAt', 'Дата оплаты')}
              <TableCell>Комментарий</TableCell>
              <TableCell>Файл</TableCell>
              <TableCell>Действия</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {pageRows.length === 0 && (
              <TableRow>
                <TableCell colSpan={9}>
                  <Typography variant="body2" sx={{ color: 'text.secondary', py: 2 }}>
                    По заданным фильтрам документов не найдено.
                  </Typography>
                </TableCell>
              </TableRow>
            )}
            {pageRows.map((row) => (
              <TableRow key={row.id} hover>
                <TableCell>
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                    <Box
                      sx={{
                        width: 28,
                        height: 28,
                        borderRadius: 1,
                        bgcolor: DOC_TYPE_BG[row.docType],
                        color: '#fff',
                        fontSize: '0.6rem',
                        fontWeight: 700,
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        flexShrink: 0,
                      }}
                    >
                      {DOC_TYPE_SHORT[row.docType]}
                    </Box>
                    <Typography variant="body2">{DOC_TYPE_LABELS[row.docType]}</Typography>
                  </Box>
                </TableCell>
                <TableCell>
                  <Typography variant="body2">{row.docNumber}</Typography>
                </TableCell>
                <TableCell>{formatDate(row.issuedAt)}</TableCell>
                <TableCell>{formatRub(row.amountRub)}</TableCell>
                <TableCell>
                  <Chip
                    size="small"
                    label={PAYMENT_STATUS_LABELS[row.paymentStatus]}
                    sx={{
                      bgcolor: STATUS_BG[row.paymentStatus],
                      color: STATUS_FG[row.paymentStatus],
                      fontWeight: 600,
                    }}
                  />
                </TableCell>
                <TableCell>{formatDate(row.paidAt ?? null)}</TableCell>
                <TableCell>
                  {row.comment ? (
                    <Typography
                      variant="body2"
                      sx={{ fontStyle: 'italic', color: 'text.secondary', maxWidth: 220 }}
                    >
                      {row.comment}
                    </Typography>
                  ) : (
                    '—'
                  )}
                </TableCell>
                <TableCell>
                  {row.fileName ? (
                    <IconButton
                      size="small"
                      aria-label="Скачать PDF"
                      onClick={async () => {
                        try {
                          const blob = await downloadBillingDocumentFile(row.id)
                          const url = window.URL.createObjectURL(blob)
                          const a = document.createElement('a')
                          a.href = url
                          a.download = row.fileName || 'document.pdf'
                          a.click()
                          // Откладываем revoke, иначе браузер (особенно Edge) не успевает
                          // начать скачивание blob и фиксирует «битое» скачивание.
                          setTimeout(() => window.URL.revokeObjectURL(url), 1000)
                        } catch {
                          setSnack('Не удалось скачать файл.')
                        }
                      }}
                    >
                      <DownloadIcon fontSize="small" />
                    </IconButton>
                  ) : (
                    '—'
                  )}
                </TableCell>
                <TableCell>
                  {row.paymentStatus === 'unpaid' ? (
                    <IconButton
                      size="small"
                      color="error"
                      aria-label="Удалить документ"
                      title="Удалить документ"
                      onClick={() => setDeleteTarget(row)}
                    >
                      <DeleteIcon fontSize="small" />
                    </IconButton>
                  ) : (
                    <IconButton size="small" disabled aria-label="Удаление недоступно" title="Удаление доступно только для неоплаченных документов">
                      <DeleteIcon fontSize="small" />
                    </IconButton>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        <TablePagination
          component="div"
          count={sorted.length}
          page={page}
          onPageChange={(_, p) => setPage(p)}
          rowsPerPage={ROWS_PER_PAGE}
          rowsPerPageOptions={[ROWS_PER_PAGE]}
          labelDisplayedRows={({ from, to, count }) => `Показано ${from}–${to} из ${count}`}
        />
      </TableContainer>

      {/* ——— Диалог загрузки документа (ТЗ п. 4.2.11) ——— */}
      <Dialog open={uploadOpen} onClose={() => setUploadOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>Загрузить документ</DialogTitle>
        <DialogContent>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2, mt: 1 }}>
            <TextField
              select
              size="small"
              label="Тип документа"
              value={form.type}
              onChange={(e) => setForm((p) => ({ ...p, type: e.target.value as BillingDocType }))}
            >
              {(Object.keys(DOC_TYPE_LABELS) as BillingDocType[]).map((t) => (
                <MenuItem key={t} value={t}>
                  {DOC_TYPE_LABELS[t]}
                </MenuItem>
              ))}
            </TextField>
            <TextField
              size="small"
              label="Номер документа"
              helperText="Оставьте пустым — номер будет присвоен автоматически"
              value={form.number}
              onChange={(e) => setForm((p) => ({ ...p, number: e.target.value }))}
            />
            <TextField
              size="small"
              type="date"
              label="Дата выставления"
              required
              value={form.issuedAt}
              onChange={(e) => setForm((p) => ({ ...p, issuedAt: e.target.value }))}
              slotProps={{ inputLabel: { shrink: true } }}
            />
            <TextField
              size="small"
              type="number"
              label="Сумма, ₽"
              value={form.amount}
              onChange={(e) => setForm((p) => ({ ...p, amount: e.target.value }))}
            />
            <TextField
              size="small"
              label="Комментарий"
              multiline
              minRows={2}
              value={form.comment}
              onChange={(e) => setForm((p) => ({ ...p, comment: e.target.value }))}
            />
            <Button component="label" startIcon={<AttachFileIcon />} variant="outlined">
              {form.fileName || 'Прикрепить PDF'}
              <input
                hidden
                type="file"
                accept=".pdf"
                onChange={(e) => {
                  const f = e.target.files?.[0]
                  setForm((p) => ({ ...p, file: f ?? null, fileName: f?.name ?? '' }))
                }}
              />
            </Button>
            {uploadError && <Alert severity="error">{uploadError}</Alert>}
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setUploadOpen(false)}>Отмена</Button>
          <Button variant="contained" onClick={handleUpload} sx={{ textTransform: 'uppercase' }}>
            Сохранить
          </Button>
        </DialogActions>
      </Dialog>

      {/* ——— Диалог подтверждения удаления документа ——— */}
      <Dialog open={!!deleteTarget} onClose={() => !deleteBusy && setDeleteTarget(null)} maxWidth="xs" fullWidth>
        <DialogTitle>Удалить документ?</DialogTitle>
        <DialogContent>
          <DialogContentText>
            {deleteTarget
              ? `Документ «${deleteTarget.docNumber}» (${DOC_TYPE_LABELS[deleteTarget.docType]}) будет удалён безвозвратно.`
              : ''}
          </DialogContentText>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteTarget(null)} disabled={deleteBusy}>
            Отмена
          </Button>
          <Button color="error" variant="contained" onClick={handleDelete} disabled={deleteBusy}>
            Удалить
          </Button>
        </DialogActions>
      </Dialog>

      <Snackbar
        open={!!snack}
        message={snack ?? undefined}
        autoHideDuration={4000}
        onClose={() => setSnack(null)}
      />
    </Box>
  )
}

export default DocumentsRegistryTab
