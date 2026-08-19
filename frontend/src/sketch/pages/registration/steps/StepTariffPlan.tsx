import {
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Divider,
  FormControl,
  FormControlLabel,
  Radio,
  RadioGroup,
  Checkbox,
  Typography,
} from '@mui/material'
import { ArrowForward, Star as StarIcon } from '@mui/icons-material'
import { PAID_TARIFFS, TRIAL_TARIFF_ID } from '../constants'
import type { WizardFormData } from '../types'

interface Props {
  data: WizardFormData
  updateField: <K extends keyof WizardFormData>(key: K, value: WizardFormData[K]) => void
  onStartTrial: () => void
  isSubmitting: boolean
}

function StepTariffPlan({ data, updateField, onStartTrial, isSubmitting }: Props) {
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2.5 }}>
      <Box>
        <Typography variant="h5" sx={{ fontWeight: 700 }}>Выбор тарифного плана</Typography>
        <Typography variant="body2" color="text.secondary">
          Тариф определяет лимиты подсистем предприятия — состав и стоимость фиксируются в приложении к договору
        </Typography>
      </Box>

      {/* Пробный тариф — выделенная карточка с кнопкой немедленного старта */}
      <Card
        variant="outlined"
        sx={{
          borderColor: data.tariffId === TRIAL_TARIFF_ID ? 'primary.main' : 'divider',
          borderWidth: 2,
          bgcolor: data.tariffId === TRIAL_TARIFF_ID ? 'action.selected' : 'background.paper',
        }}
      >
        <CardContent sx={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 2, p: 2.5 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1.5 }}>
            <StarIcon color="primary" />
            <Box>
              <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>Пробный тариф</Typography>
                <Chip label="БЕСПЛАТНО" size="small" color="primary" />
              </Box>
              <Typography variant="body2" color="text.secondary">
                До 5 сотрудников включительно · без оплаты · без банковских реквизитов · вся функциональность системы
              </Typography>
            </Box>
          </Box>
          <Button
            variant="contained"
            onClick={onStartTrial}
            disabled={isSubmitting}
            endIcon={isSubmitting ? <CircularProgress size={18} /> : <ArrowForward />}
            sx={{ whiteSpace: 'nowrap', textTransform: 'uppercase' }}
          >
            Начать бесплатно
          </Button>
        </CardContent>
      </Card>

      <Divider>ИЛИ ВЫБРАТЬ ПЛАТНЫЙ ТАРИФ</Divider>

      <Typography variant="overline" sx={{ color: 'text.secondary' }}>Платные тарифы</Typography>

      {PAID_TARIFFS.map((t) => {
        const selected = data.tariffId === t.id
        return (
          <Card
            key={t.id}
            variant="outlined"
            onClick={() => updateField('tariffId', t.id)}
            sx={{
              borderColor: selected ? 'primary.main' : 'divider',
              borderWidth: selected ? 2 : 1,
              cursor: 'pointer',
              bgcolor: selected ? 'action.selected' : 'background.paper',
            }}
          >
            <CardContent sx={{ p: 2.5 }}>
              <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 1.5 }}>
                <Box>
                  <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>{t.name}</Typography>
                  <Typography variant="body2" color="text.secondary">от __ ₽ / период</Typography>
                </Box>
                <Radio checked={selected} onChange={() => updateField('tariffId', t.id)} />
              </Box>
              <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
                {([
                  ['Лимит сотрудников', t.maxEmployees],
                  ['Файловое хранилище', t.storage],
                  ['Рассылок в месяц', t.campaigns],
                  ['ИИ-генераций в месяц', t.ai],
                ] as const).map(([label, val]) => (
                  <Box key={label} sx={{ display: 'flex', justifyContent: 'space-between' }}>
                    <Typography variant="body2" color="text.secondary">{label}</Typography>
                    <Typography variant="body2" sx={{ fontWeight: 600 }}>{val}</Typography>
                  </Box>
                ))}
              </Box>
            </CardContent>
          </Card>
        )
      })}

      {data.tariffId !== TRIAL_TARIFF_ID && (
        <Box sx={{ mt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          <Typography variant="overline" sx={{ color: 'text.secondary' }}>
            Период действия (для платных тарифов)
          </Typography>
          <FormControl component="fieldset">
            <RadioGroup
              row
              value={data.periodMonths}
              onChange={(e) => updateField('periodMonths', Number(e.target.value))}
            >
              <FormControlLabel value={1} control={<Radio />} label="Месяц" />
              <FormControlLabel value={3} control={<Radio />} label="Квартал" />
              <FormControlLabel value={12} control={<Radio />} label="Год" />
            </RadioGroup>
          </FormControl>
          <FormControlLabel
            control={
              <Checkbox
                checked={data.autoRenew}
                onChange={(e) => updateField('autoRenew', e.target.checked)}
              />
            }
            label="Включить автопродление тарифа"
          />
        </Box>
      )}
    </Box>
  )
}

export default StepTariffPlan