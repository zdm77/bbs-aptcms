import { Box, Chip, CircularProgress, IconButton, Tooltip, Typography } from '@mui/material'
import { Check as CheckIcon, EditOutlined, DeleteOutlined, LockOutlined } from '@mui/icons-material'
import { NOTE_STATUS_LABELS, type Note, type NoteStatus } from './types'

function fmtDateTime(iso?: string | null): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${d.toLocaleDateString('ru-RU')} ${d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })}`
}

function statusColor(status: NoteStatus): 'default' | 'success' | 'error' {
  return status === 'completed' ? 'success' : status === 'overdue' ? 'error' : 'default'
}

export interface NoteListProps {
  notes: Note[]
  currentUserId: string | undefined
  loading?: boolean
  emptyText?: string
  onComplete: (note: Note) => void
  onEdit: (note: Note) => void
  onDelete: (note: Note) => void
}

export default function NoteList({
  notes,
  currentUserId,
  loading,
  emptyText,
  onComplete,
  onEdit,
  onDelete,
}: NoteListProps) {
  if (loading) {
    return (
      <Box sx={{ display: 'flex', justifyContent: 'center', py: 6 }}>
        <CircularProgress size={28} />
      </Box>
    )
  }
  if (notes.length === 0) {
    return (
      <Typography variant="body2" color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
        {emptyText ?? 'Заметок пока нет'}
      </Typography>
    )
  }

  return (
    <Box>
      {notes.map((n) => {
        const isAuthor = currentUserId != null && currentUserId === n.authorUserId
        const overdue = n.status === 'overdue'
        const done = n.status === 'completed' && !overdue
        return (
          <Box
            key={n.id}
            sx={{
              display: 'flex',
              gap: 2,
              p: 1.5,
              mb: 1,
              borderRadius: 1,
              border: 1,
              borderColor: 'divider',
              bgcolor: overdue ? 'rgba(211,47,47,0.04)' : 'transparent',
              borderLeft: overdue ? 3 : 1,
              borderLeftColor: overdue ? 'error.main' : 'divider',
            }}
          >
            {/* Кружок «Отметить как выполненное» по макету В.1:
            пустое кольцо — активна/просрочена; зелёный с галочкой — выполнена. */}
            {n.status === 'completed' ? (
              <Box
                sx={{
                  width: 22,
                  height: 22,
                  mt: 0.5,
                  flexShrink: 0,
                  borderRadius: '50%',
                  bgcolor: '#4a8f5c',
                  color: '#fff',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                }}
              >
                <CheckIcon sx={{ fontSize: 14 }} />
              </Box>
            ) : (
              <IconButton
                size="small"
                onClick={() => onComplete(n)}
                aria-label="Отметить как выполненное"
                sx={{
                  width: 22,
                  height: 22,
                  mt: 0.5,
                  p: 0,
                  flexShrink: 0,
                  border: '1.5px solid #bbb',
                  color: 'transparent',
                  '&:hover': { borderColor: '#4a8f5c', bgcolor: 'rgba(74,143,92,0.10)', color: '#4a8f5c' },
                }}
              >
                <CheckIcon sx={{ fontSize: 15 }} />
              </IconButton>
            )}

            <Box sx={{ flex: 1, minWidth: 0 }}>
              <Typography
                variant="body2"
                sx={{ mb: 0.5, textDecoration: n.status === 'completed' ? 'line-through' : 'none', color: n.status === 'completed' ? 'text.secondary' : 'text.primary', whiteSpace: 'pre-wrap' }}
              >
                {n.text}
              </Typography>

              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
                {n.employeeName && (
                  <Chip size="small" variant="outlined" label={`Сотрудник: ${n.employeeName}`} />
                )}
                {n.departmentName && (
                  <Chip size="small" variant="outlined" color="success" label={`Подразделение: ${n.departmentName}`} />
                )}
                {n.remindAt ? (
                  <Chip
                    size="small"
                    variant="outlined"
                    color={overdue ? 'error' : 'default'}
                    label={`⏰ ${overdue ? 'Просрочено: ' : 'Напоминание: '}${fmtDateTime(n.remindAt)}`}
                  />
                ) : (
                  <Chip size="small" variant="outlined" label="Без напоминания" />
                )}
                <Chip size="small" label={NOTE_STATUS_LABELS[n.status]} color={statusColor(n.status)} variant={n.status === 'active' ? 'outlined' : 'filled'} />
                <Box sx={{ flex: 1 }} />
                {isAuthor ? (
                  <Box sx={{ display: 'flex', gap: 0.5 }}>
                    <IconButton size="small" onClick={() => onEdit(n)} disabled={done}>
                      <EditOutlined fontSize="small" />
                    </IconButton>
                    <IconButton size="small" color="error" onClick={() => onDelete(n)}>
                      <DeleteOutlined fontSize="small" />
                    </IconButton>
                  </Box>
                ) : (
                  <Tooltip title="Редактировать и удалять может только автор">
                    <LockOutlined fontSize="small" sx={{ color: 'text.disabled' }} />
                  </Tooltip>
                )}
              </Box>

              <Typography variant="caption" color="text.secondary">
                создано {fmtDateTime(n.createdAt)} · автор: {n.authorName || 'кадровик'}
              </Typography>
            </Box>
          </Box>
        )
      })}
    </Box>
  )
}
