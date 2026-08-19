import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Alert,
  Avatar,
  Box,
  Button,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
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
import { Close as CloseIcon } from '@mui/icons-material'
import { errorMessage } from '@/sketch/services/enterprise'
import {
  deleteDepartmentDocument,
  downloadDepartmentDocument,
  fetchDepartmentDetails,
  fetchDepartmentDocuments,
  fileExtFor,
  formatFileSize,
  moveDepartment,
  updateDepartment,
  uploadDepartmentDocument,
  type DepartmentDocument,
} from '@/sketch/services/structure'
import { fetchEmployees } from '@/sketch/services/hr'
import type { EmployeeListItem, EmployeeStatus } from '../employees/types'
import { EMPLOYEE_STATUS_LABELS } from '../employees/types'
import {
  DEPARTMENT_TYPE_BADGE,
  DEPARTMENT_TYPE_COLOR,
  DEPARTMENT_TYPE_LABELS,
  HIERARCHY_LEVELS,
  MAX_DEPTH,
  type DepartmentDetails,
  type DepartmentNode,
  type DepartmentType,
} from './types'

interface Props {
  open: boolean
  departmentId: string | null
  flatNodes: DepartmentNode[]
  canEdit: boolean
  onClose: () => void
  onChanged: () => void
  onDelete: (node: DepartmentNode) => void
}

/** Идентификаторы узла и всего поддерева — недопустимые цели переноса. */
function subtreeIds(root: DepartmentNode, all: DepartmentNode[]): Set<string> {
  const ids = new Set<string>([root.id])
  let grew = true
  while (grew) {
    grew = false
    for (const n of all) {
      if (n.parentId && ids.has(n.parentId) && !ids.has(n.id)) {
        ids.add(n.id)
        grew = true
      }
    }
  }
  return ids
}

/** Заголовок секции на вкладке «Общие данные» (макет Б.3). */
function SectionTitle({ children }: { children: ReactNode }) {
  return (
    <Typography variant="subtitle2" sx={{ pb: 1, borderBottom: 1, borderColor: 'divider' }}>
      {children}
    </Typography>
  )
}

function formatUploadDate(iso: string): string {
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString('ru-RU')
}

function employeeInitials(fullName: string): string {
  return fullName
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p[0])
    .join('')
    .toUpperCase()
}

function statusColor(status: EmployeeStatus): 'success' | 'default' | 'error' {
  return status === 'active' ? 'success' : status === 'archived' ? 'default' : 'error'
}

interface DocumentsBlockProps {
  documents: DepartmentDocument[]
  canEdit: boolean
  uploading: boolean
  onUpload: (file: File) => void
  onDelete: (doc: DepartmentDocument) => void
  onOpen: (doc: DepartmentDocument) => void
}

/** Список прикреплённых документов с загрузкой (п. 4.2.2, макет Б.3). */
export function DocumentsBlock({
  documents,
  canEdit,
  uploading,
  onUpload,
  onDelete,
  onOpen,
}: DocumentsBlockProps) {
  const fileInputRef = useRef<HTMLInputElement>(null)

  return (
    <Box>
      {documents.length === 0 ? (
        <Typography variant="body2" color="text.secondary" sx={{ py: 2 }}>
          Прикреплённых документов пока нет
        </Typography>
      ) : (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1 }}>
          {documents.map((d) => (
            <Box
              key={d.id}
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
                {fileExtFor(d.fileName)}
              </Box>
              <Box sx={{ flex: 1, minWidth: 0 }}>
                <Typography variant="body2" sx={{ fontWeight: 600, wordBreak: 'break-word' }}>
                  {d.fileName}
                </Typography>
                <Typography variant="caption" color="text.secondary">
                  {formatFileSize(d.fileSizeBytes)}
                  {formatUploadDate(d.uploadedAt) ? ` · загружен ${formatUploadDate(d.uploadedAt)}` : ''}
                </Typography>
              </Box>
              <Box sx={{ display: 'flex', gap: 0.5, flexShrink: 0 }}>
                <Button size="small" onClick={() => onOpen(d)}>
                  Открыть
                </Button>
                {canEdit && (
                  <Button size="small" color="error" onClick={() => onDelete(d)}>
                    Удалить
                  </Button>
                )}
              </Box>
            </Box>
          ))}
        </Box>
      )}

      {canEdit && (
        <>
          <Box
            role="button"
            onClick={uploading ? undefined : () => fileInputRef.current?.click()}
            onDragOver={(e) => {
              e.preventDefault()
            }}
            onDrop={(e) => {
              e.preventDefault()
              if (uploading) return
              const file = e.dataTransfer.files?.[0]
              if (file) onUpload(file)
            }}
            sx={{
              mt: 2,
              p: 3,
              border: '1.5px dashed',
              borderColor: 'primary.light',
              borderRadius: 1,
              textAlign: 'center',
              bgcolor: 'action.hover',
              cursor: uploading ? 'default' : 'pointer',
            }}
          >
            <Typography variant="body2" color="text.secondary">
              {uploading ? (
                'Загрузка…'
              ) : (
                <>
                  📎 Перетащите файл сюда или{' '}
                  <Box component="span" sx={{ color: 'primary.main', fontWeight: 700 }}>
                    выберите на компьютере
                  </Box>{' '}
                  — PDF, PNG, JPG до 10 МБ
                </>
              )}
            </Typography>
          </Box>
          <input
            ref={fileInputRef}
            type="file"
            hidden
            accept=".pdf,.png,.jpg,.jpeg"
            onChange={(e) => {
              const file = e.target.files?.[0]
              if (file) onUpload(file)
              e.target.value = ''
            }}
          />
        </>
      )}
    </Box>
  )
}

