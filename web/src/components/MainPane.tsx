import { type DragEvent, useMemo, useState } from 'react'
import {
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Menu,
  Moon,
  Plus,
  SearchX,
  Sun,
} from 'lucide-react'
import type { Suggestions as SuggestionsData, Task, TaskGroup } from '../types'
import { TaskRow } from './TaskRow'
import { TaskComposer } from './TaskComposer'
import { Suggestions } from './Suggestions'
import { addDays, isSameDay, startOfDay } from '../lib/date'

type Props = {
  mode: 'group' | 'all' | 'search'
  group?: TaskGroup
  groups: TaskGroup[]
  tasks: Task[]
  loading: boolean
  search: string
  suggestions: SuggestionsData | null
  suggestionsHidden: boolean
  onDismissSuggestions: () => void
  onSuggestionAdd: (task: Task) => void
  onOpen: (task: Task) => void
  onToggleState: (task: Task) => void
  onToggleImportant: (task: Task) => void
  onToggleMyDay: (task: Task) => void
  onAdd: (title: string) => Promise<boolean>
  composerLabel: string
  showComposer: boolean
  sortableGroupId: string | null
  onReorderTask: (draggedId: string, targetId: string | null, atEnd: boolean) => void
  onOpenSidebar: () => void
  onOpenUserMenu: () => void
  userInitial: string
  theme: 'light' | 'dark'
  onToggleTheme: () => void
}

