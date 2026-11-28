import { ArrowUpRight, CalendarClock, Plus, Sparkles, Undo2, X } from 'lucide-react'
import type { Task } from '../types'
import { dueLabel } from '../lib/date'

export function Suggestions({
  yesterday,
  due,
  onAdd,
  onOpen,
  onDismiss,
}: {
  yesterday: Task[]
  due: Task[]
  onAdd: (task: Task) => void
  onOpen: (task: Task) => void
  onDismiss: () => void
}) {
  const items = [
    ...yesterday.slice(0, 2).map(t => ({ task: t, reason: 'Unfinished yesterday', icon: Undo2 })),
    ...due.slice(0, 2).map(t => ({ task: t, reason: t.due_at ? dueLabel(t.due_at) : 'Due today', icon: CalendarClock })),
  ].slice(0, 3)
  if (items.length === 0) return null
  return (
    <section className="suggestions">
      <div className="suggestions-head">
        <span className="suggestions-kicker"><Sparkles size={13} /> Suggested for you</span>
        <button className="icon-button icon-button--small" onClick={onDismiss} aria-label="Dismiss suggestions"><X size={14} /></button>
      </div>
      <div className="suggestion-grid">
        {items.map(({ task, reason, icon: ReasonIcon }) => (
          <div className="suggestion-card" key={task.id}>
            <div className="suggestion-card__top">
              <span className="suggestion-reason"><ReasonIcon size={11} /> {reason}</span>
              <button
                className="suggestion-add"
                title="Add to My Day"
                onClick={() => onAdd(task)}
              ><Plus size={14} /></button>
            </div>
            <button className="suggestion-title" onClick={() => onOpen(task)}>
              {task.title}
              <ArrowUpRight size={13} />
            </button>
          </div>
        ))}
      </div>
    </section>
  )
}
