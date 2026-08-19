import { Alert, Box, Paper, Typography } from '@mui/material'

/**
 * Универсальная страница-заглушка для модулей наброска,
 * реализация которых запланирована на следующих этапах.
 */
export interface PlaceholderPageProps {
  title: string
  description?: string
}

function PlaceholderPage({ title, description }: PlaceholderPageProps) {
  return (
    <Box>
      <Typography variant="h4" component="h1" gutterBottom>
        {title}
      </Typography>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 3 }}>
        {description ?? `Модуль «${title}» будет наполнен на последующих этапах наброска.`}
      </Typography>
      <Paper sx={{ p: 4 }}>
        <Alert severity="info">
          Это заглушка наброска. Здесь пока нет мок-данных — модуль запланирован
          в следующем этапе.
        </Alert>
      </Paper>
    </Box>
  )
}

export default PlaceholderPage