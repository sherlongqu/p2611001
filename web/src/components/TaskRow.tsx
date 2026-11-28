import { type DragEvent } from 'react'
import {
  Check,
  Clock3,
  GripVertical,
  Paperclip,
  Repeat2,
  StickyNote,
  Star,
  Sun,
  Bell,
} from 'lucide-react'
import type { Task, TaskGroup } from '../types'
import { dueLabel, isOverdue } from '../lib/date'

type Props = {
  task: Task
  groups: TaskGroup[]
  onOpen: (task: Task) => void
  onToggleState: (task: Task) => void
  onToggleImportant: (task: Task) => void
  onToggleMyDay: (task: Task) => void
  sortable?: boolean
  dragging?: boolean
  dropBefore?: boolean
  onDragStart?: (e: DragEvent<HTMLDivElement>, task: Task) => void
  onDragOver?: (e: DragEvent<HTMLDivElement>, task: Task) => void
  onDrop?: (e: DragEvent<HTMLDivElement>, task: Task) => void
  onDragEnd?: () => void
}

function stateHint(task: Task) {
  if (task.completed) {
    return task.state?.previous_groups.length ? 'Completed · Click to revert' : 'Completed'
  }
  if (!task.state) return 'Add to default workflow'
  if (task.state.next_groups.length === 0) return `${task.state.name} · Final stage`
  if (task.state.next_groups.length > 1) return `${task.state.name} · Click to choose next stage`
  return `${task.state.name} · Advance to "${task.state.next_groups[0].name}"`
}

export function TaskRow({
  task,
  groups,
  onOpen,
  onToggleState,
  onToggleImportant,
  onToggleMyDay,
  sortable,
  dragging,
  dropBefore,
  onDragStart,
  onDragOver,
  onDrop,
  onDragEnd,
}: Props) {
  const overdue = isOverdue(task.due_at, task.completed)
  const due = dueLabel(task.due_at, task.completed)
  const listGroup = task.groups.find(g => g.config.role === 'list')
  const folder = listGroup?.parent_id ? groups.find(g => g.id === listGroup.parent_id) : null
  const doneSubs = task.subtasks.filter(s => s.done).length
  const hasNext = (task.state?.next_groups.length || 0) > 0
  const progress = task.completed ? 1 : hasNext ? 0.55 : 0

  return (
    <div
      data-task-id={task.id}
      className={`task-row ${task.completed ? 'is-completed' : ''} ${dragging ? 'is-dragging' : ''} ${dropBefore ? 'is-drop-before' : ''}`}
      role="button"
      tabIndex={0}
      onClick={() => onOpen(task)}
      onKeyDown={e => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          onOpen(task)
        }
      }}
      draggable
      onDragStart={e => onDragStart?.(e, task)}
      onDragOver={e => onDragOver?.(e, task)}
      onDrop={e => onDrop?.(e, task)}
      onDragEnd={onDragEnd}
    >
      <span className="task-grip" title={sortable ? 'Drag to reorder or drop onto a sidebar group' : 'Drag onto a sidebar group'}><GripVertical size={14} /></span>
      <button
        className={`stage-check stage-check--${task.completed ? 'done' : hasNext ? 'doing' : 'todo'}`}
        title={stateHint(task)}
        aria-label={stateHint(task)}
        onClick={e => { e.stopPropagation(); onToggleState(task) }}
      >
        <svg viewBox="0 0 28 28" className="stage-check__ring">
          <circle className="stage-check__track" cx="14" cy="14" r="12" fill="none" strokeWidth="2" />
          <circle
            className="stage-check__progress"
            cx="14" cy="14" r="12"
            fill="none" strokeWidth="2.2" strokeLinecap="round"
            strokeDasharray={2 * Math.PI * 12}
            strokeDashoffset={2 * Math.PI * 12 * (1 - progress)}
            transform="rotate(-90 14 14)"
          />
        </svg>
        <span className="stage-check__glyph">
          {task.completed ? <Check size={14} strokeWidth={2.7} /> : hasNext ? <span className="doing-dot" /> : null}
        </span>
      </button>

      <div className="task-main">
        <div className="task-title-line">
          <span className="task-title">{task.title}</span>
          {task.important && <Star size={13} className="task-important-mark" fill="currentColor" />}
        </div>
        <div className="task-meta">
          {task.state && !task.completed && (
            <span className={`meta-state meta-state--${task.state.role}`}>
              <span className="meta-dot" /> {task.state.name}
            </span>
          )}
          {due && (
            <span className={`meta-due ${overdue ? 'is-overdue' : ''}`}>
              <Clock3 size={11.5} /> {overdue ? due : due}
            </span>
          )}
          {listGroup && (task.completed || task.state?.group_id !== listGroup.id) && (
            <span className="meta-list">
              {folder && <>{folder.name} <span className="meta-slash">/</span> </>}{listGroup.name}
            </span>
          )}
          {task.subtasks.length > 0 && (
            <span className="meta-subtasks">
              <span className="meta-subtasks__bar"><i style={{ width: `${(doneSubs / task.subtasks.length) * 100}%` }} /></span>
              {doneSubs}/{task.subtasks.length}
            </span>
          )}
          {task.note.trim() && <span className="meta-icon"><StickyNote size={12} /></span>}
          {task.attachment_count > 0 && <span className="meta-icon"><Paperclip size={12} /> {task.attachment_count}</span>}
          {task.repeat_cron && <span className="meta-icon"><Repeat2 size={12} /></span>}
          {task.reminder_at && <span className="meta-icon"><Bell size={12} /></span>}
        </div>
      </div>

      <div className="task-actions" onClick={e => e.stopPropagation()}>
        <button
          className={`task-action ${task.my_day ? 'is-on' : ''}`}
          title={task.my_day ? 'Remove from My Day' : 'Add to My Day'}
          onClick={() => onToggleMyDay(task)}
        >
          <Sun size={15} />
        </button>
        <button
          className={`task-action task-action--star ${task.important ? 'is-on' : ''}`}
          title={task.important ? 'Remove importance' : 'Mark as important'}
          onClick={() => onToggleImportant(task)}
        >
          <Star size={15} fill={task.important ? 'currentColor' : 'none'} />
        </button>
      </div>
    </div>
  )
}