export function MainPane({
  mode,
  group,
  groups,
  tasks,
  loading,
  search,
  suggestions,
  suggestionsHidden,
  onDismissSuggestions,
  onSuggestionAdd,
  onOpen,
  onToggleState,
  onToggleImportant,
  onToggleMyDay,
  onAdd,
  composerLabel,
  showComposer,
  sortableGroupId,
  onReorderTask,
  onOpenSidebar,
  onOpenUserMenu,
  userInitial,
  theme,
  onToggleTheme,
}: Props) {
  const [completedOpen, setCompletedOpen] = useState(false)
  const [dragId, setDragId] = useState<string | null>(null)
  const [overId, setOverId] = useState<string | null>(null)
  const [tailOver, setTailOver] = useState(false)

  const title = mode === 'search' ? (search ? `“${search}”` : 'Search') : mode === 'all' ? 'All Tasks' : group?.name || ''
  const role = group?.config.role
  const completed = tasks.filter(t => t.completed)
  const active = tasks.filter(t => !t.completed)
  const total = tasks.length

  const buckets = useMemo(() => {
    if (role !== 'planned') return null
    const today = startOfDay(new Date())
    const overdue: Task[] = []
    const todayTasks: Task[] = []
    const tomorrow: Task[] = []
    const later: Task[] = []
    const noDate: Task[] = []
    for (const t of active) {
      if (!t.due_at) { noDate.push(t); continue }
      const due = startOfDay(new Date(t.due_at))
      if (due < today) overdue.push(t)
      else if (isSameDay(due, today)) todayTasks.push(t)
      else if (isSameDay(due, addDays(today, 1))) tomorrow.push(t)
      else later.push(t)
    }
    return { overdue, today: todayTasks, tomorrow, later, noDate }
  }, [role, active])

  const sortable = !!sortableGroupId && role !== 'planned' && role !== 'completed'
  const onDragStart = (e: DragEvent<HTMLDivElement>, task: Task) => {
    setDragId(task.id)
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/task-id', task.id)
    e.dataTransfer.setData('text/task-source-group', group?.id || '')
  }
  const onDragOver = (e: DragEvent<HTMLDivElement>, task: Task) => {
    if (!sortable || !dragId || dragId === task.id) return
    e.preventDefault()
    setOverId(task.id)
  }
  const onDrop = (e: DragEvent<HTMLDivElement>, task: Task) => {
    e.preventDefault()
    const dragged = e.dataTransfer.getData('text/task-id') || dragId
    if (dragged && dragged !== task.id) onReorderTask(dragged, task.id, false)
    setDragId(null); setOverId(null); setTailOver(false)
  }
  const clearDrag = () => { setDragId(null); setOverId(null); setTailOver(false) }

  const renderTask = (task: Task) => (
    <TaskRow
      key={task.id}
      task={task}
      groups={groups}
      onOpen={onOpen}
      onToggleState={onToggleState}
      onToggleImportant={onToggleImportant}
      onToggleMyDay={onToggleMyDay}
      sortable={sortable}
      dragging={dragId === task.id}
      dropBefore={overId === task.id}
      onDragStart={onDragStart}
      onDragOver={onDragOver}
      onDrop={onDrop}
      onDragEnd={clearDrag}
    />
  )

  const section = (label: string, items: Task[], tone?: string, key?: string) => {
    if (items.length === 0) return null
    return (
      <section className="task-section" key={key || label}>
        <div className="section-head">
          <h2 className={tone ? `section-title section-title--${tone}` : 'section-title'}>{label}</h2>
          <span className="section-count">{items.length}</span>
          <span className="section-line" />
        </div>
        <div className="task-list">{items.map(renderTask)}</div>
      </section>
    )
  }

  const showSuggestions = role === 'myday' && suggestions && !suggestionsHidden && (suggestions.yesterday.length > 0 || suggestions.due.length > 0)
  const allEmpty = !loading && total === 0

  return (
    <main className="workspace">
      <header className="workspace-topbar">
        <div className="workspace-topbar__inner">
        <div className="topbar-left">
          <button className="icon-button mobile-menu" onClick={onOpenSidebar} aria-label="Open navigation"><Menu size={20} /></button>
          <span className="topbar-current">{mode === 'search' ? (search ? `Search: ${search}` : 'Search') : title}</span>
        </div>
        <div className="topbar-right">
          <button className="icon-button topbar-icon" onClick={onToggleTheme} aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'} title={theme === 'dark' ? 'Light mode' : 'Dark mode'}>
            {theme === 'dark' ? <Sun size={18} /> : <Moon size={18} />}
          </button>
          <button className="avatar-button" title="Account & Settings" onClick={onOpenUserMenu}>{userInitial}</button>
        </div>
        </div>
      </header>

      <div className="workspace-scroll">
        <div className="workspace-inner">
          {showSuggestions && (
            <Suggestions
              yesterday={suggestions!.yesterday}
              due={suggestions!.due}
              onAdd={onSuggestionAdd}
              onOpen={onOpen}
              onDismiss={onDismissSuggestions}
            />
          )}

          {loading ? (
            <div className="skeleton-list">
              {[1, 2, 3, 4].map(i => <div className="skeleton-row" key={i}><span /><div><i /><em /></div></div>)}
            </div>
          ) : allEmpty ? (
            <div className="empty-state">
              <div className="empty-illustration">
                <span className="empty-card empty-card--back" />
                <span className="empty-card empty-card--mid" />
                <span className="empty-card empty-card--front"><CheckCircle2 size={26} /></span>
              </div>
              <h3>{mode === 'search' ? 'No matching tasks' : 'No tasks yet'}</h3>
              <p>
                {mode === 'search'
                  ? 'Try a shorter keyword or check another list.'
                  : role === 'completed'
                    ? 'No completed tasks yet.'
                    : 'Add your first task below.'}
              </p>
              {mode === 'search' && <SearchX size={22} className="empty-search-icon" />}
            </div>
          ) : role === 'completed' ? (
            section('Completed', completed, 'done')
          ) : buckets ? (
            <>
              {section('Overdue', buckets.overdue, 'overdue')}
              {section('Today', buckets.today, 'today')}
              {section('Tomorrow', buckets.tomorrow)}
              {section('Later', buckets.later)}
              {section('No Date', buckets.noDate)}
              {completed.length > 0 && (
                <section className="task-section completed-section">
                  <button className="completed-toggle" onClick={() => setCompletedOpen(v => !v)}>
                    {completedOpen ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                    <CheckCircle2 size={14} />
                    Completed
                    <span>{completed.length}</span>
                  </button>
                  {completedOpen && <div className="task-list">{completed.map(renderTask)}</div>}
                </section>
              )}
            </>
          ) : (
            <>
              {section(role === 'myday' ? 'Today' : 'Tasks', active, 'today')}
              {completed.length > 0 && (
                <section className="task-section completed-section">
                  <button className="completed-toggle" onClick={() => setCompletedOpen(v => !v)}>
                    {completedOpen ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                    <CheckCircle2 size={14} />
                    Completed
                    <span>{completed.length}</span>
                  </button>
                  {completedOpen && <div className="task-list">{completed.map(renderTask)}</div>}
                </section>
              )}
            </>
          )}

          {sortable && active.length > 0 && (
            <div
              className={`drop-tail ${tailOver ? 'is-over' : ''}`}
              onDragOver={e => { if (dragId) { e.preventDefault(); setTailOver(true) } }}
              onDragLeave={() => setTailOver(false)}
              onDrop={e => {
                e.preventDefault()
                const dragged = e.dataTransfer.getData('text/task-id') || dragId
                if (dragged) onReorderTask(dragged, null, true)
                clearDrag()
              }}
            >
              <Plus size={13} /> Drop here to move to end
            </div>
          )}

          <div className="workspace-bottom-space" />
        </div>
      </div>

      {showComposer && (
        <div className="workspace-composer">
          <div className="workspace-composer__inner">
            <TaskComposer label={composerLabel} onAdd={onAdd} />
          </div>
        </div>
      )}
    </main>
  )
}
