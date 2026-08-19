/**
 * Мок-данные для дашборда кадровика (по ТЗ 05-distribution-analytics.md п.3.7).
 * Используются наброском, позже заменяются реальными API-вызовами.
 */

export interface DashboardMetrics {
  activeCampaigns: number
  assigned: number
  passed: number
  failed: number
  overdue: number
  ignoringRatio: number // в %
  averageScore: number // средний балл по предприятию
}

export interface DeadlineItem {
  id: string
  title: string
  deadline: string
  notPassed: number
}

export interface PendingReviewItem {
  id: string
  kind: 'openAnswer' | 'appeal'
  employee: string
  test: string
  title: string
}

export interface ReminderItem {
  id: string
  text: string
  status: 'active' | 'overdue'
}

export interface DashboardData {
  metrics: DashboardMetrics
  departmentScores: { department: string; score: number }[]
  deadlines: DeadlineItem[]
  pendingReviews: PendingReviewItem[]
  reminders: ReminderItem[]
}

export const mockDashboard: DashboardData = {
  metrics: {
    activeCampaigns: 3,
    assigned: 128,
    passed: 89,
    failed: 21,
    overdue: 12,
    ignoringRatio: 24,
    averageScore: 78.5,
  },
  departmentScores: [
    { department: 'Цех №1', score: 81 },
    { department: 'Цех №2', score: 74 },
    { department: 'Участок сборки', score: 66 },
    { department: 'Склад', score: 88 },
  ],
  deadlines: [
    { id: '1', title: 'Инструктаж по ТБ (электрика)', deadline: '27.08.2026', notPassed: 6 },
    { id: '2', title: 'Тест: ПБ — эвакуация', deadline: '28.08.2026', notPassed: 3 },
    { id: '3', title: 'Инструкция по станку ЧПУ-500', deadline: '01.09.2026', notPassed: 11 },
  ],
  pendingReviews: [
    {
      id: '1',
      kind: 'openAnswer',
      employee: 'Смирнов А.В.',
      test: 'Тест: ТБ — электрика',
      title: 'Открытый ответ ниже порога уверенности',
    },
    {
      id: '2',
      kind: 'appeal',
      employee: 'Кузнецова Е.И.',
      test: 'Тест: ПБ — эвакуация',
      title: 'Апелляция на вопрос №4',
    },
  ],
  reminders: [
    { id: '1', text: 'Обновить инструкцию по станку ЧПУ-500', status: 'overdue' },
    { id: '2', text: 'Проверить открытые ответы по ТБ', status: 'active' },
  ],
}