interface EmployeesPreviewProps {
  employees: EmployeeListItem[]
  onOpenAll: () => void
}

/** Сокращённый список сотрудников подразделения (макет Б.3). */
function EmployeesPreview({ employees, onOpenAll }: EmployeesPreviewProps) {
  const visible = employees.slice(0, 5)
  return (
    <Box>
      {employees.length === 0 ? (
        <Typography variant="body2" color="text.secondary" sx={{ py: 2 }}>
          В подразделении пока нет сотрудников
        </Typography>
      ) : (
        <>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>Сотрудник</TableCell>
                <TableCell>Должность</TableCell>
                <TableCell>Статус</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {visible.map((e) => (
                <TableRow key={e.id} hover>
                  <TableCell>
                    <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                      <Avatar sx={{ width: 26, height: 26, fontSize: '0.7rem' }}>
                        {employeeInitials(e.fullName)}
                      </Avatar>
                      <Box>
                        <Typography variant="body2">{e.fullName}</Typography>
                        <Typography variant="caption" color="text.secondary">
                          таб. № {e.tabNumber}
                        </Typography>
                      </Box>
                    </Box>
                  </TableCell>
                  <TableCell>{e.position}</TableCell>
                  <TableCell>
                    <Chip
                      size="small"
                      variant="outlined"
                      label={EMPLOYEE_STATUS_LABELS[e.status]}
                      color={statusColor(e.status)}
                    />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {employees.length > visible.length && (
            <Typography variant="body2" color="text.secondary" sx={{ p: 2, textAlign: 'center' }}>
              … и ещё {employees.length - visible.length}
            </Typography>
          )}
          <Button size="small" sx={{ mt: 1 }} onClick={onOpenAll}>
            Смотреть всех {employees.length} сотрудников →
          </Button>
        </>
      )}
    </Box>
  )
}

function DepartmentCardDialog({
  open,
  departmentId,
  flatNodes,
  canEdit,
  onClose,
  onChanged,
  onDelete,
}: Props) {
  const navigate = useNavigate()

  const [tab, setTab] = useState(0)
  const [loading, setLoading] = useState(true)
  const [details, setDetails] = useState<DepartmentDetails | null>(null)
  const [employees, setEmployees] = useState<EmployeeListItem[]>([])
  const [documents, setDocuments] = useState<DepartmentDocument[]>([])
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [uploading, setUploading] = useState(false)

  const [name, setName] = useState('')
  const [deptType, setDeptType] = useState<DepartmentType>('department')
  const [parentId, setParentId] = useState('')

  const load = useCallback(async () => {
    if (!departmentId) return
    setLoading(true)
    setError(null)
    try {
      const d = await fetchDepartmentDetails(departmentId)
      setDetails(d)
      setName(d.name)
      setDeptType(d.deptType)
      setParentId(d.parentId ?? '')

      const [list, docs] = await Promise.all([
        fetchEmployees({ departmentId, pageSize: 100 }),
        fetchDepartmentDocuments(departmentId),
      ])
      setEmployees(list.items)
      setDocuments(docs)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить карточку подразделения'))
    } finally {
      setLoading(false)
    }
  }, [departmentId])

  useEffect(() => {
    if (open) {
      setTab(0)
      void load()
    }
  }, [open, load])

  const node = useMemo(
    () => flatNodes.find((n) => n.id === departmentId) ?? null,
    [flatNodes, departmentId],
  )

  const parentOptions = useMemo(() => {
    if (!node) return flatNodes
    const forbidden = subtreeIds(node, flatNodes)
    return flatNodes.filter((n) => !forbidden.has(n.id) && n.depth < MAX_DEPTH)
  }, [flatNodes, node])

  const dirty =
    !!details &&
    (name !== details.name ||
      deptType !== details.deptType ||
      parentId !== (details.parentId ?? ''))

  const handleSave = async () => {
    if (!details) return
    setSaving(true)
    setError(null)
    try {
      if (name !== details.name || deptType !== details.deptType) {
        await updateDepartment(details.id, { name: name.trim(), deptType })
      }
      if (parentId !== (details.parentId ?? '')) {
        await moveDepartment(details.id, parentId || null)
      }
      onChanged()
      onClose()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось сохранить изменения'))
    } finally {
      setSaving(false)
    }
  }

  const handleUploadFile = async (file: File) => {
    if (!departmentId) return
    setUploading(true)
    setError(null)
    try {
      await uploadDepartmentDocument(departmentId, file)
      setDocuments(await fetchDepartmentDocuments(departmentId))
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить файл'))
    } finally {
      setUploading(false)
    }
  }

  const handleOpenDocument = async (doc: DepartmentDocument) => {
    if (!departmentId) return
    try {
      const blob = await downloadDepartmentDocument(departmentId, doc.id)
      const url = URL.createObjectURL(blob)
      window.open(url, '_blank')
      setTimeout(() => URL.revokeObjectURL(url), 15000)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось открыть документ'))
    }
  }

  const handleDeleteDocument = async (doc: DepartmentDocument) => {
    if (!departmentId) return
    if (!window.confirm(`Удалить документ «${doc.fileName}»?`)) return
    setError(null)
    try {
      await deleteDepartmentDocument(departmentId, doc.id)
      setDocuments((prev) => prev.filter((x) => x.id !== doc.id))
    } catch (err) {
      setError(errorMessage(err, 'Не удалось удалить документ'))
    }
  }

  const openAllEmployees = () => {
    if (details) navigate(`/sketch/employees?departmentId=${details.id}`)
  }

  const docBlockProps = {
    documents,
    canEdit,
    uploading,
    onUpload: handleUploadFile,
    onDelete: handleDeleteDocument,
    onOpen: handleOpenDocument,
  }

  const deletable = !!details && details.employeeCount === 0 && details.childCount === 0

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="md">
      {loading || !details ? (
        <DialogContent sx={{ display: 'flex', justifyContent: 'center', py: 8 }}>
          {error ? <Alert severity="error">{error}</Alert> : <CircularProgress />}
        </DialogContent>
      ) : (
        <>
          <DialogTitle sx={{ display: 'flex', alignItems: 'flex-start', gap: 1.5, pb: 1 }}>
            <Box
              sx={{
                width: 32,
                height: 32,
                borderRadius: 1,
                mt: 0.25,
                bgcolor: DEPARTMENT_TYPE_COLOR[details.deptType] ?? '#64748b',
                color: '#fff',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                fontWeight: 700,
              }}
            >
              {DEPARTMENT_TYPE_BADGE[details.deptType] ?? '?'}
            </Box>
            <Box sx={{ flex: 1, minWidth: 0 }}>
              <Typography variant="h6" sx={{ fontWeight: 700 }}>
                {details.name}
              </Typography>
              <Typography variant="caption" color="text.secondary">
                {details.path.join(' → ')}
              </Typography>
            </Box>
            <IconButton size="small" onClick={onClose}>
              <CloseIcon fontSize="small" />
            </IconButton>
          </DialogTitle>

          <Tabs value={tab} onChange={(_, v) => setTab(v)} sx={{ px: 3, borderBottom: 1, borderColor: 'divider' }}>
            <Tab label="Общие данные" />
            <Tab label="Документы" />
            <Tab label={`Сотрудники (${employees.length})`} />
          </Tabs>

          <DialogContent sx={{ minHeight: 380 }}>
            {error && (
              <Alert severity="error" sx={{ mb: 2 }}>
                {error}
              </Alert>
            )}

            {tab === 0 && (
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5, pt: 1 }}>
                <SectionTitle>Параметры подразделения</SectionTitle>

                <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2.5 }}>
                  <TextField
                    fullWidth
                    required
                    size="small"
                    label="Название подразделения"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    disabled={!canEdit}
                  />

                  <FormControl fullWidth size="small" disabled={!canEdit}>
                    <InputLabel>Родительское подразделение</InputLabel>
                    <Select
                      value={parentId}
                      label="Родительское подразделение"
                      onChange={(e) => setParentId(e.target.value)}
                    >
                      <MenuItem value="">— верхний уровень —</MenuItem>
                      {parentOptions.map((n) => (
                        <MenuItem key={n.id} value={n.id}>
                          {'\u00A0'.repeat((n.depth - 1) * 3)}
                          {n.name}
                        </MenuItem>
                      ))}
                    </Select>
                  </FormControl>

                  <FormControl fullWidth size="small" disabled={!canEdit}>
                    <InputLabel>Уровень иерархии</InputLabel>
                    <Select
                      value={deptType}
                      label="Уровень иерархии"
                      onChange={(e) => setDeptType(e.target.value as DepartmentType)}
                    >
                      {HIERARCHY_LEVELS.flatMap((l) =>
                        l.types.map((t) => (
                          <MenuItem key={t} value={t}>
                            {l.level} — {DEPARTMENT_TYPE_LABELS[t]}
                          </MenuItem>
                        )),
                      )}
                    </Select>
                  </FormControl>

                  <TextField
                    fullWidth
                    size="small"
                    label="Руководитель подразделения (только просмотр)"
                    value={details.headName || details.headEmail || 'Не назначен'}
                    disabled
                    helperText="Назначается в разделе «Профиль предприятия» → «Пользователи и роли» (п. 4.2.1)"
                  />
                </Box>

                <SectionTitle>Прикреплённые документы</SectionTitle>
                <DocumentsBlock {...docBlockProps} />

                <SectionTitle>Сотрудники подразделения</SectionTitle>
                <EmployeesPreview employees={employees} onOpenAll={openAllEmployees} />
              </Box>
            )}

            {tab === 1 && (
              <Box sx={{ pt: 2 }}>
                <DocumentsBlock {...docBlockProps} />
              </Box>
            )}

            {tab === 2 && (
              <Box sx={{ pt: 1 }}>
                {employees.length === 0 ? (
                  <Typography variant="body2" color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
                    В подразделении пока нет сотрудников
                  </Typography>
                ) : (
                  <>
                    <Table size="small">
                      <TableHead>
                        <TableRow>
                          <TableCell>Сотрудник</TableCell>
                          <TableCell>Должность</TableCell>
                          <TableCell>Статус</TableCell>
                        </TableRow>
                      </TableHead>
                      <TableBody>
                        {employees.map((e) => (
                          <TableRow key={e.id} hover>
                            <TableCell>
                              <Typography variant="body2">{e.fullName}</Typography>
                              <Typography variant="caption" color="text.secondary">
                                таб. № {e.tabNumber}
                              </Typography>
                            </TableCell>
                            <TableCell>{e.position}</TableCell>
                            <TableCell>
                              <Chip
                                size="small"
                                variant="outlined"
                                label={EMPLOYEE_STATUS_LABELS[e.status]}
                                color={statusColor(e.status)}
                              />
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                    <Button size="small" sx={{ mt: 2 }} onClick={openAllEmployees}>
                      Открыть в реестре сотрудников →
                    </Button>
                  </>
                )}
              </Box>
            )}
          </DialogContent>

          <DialogActions sx={{ px: 3, pb: 2, justifyContent: 'space-between' }}>
            <Box>
              {canEdit && node && (
                <Button
                  color="error"
                  size="small"
                  disabled={!deletable}
                  onClick={() => onDelete(node)}
                >
                  Удалить подразделение
                </Button>
              )}
              {canEdit && !deletable && (
                <Typography variant="caption" color="text.secondary" sx={{ ml: 1 }}>
                  {details.childCount > 0
                    ? 'есть вложенные подразделения'
                    : 'в подразделении есть сотрудники'}
                </Typography>
              )}
            </Box>
            <Box sx={{ display: 'flex', gap: 1 }}>
              <Button onClick={onClose} disabled={saving}>
                Отменить
              </Button>
              {canEdit && (
                <Button
                  variant="contained"
                  onClick={handleSave}
                  disabled={saving || !dirty || !name.trim()}
                >
                  Сохранить изменения
                </Button>
              )}
            </Box>
          </DialogActions>
        </>
      )}
    </Dialog>
  )
}

export default DepartmentCardDialog