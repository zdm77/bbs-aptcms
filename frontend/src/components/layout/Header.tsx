import { Link, NavLink } from 'react-router-dom'
import { AppBar, Box, Button, Toolbar, Typography } from '@mui/material'

const navItems = [
  { to: '/', label: 'Главная' },
  { to: '/about', label: 'О проекте' },
  { to: '/adminka', label: 'Админка' },
]

function Header() {
  return (
    <AppBar position="static">
      <Toolbar>
        <Typography
          variant="h6"
          component={Link}
          to="/"
          sx={{
            flexGrow: 1,
            textDecoration: 'none',
            color: 'inherit',
          }}
        >
          ББС АСУОП
        </Typography>
        <Box sx={{ display: 'flex', gap: 1 }}>
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.to === '/'}
              style={{ textDecoration: 'none' }}
            >
              {({ isActive }) => (
                <Button
                  sx={{
                    color: '#fff',
                    fontWeight: isActive ? 700 : 400,
                  }}
                >
                  {item.label}
                </Button>
              )}
            </NavLink>
          ))}
        </Box>
      </Toolbar>
    </AppBar>
  )
}

export default Header