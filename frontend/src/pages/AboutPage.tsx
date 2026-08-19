import { Box, List, ListItem, ListItemText, Typography } from '@mui/material'

const STACK = ['React 18', 'TypeScript', 'Vite', 'React Router', 'Axios']

function AboutPage() {
  return (
    <Box component="section" sx={{ p: 3 }}>
      <Typography variant="h4" component="h1" gutterBottom>
        О проекте
      </Typography>
      <Typography variant="body1" sx={{ mb: 3 }}>
        ББС АСУОП — система управления контентом. Данный frontend является клиентской
        частью приложения и взаимодействует с backend API.
      </Typography>
      <Typography variant="h6" component="h2" gutterBottom>
        Технологический стек
      </Typography>
      <List>
        {STACK.map((item) => (
          <ListItem key={item} disableGutters>
            <ListItemText primary={item} />
          </ListItem>
        ))}
      </List>
    </Box>
  )
}

export default AboutPage