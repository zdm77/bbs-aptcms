import { Box, Typography } from '@mui/material'

/**
 * Живой чек-лист требований к сложности пароля (по auth.ValidatePassword):
 * не менее 6 символов, хотя бы одна буква, хотя бы одна цифра.
 * Пункты обновляются сразу при вводе.
 */
interface Props {
  password: string
}

export default function PasswordRequirements({ password }: Props) {
  const items = [
    { label: 'Не менее 6 символов', ok: password.length >= 6 },
    { label: 'Хотя бы одна буква', ok: /[\p{L}]/u.test(password) },
    { label: 'Хотя бы одна цифра', ok: /[0-9]/.test(password) },
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.25, mt: 0.5 }}>
      {items.map((it) => (
        <Typography
          key={it.label}
          variant="caption"
          sx={{
            display: 'block',
            color: it.ok ? 'success.main' : 'text.disabled',
          }}
        >
          {it.ok ? '✓ ' : '• '}
          {it.label}
        </Typography>
      ))}
    </Box>
  )
}