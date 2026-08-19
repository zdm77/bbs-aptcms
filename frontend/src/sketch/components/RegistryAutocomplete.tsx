/**
 * Компонент автодополнения по наименованию (обратная проверка реквизитов).
 *
 * Вводим имя организации или банка — Dadata подбирает варианты, при выборе
 * пункта остальные поля (ИНН/КПП, БИК/корр. счёт и т.д.) заполняются через
 * `onSelect`. Является дополнением к проверке «по реквизиту»: эндпоинты
 * /api/registry/party и /bank продолжают работать как раньше.
 */
import { Autocomplete, TextField, Typography, Box } from '@mui/material'

export interface Suggestion<T> {
  value: string
  data: T
}

interface Props<T> {
  label: string
  placeholder?: string
  helperText?: string
  error?: string
  required?: boolean
  disabled?: boolean
  size?: 'small' | 'medium'
  /** Текущий текст поля (свободный ввод). */
  value: string
  loading: boolean
  /** null — подсказки не запрашивались/скрыты; иначе список подбора. */
  options: Suggestion<T>[] | null
  /** Дополнительные сведения (ИНН для организаций, БИК для банков и т.п.). */
  subtitle: (item: Suggestion<T>) => string
  /** Необязательные сведения адресного типа (юридический адрес организации). */
  detail?: (item: Suggestion<T>) => string
  /** Ввод пользователя (передаётся и в запрос подсказок). */
  onChange: (value: string) => void
  /** Пользователь выбрал пункт подбора. */
  onSelect: (item: Suggestion<T>) => void
  onBlur?: () => void
}

export function SuggestAutocomplete<T>({
  label,
  placeholder,
  helperText,
  error,
  required,
  disabled,
  size = 'small',
  value,
  loading,
  options,
  subtitle,
  detail,
  onChange,
  onSelect,
  onBlur,
}: Props<T>) {
  return (
    <Autocomplete
      freeSolo
      fullWidth
      size={size}
      disableClearable
      disabled={disabled}
      inputValue={value}
      options={options ?? []}
      loading={loading}
      noOptionsText="Ничего не найдено"
      getOptionLabel={(o) => (typeof o === 'string' ? o : o.value)}
      isOptionEqualToValue={(o, v) => typeof v !== 'string' && o.value === v.value}
      onInputChange={(_, v) => onChange(v)}
      onChange={(_, selected) => {
        if (selected && typeof selected !== 'string') onSelect(selected)
      }}
      onBlur={onBlur}
      renderOption={(props, o) => {
        const { key, ...optionProps } = props
        // Одна строка: наименование + метаданные (ИНН·статус·адрес) через «·».
        // Длинные строки сворачиваются в многоточие, полный текст — в title.
        const meta = [subtitle(o), detail ? detail(o) : ''].filter(Boolean).join(' · ')
        return (
          <Box
            component="li"
            key={key}
            {...optionProps}
            title={meta ? `${o.value} · ${meta}` : o.value}
            sx={{
              display: 'flex',
              alignItems: 'center',
              gap: 1,
              minWidth: 0,
              whiteSpace: 'nowrap',
              overflow: 'hidden',
            }}
          >
            <Typography
              variant="body2"
              noWrap
              sx={{ flexShrink: 0, minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis' }}
            >
              {o.value}
            </Typography>
            {meta && (
              <Typography
                variant="caption"
                color="text.secondary"
                noWrap
                sx={{ minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis' }}
              >
                {meta}
              </Typography>
            )}
          </Box>
        )
      }}
      renderInput={(params) => (
        <TextField
          {...params}
          label={label}
          placeholder={placeholder}
          required={required}
          error={!!error}
          helperText={error ?? helperText}
        />
      )}
    />
  )
}