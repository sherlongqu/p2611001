import { useEffect, useRef, useState } from 'react'
import {
  Bell,
  CalendarDays,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Circle,
  Clock3,
  File,
  Download,
  FolderKanban,
  GitBranch,
  GripVertical,
  CornerUpLeft,
  History,
  Link2,
  MoreHorizontal,
  Paperclip,
  Plus,
  Repeat2,
  Star,
  Sun,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import type { Attachment, Task, TaskGroup } from '../types'
import { api } from '../api'
import {
  addDays,
  atNoonISO,
  atTimeISO,
  cronLabel,
  dateGroupName,
  dueLongLabel,
  formatClock,
  humanFileSize,
  parseDate,
  relativeTime,
  startOfDay,
} from '../lib/date'
import { AttachmentPreview } from './AttachmentPreview'

type Props = {
  task: Task | null
  groups: TaskGroup[]
  loading: boolean
  onClose: () => void
  onUpdated: (task: Task) => void
  onDelete: (task: Task) => void
  onToggleState: (task: Task) => void
  onToggleImportant: (task: Task) => void
  onToggleMyDay: (task: Task) => void
  onRefreshGroups: () => void
  onError: (message: string) => void
  onSuccess: (message: string) => void
}

type Menu = 'due' | 'remind' | 'repeat' | 'groups' | null

const friendlyGroupName = (name: string) => {
  if (name.startsWith('Reminder · ')) return 'Reminder rule'
  if (name.startsWith('Repeat · ')) return 'Repeat rule'
  return name
}

const logText = (event: string, payload: Record<string, any>) => {
  const groupName = friendlyGroupName(String(payload.group_name || 'Group'))
  switch (event) {
    case 'created': return 'Created this task'
    case 'imported': return 'Imported from Vikunja'
    case 'updated': return 'Updated task details'
    case 'group_added': return `Added to "${groupName}"`
    case 'group_removed': return `Removed from "${groupName}"`
    case 'group_moved': return `Moved from "${payload.from_group_name || ''}" to "${payload.to_group_name || ''}"`
    case 'attachment_added': return `Added attachment "${payload.file_name || ''}"`
    case 'attachment_removed': return `Removed attachment "${payload.file_name || ''}"`
    default: return event
  }
}

export function DetailsPanel({
  task,
  groups,
  loading,
  onClose,
  onUpdated,
  onDelete,
  onToggleState,
  onToggleImportant,
  onToggleMyDay,
  onRefreshGroups,
  onError,
  onSuccess,
}: Props) {
  const [title, setTitle] = useState('')
  const [note, setNote] = useState('')
  const [subtasks, setSubtasks] = useState<Task['subtasks']>([])
  const [newSubtask, setNewSubtask] = useState('')
  const [editingSubtask, setEditingSubtask] = useState<number | null>(null)
  const [draggingSubtask, setDraggingSubtask] = useState<number | null>(null)
  const [subtaskDropIndex, setSubtaskDropIndex] = useState<number | null>(null)
  const [editingSubtaskValue, setEditingSubtaskValue] = useState('')
  const subtasksRef = useRef<Task['subtasks']>([])
  const subtaskSaveChain = useRef<Promise<void>>(Promise.resolve())
  const skipSubtaskBlur = useRef(false)
  const [menu, setMenu] = useState<Menu>(null)
  const [showAllLogs, setShowAllLogs] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [previewAttachment, setPreviewAttachment] = useState<Attachment | null>(null)
  const [saving, setSaving] = useState(false)
  const fileRef = useRef<HTMLInputElement>(null)
  const popoverRef = useRef<HTMLDivElement>(null)
  const titleRef = useRef<HTMLTextAreaElement>(null)
  const noteRef = useRef<HTMLTextAreaElement>(null)
  const subtaskEditRef = useRef<HTMLTextAreaElement>(null)

  useEffect(() => {
    if (!task) return
    setPreviewAttachment(null)
    setTitle(task.title)
    setNote(task.note)
    setSubtasks(task.subtasks)
    subtasksRef.current = task.subtasks
    setEditingSubtask(null)
    setDraggingSubtask(null)
    setSubtaskDropIndex(null)
    setShowAllLogs(false)
  }, [task?.id])

  useEffect(() => {
    if (task) {
      setSubtasks(task.subtasks)
      subtasksRef.current = task.subtasks
      setTitle(task.title)
      setNote(task.note)
    }
  }, [task?.updated_at])

  useEffect(() => {
    if (!menu) return
    const handler = (e: MouseEvent) => {
      if (popoverRef.current && !popoverRef.current.contains(e.target as Node)) setMenu(null)
    }
    document.addEventListener('mousedown', handler)
    return () => document.removeEventListener('mousedown', handler)
  }, [menu])

  useEffect(() => {
    if (task && titleRef.current) {
      titleRef.current.style.height = 'auto'
      titleRef.current.style.height = `${titleRef.current.scrollHeight}px`
    }
  }, [title, task])

  useEffect(() => {
    if (!noteRef.current) return
    noteRef.current.style.height = 'auto'
    noteRef.current.style.height = `${Math.max(noteRef.current.scrollHeight, 76) + 2}px`
  }, [note, task?.id])

  useEffect(() => {
    if (editingSubtask === null || !subtaskEditRef.current) return
    subtaskEditRef.current.style.height = 'auto'
    subtaskEditRef.current.style.height = `${subtaskEditRef.current.scrollHeight + 2}px`
  }, [editingSubtask, editingSubtaskValue])

  if (!task && !loading) return null
  if (!task) {
    return (
      <aside className="details-panel">
        <div className="details-loading"><span className="spinner" /> Opening task…</div>
      </aside>
    )
  }

  const planned = groups.find(g => g.config.role === 'planned')
  const important = groups.find(g => g.config.role === 'important')
  const myday = groups.find(g => g.config.role === 'myday')
  const allowedMembershipRoles = ['list', 'state', 'completed']
  const memberGroups = task.groups.filter(g => allowedMembershipRoles.includes(g.config.role || ''))
  const availableGroups = groups
    .filter(g => allowedMembershipRoles.includes(g.config.role || '') && !task.groups.some(x => x.id === g.id))
    .sort((a, b) => a.name.localeCompare(b.name))
  const logs = task.logs || []
  const visibleLogs = showAllLogs ? logs : logs.slice(0, 5)

  const apply = (updated: Task) => {
    setSubtasks(updated.subtasks)
    subtasksRef.current = updated.subtasks
    setTitle(updated.title)
    setNote(updated.note)
    onUpdated(updated)
    onRefreshGroups()
  }

  const commitTitle = async () => {
    const next = title.trim()
    if (!next) { setTitle(task.title); return }
    if (next === task.title) return
    try {
      setSaving(true)
      const res = await api.updateTask(task.id, { title: next })
      apply(res.task)
    } catch (err) {
      onError(err instanceof Error ? err.message : 'Save failed')
      setTitle(task.title)
    } finally { setSaving(false) }
  }

  const commitNote = async () => {
    if (note === task.note) return
    try {
      const res = await api.updateTask(task.id, { note })
      apply(res.task)
      onSuccess('Note saved')
    } catch (err) {
      onError(err instanceof Error ? err.message : 'Save failed')
      setNote(task.note)
    }
  }

  const saveSubtasks = (next: Task['subtasks']) => {
    const previous = subtasksRef.current
    subtasksRef.current = next
    setSubtasks(next)
    const taskID = task.id
    // Serialize saves so rapid edits and checkbox/delete actions cannot be
    // committed to the server out of order.
    subtaskSaveChain.current = subtaskSaveChain.current.then(async () => {
      try {
        const res = await api.updateTask(taskID, { subtasks: next })
        if (subtasksRef.current === next) apply(res.task)
      } catch (err) {
        if (subtasksRef.current === next) {
          subtasksRef.current = previous
          setSubtasks(previous)
        }
        onError(err instanceof Error ? err.message : 'Failed to save subtasks')
      }
    })
  }

  const reorderSubtask = (from: number, target: number, after: boolean) => {
    const current = subtasksRef.current
    if (from < 0 || from >= current.length || target < 0 || target > current.length || from === target) return
    const next = [...current]
    let insert = target + (after ? 1 : 0)
    const [moved] = next.splice(from, 1)
    if (from < insert) insert -= 1
    next.splice(Math.max(0, Math.min(insert, next.length)), 0, moved)
    saveSubtasks(next)
  }

  const clearSubtaskDrag = () => {
    setDraggingSubtask(null)
    setSubtaskDropIndex(null)
  }

  const addSubtask = () => {
    const value = newSubtask.trim()
    if (!value) return
    const next = [...subtasksRef.current, { title: value, done: false }]
    setNewSubtask('')
    saveSubtasks(next)
  }

  const startSubtaskEdit = (index: number) => {
    const target = subtasksRef.current[index]
    if (!target) return
    skipSubtaskBlur.current = false
    setEditingSubtask(index)
    setEditingSubtaskValue(target.title)
  }

  const commitSubtaskEdit = (index: number) => {
    const current = subtasksRef.current[index]
    const value = editingSubtaskValue.trim()
    setEditingSubtask(null)
    if (!current || !value || value === current.title) return
    saveSubtasks(subtasksRef.current.map((item, i) => i === index ? { ...item, title: value } : item))
  }

  const setDue = async (date: Date | null) => {
    setMenu(null)
    if (!date) {
      if (!task.due_group_id) return
      try {
        const res = await api.removeGroup(task.id, task.due_group_id)
        apply(res.task)
        onSuccess('Due date removed')
      } catch (err) { onError(err instanceof Error ? err.message : 'Action failed') }
      return
    }
    if (!planned) { onError('"Planned" group not found'); return }
    try {
      const ensured = await api.ensureGroup({
        name: dateGroupName(date),
        parent_id: planned.id,
        config: { role: 'date', deadline_at: atNoonISO(date), icon: 'calendar' },
      })
      const res = await api.addGroup(task.id, ensured.group.id)
      apply(res.task)
      onSuccess(`Due date set to ${dueLongLabel(res.task.due_at)}`)
    } catch (err) { onError(err instanceof Error ? err.message : 'Failed to set due date') }
  }

  const ensureScopedGroup = async (
    prefix: string,
    role: string,
    config: Record<string, unknown>,
  ) => {
    const name = `${prefix} · ${task.id.slice(0, 8)}`
    const existing = task.groups.find(g => g.config.role === role)
    if (existing) {
      const nextConfig: Record<string, unknown> = { ...existing.config, role }
      if (role === 'notify') {
        delete nextConfig.notify_at
        delete nextConfig.notify_cron
      }
      if (role === 'repeat') {
        delete nextConfig.spawn_cron
        delete nextConfig.spawn_target_group_ids
      }
      Object.assign(nextConfig, config)
      const updated = await api.updateGroup(existing.id, { config: nextConfig })
      return updated.group
    }
    const ensured = await api.ensureGroup({ name, config: { role, ...config } as any })
    return ensured.group
  }

  const setReminder = async (kind: 'today' | 'tomorrow' | 'weekly' | 'custom', custom?: string) => {
    let config: Record<string, unknown> = {}
    if (kind === 'today') config = { notify_at: atTimeISO(new Date(), 18, 0) }
    else if (kind === 'tomorrow') config = { notify_at: atTimeISO(addDays(new Date(), 1), 9, 0) }
    else if (kind === 'weekly') config = { notify_cron: '0 9 * * 1' }
    else if (custom) {
      const date = new Date(custom)
      if (Number.isNaN(date.getTime())) return
      config = { notify_at: date.toISOString() }
    }
    setMenu(null)
    try {
      const g = await ensureScopedGroup('Reminder', 'notify', config)
      const res = await api.addGroup(task.id, g.id)
      apply(res.task)
      onSuccess('Reminder set')
    } catch (err) { onError(err instanceof Error ? err.message : 'Failed to set reminder') }
  }

  const removeReminder = async () => {
    setMenu(null)
    if (!task.notify_group_id) return
    try {
      const res = await api.removeGroup(task.id, task.notify_group_id)
      apply(res.task)
      onRefreshGroups()
      onSuccess('Reminder removed')
    } catch (err) { onError(err instanceof Error ? err.message : 'Action failed') }
  }

  const setRepeat = async (cron: string) => {
    setMenu(null)
    if (!cron) return
    const defaultState = groups.find(g => g.config.role === 'state' && g.config.is_default)
    const list = task.groups.find(g => g.config.role === 'list')
    const targets = [defaultState?.id, list?.id].filter(Boolean) as string[]
    try {
      const g = await ensureScopedGroup('Repeat', 'repeat', {
        spawn_cron: cron,
        spawn_target_group_ids: targets,
      })
      const res = await api.addGroup(task.id, g.id)
      apply(res.task)
      onSuccess('Repeat schedule saved')
    } catch (err) { onError(err instanceof Error ? err.message : 'Failed to set repeat') }
  }

  const removeRepeat = async () => {
    setMenu(null)
    if (!task.repeat_group_id) return
    try {
      const res = await api.removeGroup(task.id, task.repeat_group_id)
      apply(res.task)
      onSuccess('Repeat stopped')
    } catch (err) { onError(err instanceof Error ? err.message : 'Action failed') }
  }

  const addToGroup = async (groupId: string) => {
    setMenu(null)
    try {
      const res = await api.addGroup(task.id, groupId)
      apply(res.task)
    } catch (err) { onError(err instanceof Error ? err.message : 'Failed to add to list') }
  }

  const removeFromGroup = async (groupId: string) => {
    try {
      const res = await api.removeGroup(task.id, groupId)
      apply(res.task)
    } catch (err) { onError(err instanceof Error ? err.message : 'Failed to remove from list') }
  }

  const onUpload = async (file: File) => {
    setUploading(true)
    try {
      const res = await api.upload(task.id, file)
      apply(res.task)
      onSuccess('Attachment uploaded')
    } catch (err) { onError(err instanceof Error ? err.message : 'Upload failed') }
    finally { setUploading(false) }
  }

  const removeAttachment = async (id: string) => {
    try {
      await api.deleteAttachment(id)
      const res = await api.getTask(task.id)
      apply(res.task)
      onSuccess('Attachment deleted')
    } catch (err) { onError(err instanceof Error ? err.message : 'Delete failed') }
  }

  return (
    <aside className="details-panel" data-task-id={task.id}>
      <header className="details-head">
        <div className="details-head__label">
          <span className="details-dot" /> Task Details
          {saving && <em>Saving…</em>}
        </div>
        <div className="details-head__actions">
          <button className="icon-button icon-button--small" onClick={() => onDelete(task)} title="Delete task"><Trash2 size={15} /></button>
          <button className="icon-button icon-button--small" onClick={onClose} aria-label="Close details"><X size={18} /></button>
        </div>
      </header>

      <div className="details-scroll">
        <div className="state-rail">
          <div className="state-rail__top">
            <span className="state-rail__label">{task.state?.flow_name || 'Workflow'}</span>
            <span className="state-current">
              <i className={`state-current__dot ${task.completed ? 'is-done' : ''}`} />
              {task.state?.name || 'Not in workflow'}
            </span>
          </div>
          <div className="state-flow">
            {task.state?.next_groups.length ? (
              <div className="state-flow__line">
                <span className="state-flow__caption">Next</span>
                {task.state.next_groups.map(g => <span key={g.id} className="state-flow__chip">{g.name}</span>)}
              </div>
            ) : (
              <div className="state-flow__line">
                <span className="state-flow__caption">{task.completed ? 'Final stage' : task.state ? 'No next stage' : 'No workflow'}</span>
              </div>
            )}
            {task.completed && task.state?.previous_groups.length ? (
              <div className="state-flow__line">
                <span className="state-flow__caption">Revert to</span>
                {task.state.previous_groups.map(g => <span key={g.id} className="state-flow__chip state-flow__chip--muted">{g.name}</span>)}
              </div>
            ) : null}
          </div>
          <button
            className="state-advance"
            onClick={() => onToggleState(task)}
            disabled={!!task.state && (task.completed ? task.state.previous_groups.length === 0 : task.state.next_groups.length === 0)}
          >
            {!task.state ? <><GitBranch size={14} /> Add to default workflow</> : task.completed ? <><CornerUpLeft size={14} /> {task.state.previous_groups.length > 1 ? 'Choose previous stage' : task.state.previous_groups.length === 1 ? `Revert to "${task.state.previous_groups[0].name}"` : 'Final stage'}</> : task.state.next_groups.length > 1 ? <><GitBranch size={14} /> Choose next stage</> : task.state.next_groups.length === 1 ? <><Check size={14} /> Advance to "${task.state.next_groups[0].name}" <ChevronRight size={13} /></> : <><Check size={14} /> Final stage</>}
          </button>
        </div>

        <textarea
          ref={titleRef}
          className={`details-title ${task.completed ? 'is-completed' : ''}`}
          value={title}
          rows={1}
          onChange={e => setTitle(e.target.value)}
          onBlur={() => void commitTitle()}
          onKeyDown={e => {
            if (e.key === 'Enter') { e.preventDefault(); (e.target as HTMLTextAreaElement).blur() }
          }}
          aria-label="Task title"
        />

        <div className="quick-pills">
          <button className={`quick-pill ${task.my_day ? 'is-on' : ''}`} onClick={() => onToggleMyDay(task)}>
            <Sun size={14} /> {task.my_day ? 'In My Day' : 'Add to My Day'}
          </button>
          <button className={`quick-pill ${task.important ? 'is-on quick-pill--star' : ''}`} onClick={() => onToggleImportant(task)}>
            <Star size={14} fill={task.important ? 'currentColor' : 'none'} /> {task.important ? 'Important' : 'Mark important'}
          </button>
          <span className="quick-spacer" />
          <span className="created-chip">Created {relativeTime(task.created_at)}</span>
        </div>

        <section className="detail-section">
          <header className="detail-section__head">
            <h3>Subtasks</h3>
            {subtasks.length > 0 && <span>{subtasks.filter(s => s.done).length}/{subtasks.length}</span>}
          </header>
          {subtasks.length > 0 && (
            <div className="subtask-progress"><i style={{ width: `${(subtasks.filter(s => s.done).length / subtasks.length) * 100}%` }} /></div>
          )}
          <div className="subtask-list">
            {subtasks.map((s, i) => (
              <div
                className={`subtask ${s.done ? 'is-done' : ''} ${editingSubtask === i ? 'is-editing' : ''} ${draggingSubtask === i ? 'is-dragging' : ''} ${subtaskDropIndex === i ? 'is-drop-target' : ''}`}
                key={`${s.title}-${i}`}
                onDragOver={e => {
                  if (draggingSubtask === null) return
                  e.preventDefault()
                  e.dataTransfer.dropEffect = 'move'
                  setSubtaskDropIndex(i)
                }}
                onDragLeave={() => setSubtaskDropIndex(current => current === i ? null : current)}
                onDrop={e => {
                  e.preventDefault()
                  const from = Number(e.dataTransfer.getData('text/subtask-index') || draggingSubtask)
                  const rect = e.currentTarget.getBoundingClientRect()
                  reorderSubtask(from, i, e.clientY > rect.top + rect.height / 2)
                  clearSubtaskDrag()
                }}
              >
                <span
                  className="subtask-grip"
                  draggable={editingSubtask !== i}
                  title="Drag to reorder"
                  onDragStart={e => {
                    if (editingSubtask === i) { e.preventDefault(); return }
                    setDraggingSubtask(i)
                    setSubtaskDropIndex(null)
                    e.dataTransfer.effectAllowed = 'move'
                    e.dataTransfer.setData('text/subtask-index', String(i))
                  }}
                  onDragEnd={clearSubtaskDrag}
                >
                  <GripVertical size={12} />
                </span>
                <button
                  className="subtask-check"
                  onClick={() => {
                    const next = subtasksRef.current.map((x, j) => j === i ? { ...x, done: !x.done } : x)
                    saveSubtasks(next)
                  }}
                  aria-label={s.done ? 'Mark incomplete' : 'Mark complete'}
                >
                  {s.done ? <Check size={11} /> : <Circle size={9} />}
                </button>
                {editingSubtask === i ? (
                  <textarea
                    ref={subtaskEditRef}
                    className="subtask-edit"
                    value={editingSubtaskValue}
                    rows={1}
                    autoFocus
                    onFocus={e => e.currentTarget.select()}
                    onChange={e => setEditingSubtaskValue(e.target.value)}
                    onBlur={() => {
                      if (skipSubtaskBlur.current) { skipSubtaskBlur.current = false; return }
                      commitSubtaskEdit(i)
                    }}
                    onKeyDown={e => {
                      if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
                        e.preventDefault()
                        e.currentTarget.blur()
                      } else if (e.key === 'Escape') {
                        e.preventDefault()
                        skipSubtaskBlur.current = true
                        setEditingSubtask(null)
                      }
                    }}
                    aria-label="Edit subtask"
                    title="Ctrl/Cmd + Enter to save, Esc to cancel"
                  />
                ) : (
                  <button
                    className="subtask-title"
                    title="Click to edit subtask"
                    onClick={() => startSubtaskEdit(i)}
                  >{s.title}</button>
                )}
                <button
                  className="subtask-remove"
                  onClick={() => saveSubtasks(subtasksRef.current.filter((_, j) => j !== i))}
                  aria-label="Delete subtask"
                ><X size={12} /></button>
              </div>
            ))}
            {draggingSubtask !== null && (
              <div
                className={`subtask-drop-tail ${subtaskDropIndex === subtasks.length ? 'is-over' : ''}`}
                onDragOver={e => { e.preventDefault(); setSubtaskDropIndex(subtasks.length) }}
                onDrop={e => {
                  e.preventDefault()
                  const from = Number(e.dataTransfer.getData('text/subtask-index') || draggingSubtask)
                  reorderSubtask(from, subtasks.length, false)
                  clearSubtaskDrag()
                }}
              >
                Drop here to move to end
              </div>
            )}
          </div>
          <div className="subtask-add">
            <Plus size={14} />
            <input
              value={newSubtask}
              onChange={e => setNewSubtask(e.target.value)}
              onKeyDown={e => { if (e.key === 'Enter' && !e.nativeEvent.isComposing) { e.preventDefault(); addSubtask() } }}
              placeholder="Add subtask"
            />
          </div>
        </section>

        <section className="detail-actions" ref={popoverRef}>
          <div className="action-row-wrap">
            <button className={`detail-row ${menu === 'due' ? 'is-active' : ''}`} onClick={() => setMenu(menu === 'due' ? null : 'due')}>
              <span className="detail-row__icon detail-row__icon--calendar"><CalendarDays size={16} /></span>
              <span className="detail-row__label">Due Date</span>
              <span className={`detail-row__value ${task.due_at && startOfDay(new Date(task.due_at)) < startOfDay(new Date()) && !task.completed ? 'is-overdue' : ''}`}>
                {task.due_at ? dueLongLabel(task.due_at) : 'Not set'}
              </span>
              <ChevronDown size={14} className="detail-row__chevron" />
            </button>
            {menu === 'due' && (
              <div className="popover popover--left">
                <div className="popover-head">Set Due Date</div>
                <button onClick={() => void setDue(new Date())}><CalendarDays size={15} /> Today <em>{new Date().getDate()}</em></button>
                <button onClick={() => void setDue(addDays(new Date(), 1))}><CalendarDays size={15} /> Tomorrow</button>
                <button onClick={() => {
                  const d = new Date()
                  const diff = (6 - d.getDay() + 7) % 7
                  void setDue(addDays(d, diff))
                }}><CalendarDays size={15} /> This weekend</button>
                <button onClick={() => {
                  const d = new Date()
                  const diff = (1 - d.getDay() + 7) % 7
                  void setDue(addDays(d, diff || 7))
                }}><CalendarDays size={15} /> Next Monday</button>
                <div className="popover-separator" />
                <label className="popover-custom">
                  <span>Custom</span>
                  <input type="date" onChange={e => { if (e.target.value) { const d = new Date(`${e.target.value}T12:00:00`); void setDue(d) } }} />
                </label>
                {task.due_at && <button className="popover-danger" onClick={() => void setDue(null)}><X size={14} /> Remove due date</button>}
              </div>
            )}
          </div>

          <div className="action-row-wrap">
            <button className={`detail-row ${menu === 'remind' ? 'is-active' : ''}`} onClick={() => setMenu(menu === 'remind' ? null : 'remind')}>
              <span className="detail-row__icon detail-row__icon--bell"><Bell size={16} /></span>
              <span className="detail-row__label">Reminder</span>
              <span className="detail-row__value">
                {task.reminder_at ? `${dueLongLabel(task.reminder_at)} ${formatClock(task.reminder_at)}` : task.reminder_cron ? cronLabel(task.reminder_cron) : 'Not set'}
              </span>
              <ChevronDown size={14} className="detail-row__chevron" />
            </button>
            {menu === 'remind' && (
              <div className="popover popover--left">
                <div className="popover-head">Remind me</div>
                <button onClick={() => void setReminder('today')}><Clock3 size={15} /> Today at 18:00</button>
                <button onClick={() => void setReminder('tomorrow')}><Clock3 size={15} /> Tomorrow at 09:00</button>
                <button onClick={() => void setReminder('weekly')}><Repeat2 size={15} /> Mondays at 09:00</button>
                <div className="popover-separator" />
                <label className="popover-custom">
                  <span>Custom</span>
                  <input type="datetime-local" onChange={e => { if (e.target.value) void setReminder('custom', e.target.value) }} />
                </label>
                {task.notify_group_id && <button className="popover-danger" onClick={() => void removeReminder()}><X size={14} /> Remove reminder</button>}
              </div>
            )}
          </div>

          <div className="action-row-wrap">
            <button className={`detail-row ${menu === 'repeat' ? 'is-active' : ''}`} onClick={() => setMenu(menu === 'repeat' ? null : 'repeat')}>
              <span className="detail-row__icon detail-row__icon--repeat"><Repeat2 size={16} /></span>
              <span className="detail-row__label">Repeat</span>
              <span className="detail-row__value">{task.repeat_cron ? cronLabel(task.repeat_cron) : 'Never'}</span>
              <ChevronDown size={14} className="detail-row__chevron" />
            </button>
            {menu === 'repeat' && (
              <div className="popover popover--left">
                <div className="popover-head">Repeat schedule</div>
                <button onClick={() => void setRepeat('0 9 * * *')}><Repeat2 size={15} /> Daily at 09:00</button>
                <button onClick={() => void setRepeat('0 9 * * 1')}><Repeat2 size={15} /> Mondays at 09:00</button>
                <button onClick={() => void setRepeat('0 9 1 * *')}><Repeat2 size={15} /> 1st of month at 09:00</button>
                {task.repeat_group_id && <><div className="popover-separator" /><button className="popover-danger" onClick={() => void removeRepeat()}><X size={14} /> Stop repeating</button></>}
              </div>
            )}
          </div>

          <div className="action-row-wrap">
            <button className={`detail-row ${menu === 'groups' ? 'is-active' : ''}`} onClick={() => setMenu(menu === 'groups' ? null : 'groups')}>
              <span className="detail-row__icon detail-row__icon--folder"><FolderKanban size={16} /></span>
              <span className="detail-row__label">Groups</span>
              <span className="detail-row__value detail-row__value--chips">
                {memberGroups.length > 0 ? memberGroups.map(g => g.name).join(', ') : 'None'}
              </span>
              <Plus size={14} className="detail-row__chevron" />
            </button>
            {menu === 'groups' && (
              <div className="popover popover--left">
                {memberGroups.length > 0 && (
                  <>
                    <div className="popover-head">Current groups</div>
                    {memberGroups.map(g => (
                      <div key={g.id} className="popover-current">
                        <span><FolderKanban size={14} /> {g.name}</span>
                        <button onClick={() => void removeFromGroup(g.id)} title="Remove from group"><X size={12} /></button>
                      </div>
                    ))}
                    <div className="popover-separator" />
                  </>
                )}
                <div className="popover-head">Add group</div>
                {availableGroups.length === 0 && <p className="popover-empty">All available groups are already linked</p>}
                {availableGroups.map(g => (
                  <button key={g.id} onClick={() => void addToGroup(g.id)}><FolderKanban size={15} /> {g.name}</button>
                ))}
              </div>
            )}
          </div>
        </section>

        <section className="detail-section">
          <header className="detail-section__head">
            <h3>Notes</h3>
            <span>Plain text</span>
          </header>
          <textarea
            ref={noteRef}
            className="note-area"
            value={note}
            onChange={e => setNote(e.target.value)}
            onBlur={() => void commitNote()}
            placeholder="Add context, ideas, or next steps…"
            rows={1}
          />
        </section>

        <section className="detail-section">
          <header className="detail-section__head">
            <h3>Attachments</h3>
            <button className="mini-link" onClick={() => fileRef.current?.click()}>
              <Upload size={12} /> Upload
            </button>
            <input ref={fileRef} type="file" hidden onChange={e => {
              const file = e.target.files?.[0]
              if (file) void onUpload(file)
              e.target.value = ''
            }} />
          </header>
          {uploading && <div className="uploading"><span className="spinner" /> Uploading…</div>}
          {task.attachments.length === 0 ? (
            <button className="attachment-empty" onClick={() => fileRef.current?.click()}>
              <Paperclip size={18} />
              <span>Add an attachment</span>
              <em>Images, documents, or archives up to 32 MB</em>
            </button>
          ) : (
            <div className="attachment-list">
              {task.attachments.map(a => (
                <div className="attachment-row" key={a.id}>
                  <span className="attachment-icon"><File size={16} /></span>
                  <button
                    className="attachment-name"
                    title="Preview attachment"
                    onClick={() => setPreviewAttachment(a)}
                  >
                    {a.file_name}
                    <em>{humanFileSize(a.file_size)}</em>
                  </button>
                  <div className="attachment-actions">
                    <button
                      className="attachment-download"
                      title="Download attachment"
                      aria-label="Download attachment"
                      onClick={() => void api.downloadAttachment(a.id, a.file_name).catch(err => onError(err instanceof Error ? err.message : 'Download failed'))}
                    >
                      <Download size={13} />
                    </button>
                    <button className="attachment-remove" onClick={() => void removeAttachment(a.id)} aria-label="Delete attachment"><X size={13} /></button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="detail-section">
          <header className="detail-section__head">
            <h3><History size={14} /> Activity</h3>
            <span>{logs.length}</span>
          </header>
          <div className="timeline">
            {visibleLogs.map((log, idx) => (
              <div className="timeline-item" key={log.id}>
                <span className={`timeline-dot ${idx === 0 ? 'is-latest' : ''}`} />
                <div>
                  <p>{logText(log.event_type, log.payload)}</p>
                  <span>{relativeTime(log.occurred_at)}</span>
                </div>
              </div>
            ))}
          </div>
          {logs.length > 5 && (
            <button className="timeline-more" onClick={() => setShowAllLogs(v => !v)}>
              {showAllLogs ? 'Show less' : `View all ${logs.length}`}
            </button>
          )}
        </section>

      </div>
      <AttachmentPreview
        attachment={previewAttachment}
        taskTitle={task.title}
        onClose={() => setPreviewAttachment(null)}
      />
    </aside>
  )
}
