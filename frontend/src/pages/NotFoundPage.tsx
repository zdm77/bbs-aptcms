import { Link } from 'react-router-dom'
import { Box, Button, Stack, Typography } from '@mui/material'

function NotFoundPage() {
  return (
    <Box component="section" sx={{ p: 3, textAlign: 'center' }}>
      <Stack spacing={2} sx={{ alignItems: 'center' }}>
        <Typography variant="h4" component="h1">
          404
        </Typography>
        <Typography variant="body1">Страница не найдена.</Typography>
        <Button component={Link} to="/" variant="contained">
          Вернуться на главную
        </Button>
      </Stack>
    </Box>
  )
}

export default NotFoundPage