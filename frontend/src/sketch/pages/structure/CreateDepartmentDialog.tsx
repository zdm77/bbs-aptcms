import { useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Box,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  InputLabel,
  MenuItem,
  Select,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from '@mui/material'
import { errorMessage } from '@/sketch/services/enterprise'
import { createDepartment } from '@/sketch/services/structure'
import {
  DEPARTMENT_TYPE_LABELS,
  HIERARCHY_LEVELS,
  MAX_DEPTH,
  defaultTypeForDepth,
  type DepartmentNode,
  type DepartmentType,
} from './types'

interface Props {
  open: boolean
  /** Предвыбранный родитель (при вызове из узла дерева). */
  parent: DepartmentNode | null
  flatNodes: DepartmentNode[]
  onClose: () => void
  onCreated: () => void
}

function CreateDepartmentDialog({ open, parent, flatNodes, onClose, onCreated }: Props) {
  const [name, setName] = useState('')
  const [parentId, setParentId] = useState('')
  const [level, setLevel] = useState(1)
  const [deptType, setDeptType] = useState<DepartmentType>('workshop')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const parentNode = useMemo(
    () => flatNodes.find((n) => n.id === parentId) ?? null,
    [flatNodes, parentId],
  )

  // Глубина будущего узла: на единицу больше родительской.
  const depth = parentNode ? parentNode.depth + 1 : 1

  useEffect(() => {
    if (!open) return
    setName('')
    setError(null)
    setParentId(parent?.id ?? '')
  }, [open, parent])

  // Уровень подставляется по родителю, но остаётся доступным для правки —
  // как указано в макете.
  useEffect(() => {
    setLevel(Math.min(depth, HIERARCHY_LEVELS.length))
    setDeptType(defaultTypeForDepth(depth))
  }, [depth])

  const levelDef = HIERARCHY_LEVELS.find((l) => l.level === level)
  const tooDeep = depth > MAX_DEPTH

  const handleLevel = (value: number | null) => {
    if (value === null) return
    setLevel(value)
    const def = HIERARCHY_LEVELS.find((l) => l.level === value)
    if (def) setDeptType(def.types[0])
  }

  const handleSubmit = async () => {
    setSaving(true)
    setError(null)
    try {
      await createDepartment({
        name: name.trim(),
        parentId: parentId || null,
        deptType,
      })
      onCreated()
      onClose()
    } catch (err) {
      setError(errorMessage(err, 'Не удалось создать подразделение'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle sx={{ pb: 0.5 }}>
        Новое подразделение
        <Typography variant="body2" color="text.secondary">
          Добавление узла в дерево оргструктуры
        </Typography>
      </DialogTitle>

      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: 2.5, pt: 2 }}>
        {error && <Alert severity="error">{error}</Alert>}

        <TextField
          autoFocus
          fullWidth
          required
          size="small"
          label="Название подразделения"
          placeholder="Например: Участок сборки №2"
          value={name}
          sx={{ mt: 1 }}
          onChange={(e) => setName(e.target.value)}
        />

        <Box>
          <FormControl fullWidth size="small">
            <InputLabel>Родительское подразделение</InputLabel>
            <Select
              value={parentId}
              label="Родительское подразделение"
              onChange={(e) => setParentId(e.target.value)}
            >
              <MenuItem value="">— не выбрано —</MenuItem>
              {flatNodes
                .filter((n) => n.depth < MAX_DEPTH)
                .map((n) => (
                  <MenuItem key={n.id} value={n.id}>
                    {'\u00A0'.repeat((n.depth - 1) * 3)}
                    {n.name}
                  </MenuItem>
                ))}
            </Select>
          </FormControl>
          <Typography variant="caption" color="text.secondary">
            Оставьте пустым, чтобы создать подразделение верхнего уровня
          </Typography>
        </Box>

        <Box>
          <Typography variant="body2" sx={{ mb: 1 }}>
            Уровень иерархии
          </Typography>
          <ToggleButtonGroup
            exclusive
            size="small"
            value={level}
            onChange={(_, v) => handleLevel(v)}
            sx={{ flexWrap: 'wrap' }}
          >
            {HIERARCHY_LEVELS.map((l) => (
              <ToggleButton key={l.level} value={l.level} sx={{ textTransform: 'none', px: 2 }}>
                {l.level} — {l.label}
              </ToggleButton>
            ))}
          </ToggleButtonGroup>
          <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.5 }}>
            Определяется автоматически по выбранному родителю, можно скорректировать вручную
          </Typography>

          {/* Третий уровень объединяет два типа — уточняем, какой именно. */}
          {levelDef && levelDef.types.length > 1 && (
            <FormControl size="small" sx={{ mt: 1.5, minWidth: 200 }}>
              <InputLabel>Тип</InputLabel>
              <Select
                value={deptType}
                label="Тип"
                onChange={(e) => setDeptType(e.target.value as DepartmentType)}
              >
                {levelDef.types.map((t) => (
                  <MenuItem key={t} value={t}>
                    {DEPARTMENT_TYPE_LABELS[t]}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          )}
        </Box>

        {tooDeep && (
          <Alert severity="warning">
            Достигнут предел вложенности — {MAX_DEPTH} уровней. Выберите другого родителя.
          </Alert>
        )}

        <Alert severity="info" icon={false}>
          После создания подразделения можно будет прикрепить документы и перевести в него
          сотрудников. Руководитель подразделения здесь не назначается: он задаётся при
          выдаче роли «Руководитель подразделения» в разделе «Пользователи и роли» (п. 4.2.1).
        </Alert>
      </DialogContent>

      <DialogActions sx={{ px: 3, pb: 2 }}>
        <Button onClick={onClose} disabled={saving}>
          Отменить
        </Button>
        <Button
          variant="contained"
          onClick={handleSubmit}
          disabled={saving || !name.trim() || tooDeep}
        >
          Создать подразделение
        </Button>
      </DialogActions>
    </Dialog>
  )
}

export default CreateDepartmentDialog
