import { useI18n } from 'vue-i18n'
import { cellAction, dayLong, quantityLabel, rowTitle, sum, type CellAction, type CellContext, type Row, type WeekEntry } from '@/lib/week'

/** What the grid and the day view say about a cell. */
export function useWeekCells(ctx: () => CellContext) {
  const { t, locale } = useI18n()
  const entries = (row: Row, day: number): WeekEntry[] => row.cells[day] ?? []
  const action = (row: Row, day: number): CellAction => cellAction(entries(row, day), row, ctx())

  function label(row: Row, day: number, date: string): string {
    const list = entries(row, day)
    const value = list.length
      ? t(row.kind === 'time' ? 'week.hoursValue' : 'week.kmValue', { value: quantityLabel(row.kind, sum(list), locale.value) })
      : t('week.empty')
    return t('week.cellLabel', { value, day: dayLong(date, locale.value), row: rowTitle(row) })
  }

  /** The times of a single entry registered by start and end. */
  function title(row: Row, day: number): string | undefined {
    const list = entries(row, day)
    const [entry] = list
    return list.length === 1 && entry?.kind === 'time' && entry.timing ? `${entry.timing.start_time}–${entry.timing.end_time}` : undefined
  }

  const locked = (row: Row, day: number) => entries(row, day).length === 1 && entries(row, day)[0]?.processed_at !== null

  return { entries, action, label, title, locked }
}
