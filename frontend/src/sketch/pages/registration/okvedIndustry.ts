import { INDUSTRIES } from './constants'

/**
 * Сопоставление кода ОКВЕД2 с укрупнённой отраслью из справочника INDUSTRIES.
 *
 * Классификатор ОКВЕД2 разбит на разделы по первым двум знакам кода. По ним
 * отрасль подставляется автоматически при проверке организации по ИНН. Если
 * совпадения нет — возвращается null, и отрасль выбирается вручную.
 */

/** Генерирует список двузначных кодов из диапазона [start..end]. */
function range(start: number, end: number): string[] {
  const out: string[] = []
  for (let i = start; i <= end; i++) out.push(String(i).padStart(2, '0'))
  return out
}

const map = new Map<string, string>()
const setSection = (industry: string, codes: string[]) => codes.forEach((c) => map.set(c, industry))

// A — сельское, лесное хозяйство, охота, рыболовство
setSection('Другое', range(1, 3))
// B — добыча полезных ископаемых, C — обрабатывающие производства
setSection('Производство', range(5, 33))
// D — энергетика
setSection('Энергетика', range(35, 35))
// E — водоснабжение, водоотведение
setSection('ЖКХ', range(36, 39))
// F — строительство
setSection('Строительство', range(41, 43))
// G — торговля
setSection('Торговля', range(45, 47))
// H — транспортировка и хранение
setSection('Транспорт и логистика', range(49, 53))
// I — гостиницы и общественное питание
setSection('Другое', range(55, 56))
// J — информация и связь
setSection('Связь и IT', range(58, 63))
// K — финансы и страхование
setSection('Финансы', range(64, 66))
// L — операции с недвижимостью
setSection('Другое', range(68, 68))
// M — наука и профессиональные услуги
setSection('Другое', range(69, 75))
// N — административные услуги
setSection('Другое', range(77, 82))
// O — государственное управление
setSection('Другое', range(84, 84))
// P — образование
setSection('Образование', range(85, 85))
// Q — деятельность в области здравоохранения
setSection('Медицина', range(86, 88))
// R — культура, спорт
setSection('Другое', range(90, 93))
// S — прочие услуги
setSection('Другое', range(94, 96))
// T — домашние хозяйства, U — экстерриториальные организации
setSection('Другое', range(97, 99))

/**
 * Возвращает отрасль из справочника, соответствующую коду ОКВЕД2,
 * либо null, если код не сопоставлен ни одной отрасли.
 */
export function okvedToIndustry(code: string): string | null {
  const m = /^(\d{2})\d*/.exec(code.trim())
  if (!m) return null
  return map.get(m[1]) ?? null
}

/** Все допустимые отрасли — запасной список для ручного выбора. */
export const INDUSTRY_OPTIONS = INDUSTRIES as readonly string[]