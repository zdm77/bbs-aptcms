import React from 'react';
import { Box, Grid, Paper, Typography } from '@mui/material';
import { calculateUsagePercent } from './billing/utils';

interface MetricCardProps {
  title: string;
  value: string | number;
  subtitle?: string;
  used?: number;
  limit?: number;
}

const MetricCard: React.FC<MetricCardProps> = ({ title, value, subtitle, used, limit }) => {
  const percent = (used !== undefined && limit !== undefined) 
    ? calculateUsagePercent(used, limit) 
    : null;

  return (
    <Paper sx={{ p: 3, height: '100%' }}>
      <Typography variant="subtitle2" sx={{ color: 'text.secondary' }} gutterBottom>
        {title}
      </Typography>
      <Typography variant="h4" sx={{ fontWeight: 'bold' }}>
        {value}
      </Typography>
      {subtitle && (
        <Typography variant="caption" sx={{ color: 'text.secondary' }}>
          {subtitle}
        </Typography>
      )}
      {percent !== null && (
        <Box sx={{ mt: 1 }}>
          <Typography variant="caption" sx={{ color: 'text.secondary' }}>
            {percent}% от лимита
          </Typography>
        </Box>
      )}
    </Paper>
  );
};

export const DashboardPage: React.FC = () => {
  return (
    <Box>
      <Typography variant="h5" sx={{ mb: 3 }}>Дашборд</Typography>
      <Grid container spacing={3}>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <MetricCard 
            title="Активные кампании" 
            value={5} 
            subtitle="2 завершаются сегодня"
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <MetricCard 
            title="ИИ-генерации" 
            value="Недоступно"
            used={0}
            limit={0}
            subtitle="На пробном тарифе"
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <MetricCard 
            title="Средний балл" 
            value="78%" 
            subtitle="+2% к прошлому месяцу"
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 3 }}>
          <MetricCard 
            title="Требуют проверки" 
            value={12} 
            subtitle="Открытые ответы"
          />
        </Grid>
      </Grid>
    </Box>
  );
};

export default DashboardPage;
