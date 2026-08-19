import { useEffect, useMemo, useState } from 'react'
import {
  Alert,
  Autocomplete,
  Box,
  Button,
  Checkbox,
  CircularProgress,
  Divider,
  FormControlLabel,
  Grid,
  TextField,
  Typography,
} from '@mui/material'
import { INDUSTRY_OPTIONS } from '../../registration/okvedIndustry'
import { errorMessage } from '@/sketch/services/enterprise'
import type { EnterpriseProfile, EnterpriseProfileUpdate } from '../types'

interface Props {
  data: EnterpriseProfile
  onSave: (data: EnterpriseProfileUpdate) => Promise<void>
  readOnly?: boolean
}

function toForm(p: EnterpriseProfile): EnterpriseProfileUpdate {
  return {
    name: p.name,
    ogrn: p.ogrn ?? '',
    legalAddress: p.legalAddress ?? '',
    actualAddress: p.actualAddress ?? '',
    industry: p.industry ?? '',
    contactPersonName: p.contactPersonName ?? '',
    contactPhone: p.contactPhone ?? '',
    contactEmail: p.contactEmail ?? '',
  }
}

function GeneralDataTab({ data, onSave, readOnly = false }: Props) {
  const [formData, setFormData] = useState<EnterpriseProfileUpdate>(() => toForm(data))
  const [sameAddress, setSameAddress] = useState(
    () => !!data.actualAddress && data.actualAddress === data.legalAddress,
  )
  const [isSaving, setIsSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [success, setSuccess] = useState(false)

  useEffect(() => {
    setFormData(toForm(data))
    setSameAddress(!!data.actualAddress && data.actualAddress === data.legalAddress)
  }, [data])

  const isDirty = useMemo(
    () => JSON.stringify(formData) !== JSON.stringify(toForm(data)),
    [formData, data],
  )

  const handleChange = (field: keyof EnterpriseProfileUpdate, value: string) => {
    setFormData((prev) => {
      const next = { ...prev, [field]: value }
      if (field === 'legalAddress' && sameAddress) next.actualAddress = value
      return next
    })
    setSuccess(false)
  }

  const handleSameAddress = (checked: boolean) => {
    setSameAddress(checked)
    setFormData((prev) => ({ ...prev, actualAddress: checked ? prev.legalAddress : '' }))
    setSuccess(false)
  }

  const handleSave = async () => {
    if (!formData.name.trim()) {
      setError('Наименование организации обязательно')
      return
    }
    setIsSaving(true)
    setError(null)
    try {
      await onSave(formData)
      setSuccess(true)
    } catch (err) {
      setError(errorMessage(err, 'Не удалось сохранить данные организации'))
    } finally {
      setIsSaving(false)
    }
  }

  const handleReset = () => {
    setFormData(toForm(data))
    setSameAddress(!!data.actualAddress && data.actualAddress === data.legalAddress)
    setError(null)
    setSuccess(false)
  }

  // Отрасль может не входить в справочник (например, подставлена из ОКВЭД
  // при регистрации) — freeSolo-автокомплит допускает произвольное значение.
  const renderedOptions = useMemo(() => {
    const list = [...INDUSTRY_OPTIONS]
    if (formData.industry && !list.includes(formData.industry)) list.unshift(formData.industry)
    return list
  }, [formData.industry])

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
      <Typography variant="h6">Общие данные организации</Typography>

      {error && <Alert severity="error">{error}</Alert>}
      {success && <Alert severity="success">Данные сохранены</Alert>}

      <Grid container spacing={2}>
        <Grid size={{ xs: 12 }}>
          <TextField
            fullWidth
            required
            label="Наименование организации"
            value={formData.name}
            onChange={(e) => handleChange('name', e.target.value)}
            size="small"
            disabled={readOnly}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 4 }}>
          <TextField
            fullWidth
            label="ИНН"
            value={data.inn}
            size="small"
            disabled
            helperText="Не изменяется: используется для проверки по ЕГРЮЛ и в счетах"
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6, md: 4 }}>
          <TextField
            fullWidth
            label="ОГРН"
            value={formData.ogrn}
            onChange={(e) => handleChange('ogrn', e.target.value)}
            size="small"
            disabled={readOnly}
          />
        </Grid>
        <Grid size={{ xs: 12, md: 4 }}>
          <TextField
            fullWidth
            label="Дата регистрации в системе"
            value={new Date(data.registrationDate).toLocaleDateString('ru-RU')}
            size="small"
            disabled
          />
        </Grid>

        <Grid size={{ xs: 12 }}>
          <TextField
            fullWidth
            label="Юридический адрес"
            value={formData.legalAddress}
            onChange={(e) => handleChange('legalAddress', e.target.value)}
            size="small"
            multiline
            rows={2}
            disabled={readOnly}
          />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: 0.5 }}>
            <TextField
              fullWidth
              label="Фактический адрес"
              value={formData.actualAddress}
              onChange={(e) => handleChange('actualAddress', e.target.value)}
              size="small"
              multiline
              rows={2}
              disabled={readOnly || sameAddress}
            />
            <FormControlLabel
              control={
                <Checkbox
                  checked={sameAddress}
                  onChange={(e) => handleSameAddress(e.target.checked)}
                  disabled={readOnly}
                />
              }
              label={<Typography variant="caption">Совпадает с юридическим</Typography>}
            />
          </Box>
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Autocomplete
            freeSolo
            fullWidth
            size="small"
            options={renderedOptions}
            value={formData.industry}
            onInputChange={(_, value) => handleChange('industry', value)}
            disabled={readOnly}
            renderInput={(params) => <TextField {...params} label="Отрасль" />}
          />
        </Grid>

        <Grid size={{ xs: 12 }}>
          <Divider sx={{ my: 2 }} />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <Typography variant="subtitle2">Контактное лицо</Typography>
        </Grid>

        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            fullWidth
            label="ФИО"
            value={formData.contactPersonName}
            onChange={(e) => handleChange('contactPersonName', e.target.value)}
            size="small"
            disabled={readOnly}
          />
        </Grid>
        <Grid size={{ xs: 12, sm: 6 }}>
          <TextField
            fullWidth
            label="Телефон"
            value={formData.contactPhone}
            onChange={(e) => handleChange('contactPhone', e.target.value)}
            size="small"
            disabled={readOnly}
          />
        </Grid>
        <Grid size={{ xs: 12 }}>
          <TextField
            fullWidth
            label="Email"
            type="email"
            value={formData.contactEmail}
            onChange={(e) => handleChange('contactEmail', e.target.value)}
            size="small"
            disabled={readOnly}
          />
        </Grid>
      </Grid>

      {!readOnly && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: 2, mt: 2 }}>
          <Button onClick={handleReset} disabled={!isDirty || isSaving}>
            Отменить
          </Button>
          <Button
            variant="contained"
            onClick={handleSave}
            disabled={isSaving || !isDirty}
            startIcon={isSaving ? <CircularProgress size={20} color="inherit" /> : null}
          >
            Сохранить изменения
          </Button>
        </Box>
      )}
    </Box>
  )
}

export default GeneralDataTab
