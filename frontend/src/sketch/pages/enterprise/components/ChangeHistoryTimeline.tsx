import { Box, Chip, Paper, Typography } from '@mui/material'
import { BANK_FIELD_LABELS, type BankHistoryEntry } from '../types'

interface Props {
  history: BankHistoryEntry[]
}

function formatMoment(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${d.toLocaleDateString('ru-RU')}, ${d.toLocaleTimeString('ru-RU', {
    hour: '2-digit',
    minute: '2-digit',
  })}`
}

const ROLE_SHORT: Record<string, string> = {
  enterprise_admin: 'Администратор предприятия',
  hr_specialist: 'Кадровик',
  department_head: 'Руководитель подразделения',
}

/**
 * История изменений банковских реквизитов (п. 4.2.1, 4.2.13).
 * Записи приходят по одной на каждое изменённое поле.
 */
function ChangeHistoryTimeline({ history }: Props) {
  return (
    <Box sx={{ mt: 2 }}>
      <Typography variant="h6" gutterBottom>
        История изменений
      </Typography>

      {history.length === 0 ? (
        <Typography variant="body2" color="text.secondary">
          Изменений пока не было.
        </Typography>
      ) : (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: 1.5 }}>
          {history.map((h) => {
            const isCreation = h.field === '__created__'
            return (
              <Paper key={h.id} variant="outlined" sx={{ p: 2 }}>
                <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2, flexWrap: 'wrap' }}>
                  <Typography variant="body2" sx={{ fontWeight: 600 }}>
                    {isCreation
                      ? 'Первичное заполнение реквизитов'
                      : `Изменено поле «${BANK_FIELD_LABELS[h.field] ?? h.field}»`}
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    {formatMoment(h.changedAt)}
                  </Typography>
                </Box>

                {!isCreation && (
                  <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mt: 1, flexWrap: 'wrap' }}>
                    <Chip
                      label={h.oldValue || 'не заполнено'}
                      size="small"
                      variant="outlined"
                      sx={{ textDecoration: 'line-through', opacity: 0.7 }}
                    />
                    <Typography variant="caption" color="text.secondary">
                      →
                    </Typography>
                    <Chip label={h.newValue || 'не заполнено'} size="small" color="primary" variant="outlined" />
                  </Box>
                )}

                <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 1 }}>
                  {h.user}
                  {h.role ? ` · ${ROLE_SHORT[h.role] ?? h.role}` : ''}
                </Typography>
              </Paper>
            )
          })}
        </Box>
      )}
    </Box>
  )
}

export default ChangeHistoryTimeline
