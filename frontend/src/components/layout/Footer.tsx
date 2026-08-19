import { Box, Typography } from '@mui/material'

function Footer() {
  const year = new Date().getFullYear()

  return (
    <Box
      component="footer"
      sx={{
        py: 2,
        textAlign: 'center',
        borderTop: '1px solid',
        borderColor: 'divider',
        mt: 'auto',
      }}
    >
      <Typography variant="body2" color="text.secondary">
        © {year} ББС АСУОП
      </Typography>
    </Box>
  )
}

export default Footer