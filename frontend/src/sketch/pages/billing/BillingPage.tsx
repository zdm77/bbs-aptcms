import React, { useEffect, useState } from 'react';
import { Box, Tab, Tabs, Typography } from '@mui/material';
import TariffPlanTab from './tabs/TariffPlanTab';
import DocumentsRegistryTab from './tabs/DocumentsRegistryTab';
import { fetchProfile } from '@/sketch/services/enterprise';

const BillingPage: React.FC = () => {
  const [tab, setTab] = useState(0);
  const [enterpriseName, setEnterpriseName] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    fetchProfile()
      .then((profile) => {
        if (!cancelled && profile.name) setEnterpriseName(profile.name);
      })
      .catch(() => {
        // Название — справочная подпись; при недоступности профиля страница работает
      });
    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <Box>
      <Typography variant="h5" sx={{ fontWeight: 700 }}>
        Тариф и биллинг
      </Typography>
      <Typography variant="body2" sx={{ color: 'text.secondary', mb: 2 }}>
        Текущий тариф, использование и смена плана
        {enterpriseName ? ` — ${enterpriseName}` : ''}
      </Typography>

      <Tabs
        value={tab}
        onChange={(_, v) => setTab(v)}
        sx={{ mb: 3, borderBottom: 1, borderColor: 'divider' }}
      >
        <Tab label="Тарифный план" />
        <Tab label="Реестр документов" />
      </Tabs>

      {tab === 0 && <TariffPlanTab onOpenDocuments={() => setTab(1)} />}
      {tab === 1 && <DocumentsRegistryTab />}
    </Box>
  );
};

export default BillingPage;
