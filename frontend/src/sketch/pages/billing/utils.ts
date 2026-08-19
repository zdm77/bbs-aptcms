/**
 * Безопасные утилиты отображения лимитов тарифа.
 * Главное правило: НИКОГДА не возвращать NaN / Infinity.
 * Лимит 0 трактуется как «функция недоступна на тарифе», а не как деление на ноль.
 */

export function isLimitUnavailable(limit: number): boolean {
  return !Number.isFinite(limit) || limit <= 0;
}

/**
 * Процент использования (0..100, целое).
 * При недоступном лимите возвращает 0 — прогресс-бар пустой, без NaN.
 */
export function calculateUsagePercent(used: number, limit: number): number {
  if (isLimitUnavailable(limit) || !Number.isFinite(used)) return 0;
  const percent = (used / limit) * 100;
  if (!Number.isFinite(percent)) return 0;
  return Math.min(Math.max(Math.round(percent), 0), 100);
}

/**
 * Текст вида «128 из 250» / «36 ГБ из 100 ГБ».
 * При лимите 0 — «Недоступно на текущем тарифе» (вместо «0 из 0» и NaN%).
 */
export function formatUsageText(used: number, limit: number, unit?: string): string {
  if (isLimitUnavailable(limit)) return 'Недоступно на текущем тарифе';
  const u = unit ? ` ${unit}` : '';
  return `${used}${u} из ${limit}${u}`;
}
