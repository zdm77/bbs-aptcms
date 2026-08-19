import { useCallback, useEffect, useRef, useState } from 'react'
import {
  fetchRegistryStatus,
  lookupBank,
  lookupParty,
  suggestBank as suggestBankRequest,
  suggestParty as suggestPartyRequest,
  type BankInfo,
  type PartyInfo,
  type RegistryError,
} from '@/sketch/services/registry'

/**
 * Проверка реквизитов по внешним реестрам (п. 4.2.12).
 *
 * Общий хук для формы регистрации и вкладки реквизитов в профиле, чтобы
 * обе вели себя одинаково. Если проверка не настроена в админке,
 * `enabled` = false, и форма просто работает как раньше, без подсказок.
 */

type State<T> = {
  loading: boolean
  data: T | null
  error: string | null
  /** Проверка выполнялась и дала результат — для отметки «автозаполнено». */
  checked: boolean
}

const EMPTY = { loading: false, data: null, error: null, checked: false }

export function useRegistryStatus() {
  const [enabled, setEnabled] = useState(false)
  const [blockInactive, setBlockInactive] = useState(false)
  const [ready, setReady] = useState(false)

  useEffect(() => {
    let cancelled = false
    fetchRegistryStatus()
      .then((s) => {
        if (cancelled) return
        setEnabled(s.enabled)
        setBlockInactive(s.blockInactive)
      })
      .finally(() => {
        if (!cancelled) setReady(true)
      })
    return () => {
      cancelled = true
    }
  }, [])

  return { enabled, blockInactive, ready }
}

/** Проверка организации по ИНН. */
export function usePartyLookup(enabled: boolean) {
  const [state, setState] = useState<State<PartyInfo>>(EMPTY)
  // Защита от гонки: ответ на устаревший запрос не должен перетирать свежий.
  const requestId = useRef(0)

  const reset = useCallback(() => setState(EMPTY), [])

  const check = useCallback(
    async (inn: string): Promise<PartyInfo | null> => {
      if (!enabled || !/^\d{10}$|^\d{12}$/.test(inn)) {
        setState(EMPTY)
        return null
      }

      const id = ++requestId.current
      setState({ loading: true, data: null, error: null, checked: false })

      try {
        const data = await lookupParty(inn)
        if (id !== requestId.current) return null
        setState({ loading: false, data, error: null, checked: true })
        return data
      } catch (err) {
        if (id !== requestId.current) return null
        const e = err as RegistryError
        // Если сервис не настроен, молчим: это не ошибка пользователя.
        setState({
          loading: false,
          data: null,
          error: e.notConfigured ? null : e.message,
          checked: false,
        })
        return null
      }
    },
    [enabled],
  )

  return { ...state, check, reset }
}

/** Проверка банка по БИК. */
export function useBankLookup(enabled: boolean) {
  const [state, setState] = useState<State<BankInfo>>(EMPTY)
  const requestId = useRef(0)

  const reset = useCallback(() => setState(EMPTY), [])

  const check = useCallback(
    async (bic: string): Promise<BankInfo | null> => {
      if (!enabled || !/^\d{9}$/.test(bic)) {
        setState(EMPTY)
        return null
      }

      const id = ++requestId.current
      setState({ loading: true, data: null, error: null, checked: false })

      try {
        const data = await lookupBank(bic)
        if (id !== requestId.current) return null
        setState({ loading: false, data, error: null, checked: true })
        return data
      } catch (err) {
        if (id !== requestId.current) return null
        const e = err as RegistryError
        setState({
          loading: false,
          data: null,
          error: e.notConfigured ? null : e.message,
          checked: false,
        })
        return null
      }
    },
    [enabled],
  )

  return { ...state, check, reset }
}

// ─────────────────────────────────────────────────────────────────────────
// Подбор по наименованию (обратная проверка): вводим имя — получаем список
// подсказок, каждая несёт полный набор реквизитов для выбранной организации.
// ─────────────────────────────────────────────────────────────────────────

type SuggestOption<T> = { value: string; data: T }

/**
 * Общий хук подсказок по наименованию с дебаунсом (300 мс). `enabled`.
 * Если Dadata не настроена либо меньше 3 символов — подсказки не запрашиваются,
 * форма ведёт себя как раньше. Значение, выбранное пользователем, не перетирается.
 */
function useSuggestions<T>(
  enabled: boolean,
  fetcher: (q: string) => Promise<SuggestOption<T>[]>,
) {
  const [value, setValue] = useState('')
  const [options, setOptions] = useState<SuggestOption<T>[] | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // Защита от гонки + таймер дебаунса.
  const requestId = useRef(0)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current)
    },
    [],
  )

  const search = useCallback(
    (q: string) => {
      setValue(q)
      if (timer.current) clearTimeout(timer.current)
      if (!enabled || q.trim().length < 3) {
        setOptions(null)
        setLoading(false)
        setError(null)
        return
      }
      const id = ++requestId.current
      setLoading(true)
      timer.current = setTimeout(async () => {
        try {
          const res = await fetcher(q)
          if (id !== requestId.current) return
          setOptions(res)
          setError(null)
        } catch (err) {
          if (id !== requestId.current) return
          const e = err as RegistryError
          setOptions([])
          setError(e.notConfigured ? null : e.message)
        } finally {
          if (id === requestId.current) setLoading(false)
        }
      }, 300)
    },
    [enabled, fetcher],
  )

  const reset = useCallback(() => {
    if (timer.current) clearTimeout(timer.current)
    requestId.current++
    setValue('')
    setOptions(null)
    setLoading(false)
    setError(null)
  }, [])

  return { value, options, loading, error, search, reset }
}

/** Подбор организации по наименованию (обратная проверка ИНН). */
export function usePartySuggestions(enabled: boolean) {
  return useSuggestions<PartyInfo>(
    enabled,
    useCallback(async (q) => (await suggestPartyRequest(q)).map((s) => ({ value: s.value, data: s.party })), []),
  )
}

/** Подбор банка по наименованию (обратная проверка БИК). */
export function useBankSuggestions(enabled: boolean) {
  return useSuggestions<BankInfo>(
    enabled,
    useCallback(async (q) => (await suggestBankRequest(q)).map((s) => ({ value: s.value, data: s.bank })), []),
  )
}
