const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat']
const WEEKDAYS_LONG = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

export function startOfDay(date: Date) {
  const d = new Date(date)
  d.setHours(0, 0, 0, 0)
  return d
}

export function endOfDay(date: Date) {
  const d = new Date(date)
  d.setHours(23, 59, 59, 999)
  return d
}

export function addDays(date: Date, days: number) {
  const d = new Date(date)
  d.setDate(d.getDate() + days)
  return d
}

export function dayKey(date: Date) {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

export function parseDate(value?: string | null) {
  if (!value) return null
  const d = new Date(value)
  return Number.isNaN(d.getTime()) ? null : d
}

export function isSameDay(a: Date, b: Date) {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate()
}

export function diffDays(a: Date, b: Date) {
  return Math.round((startOfDay(a).getTime() - startOfDay(b).getTime()) / 86400000)
}

export function dueLabel(value?: string | null, completed = false) {
  const d = parseDate(value)
  if (!d) return ''
  const today = new Date()
  const delta = diffDays(d, today)
  if (delta === 0) return 'Today'
  if (delta === 1) return 'Tomorrow'
  if (delta === -1) return completed ? 'Yesterday' : '1 day overdue'
  if (delta < -1) return completed ? `${Math.abs(delta)} days ago` : `${Math.abs(delta)} days overdue`
  if (d.getFullYear() === today.getFullYear()) return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
}

export function dueLongLabel(value?: string | null) {
  const d = parseDate(value)
  if (!d) return ''
  const today = new Date()
  if (isSameDay(d, today)) return 'Today'
  if (isSameDay(d, addDays(today, 1))) return 'Tomorrow'
  if (isSameDay(d, addDays(today, -1))) return 'Yesterday'
  return d.toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' })
}

export function isOverdue(value?: string | null, completed = false) {
  const d = parseDate(value)
  return !!d && !completed && startOfDay(d).getTime() < startOfDay(new Date()).getTime()
}

export function dateGroupName(date: Date) {
  return `${date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })} · ${WEEKDAYS[date.getDay()]}`
}

export function atNoonISO(date: Date) {
  const d = new Date(date)
  d.setHours(12, 0, 0, 0)
  return d.toISOString()
}

export function atTimeISO(date: Date, hour: number, minute = 0) {
  const d = new Date(date)
  d.setHours(hour, minute, 0, 0)
  return d.toISOString()
}

export function formatClock(value?: string | null) {
  const d = parseDate(value)
  if (!d) return ''
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

export function humanDate(date = new Date()) {
  return date.toLocaleDateString('en-US', { month: 'long', day: 'numeric', year: 'numeric' })
}

export function weekdayLong(date = new Date()) {
  return WEEKDAYS_LONG[date.getDay()]
}

export function weekdayShort(date: Date) {
  return WEEKDAYS[date.getDay()]
}

export function greeting(date = new Date()) {
  const h = date.getHours()
  if (h < 6) return 'Working late'
  if (h < 12) return 'Good morning'
  if (h < 18) return 'Good afternoon'
  return 'Good evening'
}

export function relativeTime(value: string) {
  const d = parseDate(value)
  if (!d) return ''
  const seconds = Math.round((Date.now() - d.getTime()) / 1000)
  if (seconds < 60) return 'Just now'
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`
  if (seconds < 86400) return `${Math.floor(seconds / 3600)}h ago`
  if (seconds < 604800) return `${Math.floor(seconds / 86400)}d ago`
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

export function humanFileSize(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

export function weekDays() {
  const now = new Date()
  const mondayOffset = (now.getDay() + 6) % 7
  const monday = addDays(now, -mondayOffset)
  return Array.from({ length: 7 }, (_, i) => addDays(monday, i))
}

export function cronLabel(expr?: string) {
  if (!expr) return ''
  const map: Record<string, string> = {
    '0 9 * * *': 'Daily at 09:00',
    '0 18 * * *': 'Daily at 18:00',
    '0 9 * * 1': 'Mondays at 09:00',
    '0 9 1 * *': '1st of month at 09:00',
    '0 0 * * *': 'Daily at 00:00',
  }
  return map[expr] || expr
}
