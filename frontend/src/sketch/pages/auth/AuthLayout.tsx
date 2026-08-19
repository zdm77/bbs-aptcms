import { type ReactNode } from 'react'
import { Box, Paper, Typography } from '@mui/material'

/**
 * Общий каркас служебных auth-страниц (подтверждение email, сброс пароля):
 * левая панель с брендом — как на странице входа.
 */
export default function AuthLayout({ children }: { children: ReactNode }) {
  return (
    <Box sx={{ minHeight: '100vh', bgcolor: '#f5f5f5', display: { xs: 'block', md: 'flex' } }}>
      <Box
        sx={{
          flex: '0 0 40%',
          display: { xs: 'none', md: 'flex' },
          flexDirection: 'column',
          alignItems: 'center',
          justifyContent: 'center',
          bgcolor: '#e0e0e0',
          backgroundImage: 'repeating-linear-gradient(45deg, #d5d5d5 0, #d5d5d5 1px, transparent 0, transparent 50%)',
          backgroundSize: '10px 10px',
          p: 4,
        }}
      >
        <Paper elevation={0} sx={{ p: 4, bgcolor: 'transparent', border: '1px solid #999', textAlign: 'center' }}>
          <Box sx={{ width: 80, height: 80, border: '1px solid #999', display: 'flex', alignItems: 'center', justifyContent: 'center', bgcolor: '#fff', mx: 'auto', mb: 2 }}>
            <Typography variant="caption" color="text.secondary" sx={{ textAlign: 'center' }}>LOGO</Typography>
          </Box>
          <Typography variant="h4" color="#333" sx={{ fontWeight: 'bold', textAlign: 'center' }}>АСУОП</Typography>
          <Typography variant="body2" color="#555" sx={{ mt: 1, textAlign: 'center' }}>
            Система обучения и аттестации персонала
          </Typography>
        </Paper>
      </Box>
      <Box sx={{ flex: 1, display: 'flex', alignItems: 'center', justifyContent: 'center', p: 2 }}>
        <Paper elevation={0} sx={{ p: { xs: 2, sm: 4 }, width: '100%', maxWidth: 450, bgcolor: 'transparent' }}>
          {children}
        </Paper>
      </Box>
    </Box>
  )
}