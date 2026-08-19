/**
 * Типы раздела «Оргструктура» (п. 4.2.2).
 * Соответствуют DTO бэкенда (backend/internal/hr/model.go).
 */

export type DepartmentType = 'workshop' | 'section' | 'brigade' | 'department' | 'sector'

/** Предел вложенности из chk_department_depth (миграция 000007). */
export const MAX_DEPTH = 5

export const DEPARTMENT_TYPE_LABELS: Record<DepartmentType, string> = {
  workshop: 'Цех',
  section: 'Участок',
  brigade: 'Бригада',
  department: 'Отдел',
  sector: 'Сектор',
}

/** Буква на цветном значке узла в дереве. */
export const DEPARTMENT_TYPE_BADGE: Record<DepartmentType, string> = {
  workshop: 'Ц',
  section: 'У',
  brigade: 'Б',
  department: 'О',
  sector: 'С',
}

export const DEPARTMENT_TYPE_COLOR: Record<DepartmentType, string> = {
  workshop: '#2563eb',
  section: '#7c3aed',
  brigade: '#059669',
  department: '#d97706',
  sector: '#0891b2',
}

/**
 * Уровни иерархии из макета: цех → участок → бригада/отдел → сектор.
 * Третий уровень объединяет два значения ENUM (brigade и department),
 * поэтому уровень и тип — не одно и то же.
 */
export interface HierarchyLevel {
  level: number
  label: string
  types: DepartmentType[]
}

export const HIERARCHY_LEVELS: HierarchyLevel[] = [
  { level: 1, label: 'Цех', types: ['workshop'] },
  { level: 2, label: 'Участок', types: ['section'] },
  { level: 3, label: 'Бригада / отдел', types: ['brigade', 'department'] },
  { level: 4, label: 'Сектор', types: ['sector'] },
]

/** Тип по умолчанию для уровня вложенности. */
export function defaultTypeForDepth(depth: number): DepartmentType {
  return HIERARCHY_LEVELS.find((l) => l.level === depth)?.types[0] ?? 'department'
}

/** Уровень, к которому относится тип. */
export function levelForType(type: DepartmentType): number {
  return HIERARCHY_LEVELS.find((l) => l.types.includes(type))?.level ?? 3
}

export interface DepartmentNode {
  id: string
  parentId?: string
  name: string
  code?: string
  deptType: DepartmentType
  depth: number
  headUserId?: string
  headName?: string
  headEmail?: string
  /** Сотрудники непосредственно в узле (без уволенных). */
  employeeCount: number
  /** Сотрудники во всём поддереве (без уволенных). */
  subtreeCount: number
  children: DepartmentNode[]
}

export interface DepartmentDetails extends DepartmentNode {
  childCount: number
  activeCount: number
  /** Названия узлов от корня до текущего включительно. */
  path: string[]
  createdAt: string
  updatedAt: string
}

export interface DepartmentCreateRequest {
  name: string
  parentId?: string | null
  deptType: DepartmentType
  code?: string
}

export interface DepartmentUpdateRequest {
  name: string
  deptType: DepartmentType
  code?: string
}
