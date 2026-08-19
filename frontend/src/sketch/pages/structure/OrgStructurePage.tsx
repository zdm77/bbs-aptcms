import { useCallback, useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Alert,
  Avatar,
  Box,
  Button,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogContentText,
  DialogTitle,
  Divider,
  InputAdornment,
  Link,
  Paper,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material'
import {
  Add as AddIcon,
  Search as SearchIcon,
  UploadFile as UploadFileIcon,
} from '@mui/icons-material'
import { useAuth } from '@/sketch/context/AuthContext'
import { errorMessage } from '@/sketch/services/enterprise'
import {
  deleteDepartment,
  deleteDepartmentDocument,
  downloadDepartmentDocument,
  fetchDepartmentDocuments,
  fetchTree,
  moveDepartment,
  uploadDepartmentDocument,
  type DepartmentDocument,
} from '@/sketch/services/structure'
import { fetchEmployees } from '@/sketch/services/hr'
import type { EmployeeListItem } from '../employees/types'
import DepartmentTreeNode from './DepartmentTreeNode'
import CreateDepartmentDialog from './CreateDepartmentDialog'
import DepartmentCardDialog, { DocumentsBlock } from './DepartmentCardDialog'
import { DEPARTMENT_TYPE_LABELS, type DepartmentNode } from './types'

/** Разворачивает дерево в плоский список. */
function flatten(nodes: DepartmentNode[], acc: DepartmentNode[] = []): DepartmentNode[] {
  for (const n of nodes) {
    acc.push(n)
    flatten(n.children, acc)
  }
  return acc
}

function OrgStructurePage() {
  const navigate = useNavigate()
  const { user } = useAuth()
  const canEdit = user?.role === 'enterprise_admin' || user?.role === 'hr_specialist'

  const [tree, setTree] = useState<DepartmentNode[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [search, setSearch] = useState('')

const [selected, setSelected] = useState<DepartmentNode | null>(null)
  const [topEmployees, setTopEmployees] = useState<EmployeeListItem[]>([])
  const [documents, setDocuments] = useState<DepartmentDocument[]>([])
  const [docLoading, setDocLoading] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [docError, setDocError] = useState<string | null>(null)

  const [createFor, setCreateFor] = useState<DepartmentNode | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [cardId, setCardId] = useState<string | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<DepartmentNode | null>(null)
  const [busy, setBusy] = useState(false)
  const [dragOverId, setDragOverId] = useState<string | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const data = await fetchTree()
      setTree(data)
      setSelected((prev) => (prev ? flatten(data).find((n) => n.id === prev.id) ?? null : null))
    } catch (err) {
      setError(errorMessage(err, 'Не удалось загрузить оргструктуру'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  // Топ-3 сотрудника выбранного подразделения для краткой карточки.
  useEffect(() => {
    if (!selected) {
      setTopEmployees([])
      return
    }
    let cancelled = false
    fetchEmployees({ departmentId: selected.id, pageSize: 3, status: 'active' })
      .then((r) => {
        if (!cancelled) setTopEmployees(r.items)
      })
      .catch(() => {
        if (!cancelled) setTopEmployees([])
      })
    return () => {
      cancelled = true
    }
  }, [selected])

const flat = useMemo(() => flatten(tree), [tree])

  // Документы выбранного подразделения для краткой карточки (п. 4.2.2).
  useEffect(() => {
    if (!selected) {
      setDocuments([])
      setDocLoading(false)
      return
    }
    let cancelled = false
    setDocLoading(true)
    fetchDepartmentDocuments(selected.id)
      .then((d) => {
        if (!cancelled) setDocuments(d)
      })
      .catch((err) => {
        if (!cancelled) setDocError(errorMessage(err, 'Не удалось загрузить документы'))
      })
      .finally(() => {
        if (!cancelled) setDocLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [selected])

  const handleUploadFile = async (file: File) => {
    if (!selected) return
    setUploading(true)
    setDocError(null)
    try {
      await uploadDepartmentDocument(selected.id, file)
      setDocuments(await fetchDepartmentDocuments(selected.id))
    } catch (err) {
      setDocError(errorMessage(err, 'Не удалось загрузить файл'))
    } finally {
      setUploading(false)
    }
  }

  const handleOpenDocument = async (doc: DepartmentDocument) => {
    if (!selected) return
    try {
      const blob = await downloadDepartmentDocument(selected.id, doc.id)
      const url = URL.createObjectURL(blob)
      window.open(url, '_blank')
      setTimeout(() => URL.revokeObjectURL(url), 15000)
    } catch (err) {
      setDocError(errorMessage(err, 'Не удалось открыть документ'))
    }
  }

  const handleDeleteDocument = async (doc: DepartmentDocument) => {
    if (!selected) return
    if (!window.confirm(`Удалить документ «${doc.fileName}»?`)) return
    setDocError(null)
    try {
      await deleteDepartmentDocument(selected.id, doc.id)
      setDocuments((prev) => prev.filter((x) => x.id !== doc.id))
    } catch (err) {
      setDocError(errorMessage(err, 'Не удалось удалить документ'))
    }
  }

  // Поиск подсвечивает совпавшие узлы и их предков, остальные приглушаются.
  const matchedIds = useMemo(() => {
    const q = search.trim().toLowerCase()
    if (!q) return null
    const byId = new Map(flat.map((n) => [n.id, n]))
    const ids = new Set<string>()
    for (const n of flat) {
      if (!n.name.toLowerCase().includes(q) && !(n.code ?? '').toLowerCase().includes(q)) continue
      ids.add(n.id)
      let cur = n.parentId ? byId.get(n.parentId) : undefined
      while (cur) {
        ids.add(cur.id)
        cur = cur.parentId ? byId.get(cur.parentId) : undefined
      }
    }
    return ids
  }, [flat, search])

  const handleDrop = async (draggedId: string, targetId: string) => {
    setBusy(true)
    setError(null)
    setNotice(null)
    try {
      await moveDepartment(draggedId, targetId)
      setNotice('Подразделение перемещено')
      await load()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось переместить подразделение'))
    } finally {
      setBusy(false)
    }
  }

  const handleDelete = async () => {
    if (!deleteTarget) return
    setBusy(true)
    setError(null)
    try {
      await deleteDepartment(deleteTarget.id)
      setNotice('Подразделение удалено')
      if (selected?.id === deleteTarget.id) setSelected(null)
      if (cardId === deleteTarget.id) setCardId(null)
      setDeleteTarget(null)
      await load()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось удалить подразделение'))
    } finally {
      setBusy(false)
    }
  }

  const parentName = useMemo(() => {
    if (!selected?.parentId) return '— (верхний уровень)'
    return flat.find((n) => n.id === selected.parentId)?.name ?? '—'
  }, [flat, selected])

  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', p: 6 }}>
        <CircularProgress />
      </Box>
    )
  }

  return (
    <Box>
      <Box
        sx={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'flex-start',
          gap: 2,
          flexWrap: 'wrap',
          mb: 2,
        }}
      >
        <Box>
          <Typography variant="h4" sx={{ fontWeight: 700 }}>
            Организационная структура
          </Typography>
          <Typography variant="body2" color="text.secondary">
            Иерархия подразделений предприятия
            {user?.enterprise_name ? ` — ${user.enterprise_name}` : ''}
          </Typography>
        </Box>
        {canEdit && (
          <Box sx={{ display: 'flex', gap: 1 }}>
            <Tooltip title="Массовый импорт оргструктуры (п. 4.2.2) пока не реализован">
              <span>
                <Button variant="outlined" startIcon={<UploadFileIcon />} disabled>
                  Импорт из файла
                </Button>
              </span>
            </Tooltip>
            <Button
              variant="contained"
              startIcon={<AddIcon />}
              sx={{ fontWeight: 700 }}
              onClick={() => {
                setCreateFor(null)
                setCreateOpen(true)
              }}
            >
              Добавить подразделение
            </Button>
          </Box>
        )}
      </Box>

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
        placeholder="Поиск подразделения…"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        sx={{ mb: 2, width: 320 }}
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

      {/* Сетка по ТЗ (п. 4.2.2): слева дерево, справа карточка подразделения */}
      <Box
        sx={{
          display: 'grid',
          gridTemplateColumns: { xs: '1fr', md: '1.7fr 1fr' },
          gap: 2,
          alignItems: 'start',
        }}
      >
        {/* Левая колонка — дерево */}
        <Paper variant="outlined" sx={{ p: 2, opacity: busy ? 0.6 : 1 }}>
          <Box sx={{ mb: 1 }}>
            <Typography variant="subtitle2">Дерево подразделений</Typography>
            <Typography variant="caption" color="text.secondary">
              цех → участок → бригада / отдел → сектор
              {canEdit && ' · перетащите узел мышью, чтобы переместить'}
            </Typography>
          </Box>

          {tree.length === 0 ? (
            <Box sx={{ p: 4, textAlign: 'center' }}>
              <Typography variant="body2" color="text.secondary">
                Подразделений пока нет
              </Typography>
            </Box>
          ) : (
            tree.map((node) => (
              <DepartmentTreeNode
                key={node.id}
                node={node}
                selectedId={selected?.id ?? null}
                canEdit={canEdit}
                matchedIds={matchedIds}
                dragOverId={dragOverId}
                onSelect={setSelected}
                onOpen={(n) => setCardId(n.id)}
                onDelete={setDeleteTarget}
                onDropNode={handleDrop}
                onDragOverNode={setDragOverId}
              />
            ))
          )}
        </Paper>

        {/* Правая колонка — краткая карточка выбранного узла */}
        <Paper variant="outlined" sx={{ p: 2 }}>
          {selected ? (
            <>
              <Box
                sx={{ display: 'flex', justifyContent: 'space-between', gap: 2, flexWrap: 'wrap' }}
              >
                <Box>
                  <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>
                    {selected.name}
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    Карточка подразделения — краткий просмотр
                  </Typography>
                </Box>
                <Link
                  component="button"
                  underline="hover"
                  onClick={() => setCardId(selected.id)}
                  sx={{ fontWeight: 700, fontSize: 14, color: 'primary.main', whiteSpace: 'nowrap', cursor: 'pointer' }}
                >
                  Открыть полную карточку →
                </Link>
              </Box>

              <Divider sx={{ my: 1.5 }} />

              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
                <Field
                  label="Тип подразделения"
                  value={DEPARTMENT_TYPE_LABELS[selected.deptType]}
                />
                <Field label="Родительское подразделение" value={parentName} />
                <Field
                  label="Сотрудников в подразделении (с учётом вложенных)"
                  value={String(selected.subtreeCount)}
                />
                <Field
                  label="Руководитель подразделения"
                  value={selected.headName || selected.headEmail || 'Не назначен'}
hint="роль назначается в «Пользователи и роли»"
                />
              </Box>

              <Divider sx={{ my: 1.5 }} />

              <Typography variant="caption" color="text.secondary" sx={{ textTransform: 'uppercase' }}>
                Прикреплённые документы
              </Typography>
              {docError && (
                <Alert severity="error" sx={{ mt: 1 }}>
                  {docError}
                </Alert>
              )}
              <Box sx={{ mt: 1 }}>
                {docLoading && documents.length === 0 ? (
                  <Typography variant="body2" color="text.secondary">
                    Загрузка документов…
                  </Typography>
                ) : (
                  <DocumentsBlock
                    documents={documents}
                    canEdit={canEdit}
                    uploading={uploading}
                    onUpload={handleUploadFile}
                    onDelete={handleDeleteDocument}
                    onOpen={handleOpenDocument}
                  />
                )}
              </Box>

              <Divider sx={{ my: 1.5 }} />

              <Typography variant="caption" color="text.secondary" sx={{ textTransform: 'uppercase' }}>
                Сотрудники (топ-3)
              </Typography>
              {topEmployees.length === 0 ? (
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                  Нет активных сотрудников
                </Typography>
              ) : (
                <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1, mt: 1 }}>
                  {topEmployees.map((e) => (
                    <Box key={e.id} sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
                      <Avatar sx={{ width: 26, height: 26, fontSize: '0.7rem' }}>
                        {e.fullName.split(/\s+/).slice(0, 2).map((p) => p[0]).join('')}
                      </Avatar>
                      <Typography variant="body2">
                        {e.fullName}
                        <Typography component="span" variant="caption" color="text.secondary">
                          {' '}
                          — {e.position}
                        </Typography>
                      </Typography>
                    </Box>
                  ))}
                </Box>
              )}
              <Link
                component="button"
                underline="hover"
                onClick={() => navigate(`/sketch/employees?departmentId=${selected.id}`)}
                sx={{
                  mt: 1,
                  display: 'block',
                  fontWeight: 700,
                  fontSize: 14,
                  color: 'primary.main',
                  cursor: 'pointer',
                  textAlign: 'left',
                }}
              >
                Смотреть всех: {selected.employeeCount} сотрудников →
              </Link>
            </>
          ) : (
            <Box sx={{ p: 3, textAlign: 'center' }}>
              <Typography variant="body2" color="text.secondary">
                Выберите подразделение в дереве, чтобы увидеть его карточку
              </Typography>
            </Box>
          )}
        </Paper>
      </Box>

      <CreateDepartmentDialog
        open={createOpen}
        parent={createFor}
        flatNodes={flat}
        onClose={() => setCreateOpen(false)}
        onCreated={() => {
          setNotice('Подразделение создано')
          void load()
        }}
      />

      <DepartmentCardDialog
        open={!!cardId}
        departmentId={cardId}
        flatNodes={flat}
        canEdit={canEdit}
        onClose={() => setCardId(null)}
        onChanged={() => {
          setNotice('Изменения сохранены')
          void load()
        }}
        onDelete={(n) => {
          setCardId(null)
          setDeleteTarget(n)
        }}
      />

      <Dialog open={!!deleteTarget} onClose={() => setDeleteTarget(null)} fullWidth maxWidth="xs">
        <DialogTitle>Удалить подразделение?</DialogTitle>
        <DialogContent>
          <DialogContentText>
            Подразделение «{deleteTarget?.name}» будет удалено безвозвратно. Запись об
            операции сохранится в журнале.
          </DialogContentText>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteTarget(null)} disabled={busy}>
            Отмена
          </Button>
          <Button color="error" variant="contained" onClick={handleDelete} disabled={busy}>
            Удалить
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}

function Field({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <Box>
      <Typography variant="caption" color="text.secondary" sx={{ textTransform: 'uppercase' }}>
        {label}
      </Typography>
      <Typography variant="body2" sx={{ fontWeight: 600, color: 'text.primary' }}>
        {value}
        {hint && (
          <Typography component="span" variant="caption" color="text.secondary" sx={{ fontWeight: 400 }}>
            {' '}
            ({hint})
          </Typography>
        )}
      </Typography>
    </Box>
  )
}

export default OrgStructurePage
