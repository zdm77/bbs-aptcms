import { useState } from 'react'
import { Box, IconButton, Tooltip, Typography } from '@mui/material'
import {
  KeyboardArrowDown as ArrowDownIcon,
  KeyboardArrowRight as ArrowRightIcon,
  Edit as EditIcon,
  Delete as DeleteIcon,
  ArrowForward as OpenIcon,
} from '@mui/icons-material'
import {
  DEPARTMENT_TYPE_BADGE,
  DEPARTMENT_TYPE_COLOR,
  DEPARTMENT_TYPE_LABELS,
  type DepartmentNode,
} from './types'

interface Props {
  node: DepartmentNode
  selectedId: string | null
  canEdit: boolean
  /** Идентификаторы узлов, подходящих под фильтр поиска. null — фильтр не задан. */
  matchedIds: Set<string> | null
  dragOverId: string | null
  onSelect: (node: DepartmentNode) => void
  onOpen: (node: DepartmentNode) => void
  onDelete: (node: DepartmentNode) => void
  onDropNode: (draggedId: string, targetId: string) => void
  onDragOverNode: (id: string | null) => void
}

function DepartmentTreeNode({
  node,
  selectedId,
  canEdit,
  matchedIds,
  dragOverId,
  onSelect,
  onOpen,
  onDelete,
  onDropNode,
  onDragOverNode,
}: Props) {
  const [expanded, setExpanded] = useState(true)
  const hasChildren = node.children.length > 0
  const selected = selectedId === node.id
  const dimmed = matchedIds !== null && !matchedIds.has(node.id)

  // Удаление запрещено, пока в узле есть сотрудники или вложенные:
  // бэкенд вернёт 409, поэтому гасим кнопку заранее.
  const deletable = node.employeeCount === 0 && !hasChildren

  return (
    <Box>
      <Box
        draggable={canEdit}
        onDragStart={(e) => {
          e.stopPropagation()
          e.dataTransfer.setData('text/plain', node.id)
          e.dataTransfer.effectAllowed = 'move'
        }}
        onDragOver={(e) => {
          if (!canEdit) return
          e.preventDefault()
          e.stopPropagation()
          e.dataTransfer.dropEffect = 'move'
          onDragOverNode(node.id)
        }}
        onDragLeave={(e) => {
          e.stopPropagation()
          onDragOverNode(null)
        }}
        onDrop={(e) => {
          if (!canEdit) return
          e.preventDefault()
          e.stopPropagation()
          const draggedId = e.dataTransfer.getData('text/plain')
          onDragOverNode(null)
          if (draggedId && draggedId !== node.id) onDropNode(draggedId, node.id)
        }}
        onClick={() => onSelect(node)}
        onDoubleClick={() => onOpen(node)}
        sx={{
          display: 'flex',
          alignItems: 'center',
          gap: 1,
          ml: `${(node.depth - 1) * 24}px`,
          px: 1,
          py: 0.75,
          borderRadius: 1,
          cursor: 'pointer',
          opacity: dimmed ? 0.35 : 1,
          bgcolor: selected ? 'action.selected' : 'transparent',
          outline: dragOverId === node.id ? '2px dashed' : 'none',
          outlineColor: 'primary.main',
          '&:hover': { bgcolor: selected ? 'action.selected' : 'action.hover' },
          '&:hover .row-actions': { opacity: 1 },
        }}
      >
        <IconButton
          size="small"
          onClick={(e) => {
            e.stopPropagation()
            setExpanded((v) => !v)
          }}
          sx={{ visibility: hasChildren ? 'visible' : 'hidden', p: 0.25 }}
        >
          {expanded ? <ArrowDownIcon fontSize="small" /> : <ArrowRightIcon fontSize="small" />}
        </IconButton>

        <Tooltip title={DEPARTMENT_TYPE_LABELS[node.deptType] ?? node.deptType}>
          <Box
            sx={{
              width: 22,
              height: 22,
              borderRadius: 0.75,
              flexShrink: 0,
              bgcolor: DEPARTMENT_TYPE_COLOR[node.deptType] ?? '#64748b',
              color: '#fff',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              fontSize: '0.7rem',
              fontWeight: 700,
            }}
          >
            {DEPARTMENT_TYPE_BADGE[node.deptType] ?? '?'}
          </Box>
        </Tooltip>

        <Tooltip title={node.name}>
          <Typography
            variant="body2"
            sx={{
              flex: 1,
              minWidth: 0,
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
              fontWeight: 600,
            }}
          >
            {node.name}
            {node.code && (
              <Typography component="span" variant="caption" color="text.secondary" sx={{ ml: 1 }}>
                {node.code}
              </Typography>
            )}
          </Typography>
        </Tooltip>

        <Tooltip
          title={
            node.subtreeCount === node.employeeCount
              ? 'Сотрудников в подразделении'
              : `Непосредственно ${node.employeeCount}, с вложенными ${node.subtreeCount}`
          }
        >
          <Typography variant="caption" color="text.secondary" sx={{ whiteSpace: 'nowrap' }}>
            {node.subtreeCount} сотр.
          </Typography>
        </Tooltip>

        <Box
          className="row-actions"
          sx={{ display: 'flex', gap: 0.25, opacity: 0, transition: 'opacity 0.15s' }}
          onClick={(e) => e.stopPropagation()}
        >
          <Tooltip title="Открыть карточку">
            <IconButton size="small" onClick={() => onOpen(node)}>
              <OpenIcon fontSize="small" />
            </IconButton>
          </Tooltip>
          {canEdit && (
            <>
              <Tooltip title="Редактировать">
                <IconButton size="small" onClick={() => onOpen(node)}>
                  <EditIcon fontSize="small" />
                </IconButton>
              </Tooltip>
              <Tooltip
                title={
                  deletable
                    ? 'Удалить'
                    : hasChildren
                      ? 'Есть вложенные подразделения'
                      : 'В подразделении есть сотрудники'
                }
              >
                <span>
                  <IconButton
                    size="small"
                    color="error"
                    disabled={!deletable}
                    onClick={() => onDelete(node)}
                  >
                    <DeleteIcon fontSize="small" />
                  </IconButton>
                </span>
              </Tooltip>
            </>
          )}
        </Box>
      </Box>

      {expanded &&
        node.children.map((child) => (
          <DepartmentTreeNode
            key={child.id}
            node={child}
            selectedId={selectedId}
            canEdit={canEdit}
            matchedIds={matchedIds}
            dragOverId={dragOverId}
            onSelect={onSelect}
            onOpen={onOpen}
            onDelete={onDelete}
            onDropNode={onDropNode}
            onDragOverNode={onDragOverNode}
          />
        ))}
    </Box>
  )
}

export default DepartmentTreeNode

