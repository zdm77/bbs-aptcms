import type { Role } from '../context/AuthContext'

export interface SketchNavItem {
  to: string
  label: string
  /** Роли, которые видят пункт меню. Пустой массив = виден всем авторизованным. */
  roles?: Role[]
  children?: SketchNavItem[]
}

/**
 * Пункты боковой навигации наброска.
 * Набор отражает модули ТЗ; часть пока ведёт на заглушки.
 * Обновлены роли под новую модель:
 *   administrator -> enterprise_admin
 *   hr -> hr_specialist
 *   manager -> department_head
 *   employee -> employee
 */
export const SKETCH_NAV: SketchNavItem[] = [
  {
    to: '/sketch/dashboard',
    label: 'Дашборд',
    roles: ['enterprise_admin', 'hr_specialist', 'department_head'],
  },
  {
    to: '/sketch/structure',
    label: 'Организационная структура',
    roles: ['enterprise_admin', 'hr_specialist'],
  },
  {
    to: '/sketch/personnel',
    label: 'Сотрудники',
    roles: ['enterprise_admin', 'hr_specialist'],
  },
  {
    to: '/sketch/notes',
    label: 'Заметки',
    roles: ['enterprise_admin', 'hr_specialist'],
  },
  {
    to: '/sketch/instructions',
    label: 'Конструктор инструкций',
    roles: ['enterprise_admin', 'hr_specialist'],
  },
  {
    to: '/sketch/tests',
    label: 'Конструктор тестов',
    roles: ['enterprise_admin', 'hr_specialist'],
  },
  {
    to: '/sketch/campaigns',
    label: 'Рассылки',
    roles: ['enterprise_admin', 'hr_specialist'],
  },
  {
    to: '/sketch/analytics',
    label: 'Аналитика и отчёты',
    roles: ['enterprise_admin', 'hr_specialist'],
  },
  {
    to: '/sketch/billing',
    label: 'Тариф и биллинг',
    roles: ['enterprise_admin'],
  },
  {
    to: '/sketch/documents',
    label: 'Документы',
    roles: ['enterprise_admin', 'hr_specialist'],
  },
  {
    to: '/sketch/enterprise',
    label: 'Профиль предприятия',
    roles: ['enterprise_admin'],
  },
  {
    to: '/sketch/journal',
    label: 'Журнал операций',
    roles: ['enterprise_admin'],
  },
  {
    to: '/sketch/pwa',
    label: 'Сотрудник (PWA)',
    roles: ['employee'],
  },
]
