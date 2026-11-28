import { useEffect, useRef, useState, type DragEvent } from 'react'
import {
  CalendarDays,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Eye,
  EyeOff,
  GripVertical,
  LayoutList,
  MoreHorizontal,
  Pencil,
  Plus,
  Search,
  Star,
  Sun,
  Trash2,
  X,
  FolderPlus,
} from 'lucide-react'
import type { Task, TaskGroup } from '../types'
import { GroupIcon } from './GroupIcon'
import { BrandMark } from './BrandMark'
import { countDescendants } from '../lib/utils'

type ViewKind = { kind: 'all' } | { kind: 'group'; id: string } | { kind: 'search'; q: string }

type Props = {
  groups: TaskGroup[]
  tasks: Task[]
  allTaskCount: number
  activeId: string | null
  activeKind: 'group' | 'all' | 'search'
  onSelectGroup: (id: string) => void
  onSelectAll: () => void
  search: string
  onSearch: (value: string) => void
  onCreateGroup: (parentId?: string | null) => void
  onRenameGroup: (group: TaskGroup) => void
  onDeleteGroup: (group: TaskGroup) => void
  onToggleHidden: (group: TaskGroup) => void
  onReorderGroup: (draggedId: string, targetId: string) => void
  onTaskDrop: (taskId: string, sourceGroupId: string, targetGroupId: string) => void
  collapsed: boolean
  onCloseMobile: () => void
}

const SMART_ROLES = ['myday', 'important', 'planned']

export function Sidebar({
  groups,
  tasks,
  allTaskCount,
  activeId,
  activeKind,
  onSelectGroup,
  onSelectAll,
  search,
  onSearch,
  onCreateGroup,
  onRenameGroup,
  onDeleteGroup,
  onToggleHidden,
  onReorderGroup,
  onTaskDrop,
  collapsed,
  onCloseMobile,
}: Props) {
  const [folders, setFolders] = useState<Record<string, boolean>>({})
  const [menuFor, setMenuFor] = useState<string | null>(null)
  const [showHidden, setShowHidden] = useState(false)
  const [dragId, setDragId] = useState<string | null>(null)
  const [dropId, setDropId] = useState<string | null>(null)
  const [taskOverId, setTaskOverId] = useState<string | null>(null)
  const searchRef = useRef<HTMLInputElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null
      const typing = !!target && (['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName) || target.isContentEditable)
      const modal = !!document.querySelector('.modal-layer')
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        searchRef.current?.focus()
        searchRef.current?.select()
        return
      }
      if (!modal && !typing && !e.metaKey && !e.ctrlKey && !e.altKey && e.key.toLowerCase() === 'f') {
        e.preventDefault()
        searchRef.current?.focus()
        searchRef.current?.select()
      }
    }
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [])

  useEffect(() => {
    const clear = () => setTaskOverId(null)
    window.addEventListener('dragend', clear)
    return () => window.removeEventListener('dragend', clear)
  }, [])

  const canDropTask = (group: TaskGroup) => {
    const role = group.config.role || 'list'
    return ['list', 'state', 'completed', 'myday', 'important'].includes(role)
  }
  const isTaskDrag = (e: DragEvent<HTMLElement>) => Array.from(e.dataTransfer.types).includes('text/task-id')
  const taskDragOver = (e: DragEvent<HTMLElement>, group: TaskGroup) => {
    if (!isTaskDrag(e) || !canDropTask(group)) return
    e.preventDefault()
    e.stopPropagation()
    e.dataTransfer.dropEffect = 'move'
    setTaskOverId(group.id)
  }
  const taskDragLeave = () => setTaskOverId(null)
  const taskDrop = (e: DragEvent<HTMLElement>, group: TaskGroup) => {
    if (!isTaskDrag(e) || !canDropTask(group)) return
    e.preventDefault()
    e.stopPropagation()
    const taskId = e.dataTransfer.getData('text/task-id')
    const sourceGroupId = e.dataTransfer.getData('text/task-source-group')
    setTaskOverId(null)
    if (taskId) onTaskDrop(taskId, sourceGroupId, group.id)
  }

  useEffect(() => {
    if (!menuFor) return
    const close = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) setMenuFor(null)
    }
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [menuFor])

  const myday = groups.find(g => g.config.role === 'myday')
  const important = groups.find(g => g.config.role === 'important')
  const planned = groups.find(g => g.config.role === 'planned')
  const completed = groups.find(g => g.config.role === 'completed')
  const hasHidden = groups.some(g => g.config.hidden)
  const stateGroups = (() => {
    const candidates = groups
      .filter(g => g.config.role === 'state' && (showHidden || !g.config.hidden))
      .sort((a, b) => a.sort_order.localeCompare(b.sort_order))
    const byID = new Map(candidates.map(g => [g.id, g]))
    const incoming = new Set(candidates.map(g => g.config.next_group_id).filter(Boolean) as string[])
    let current: TaskGroup | undefined = candidates.find(g => g.config.is_default) || candidates.find(g => !incoming.has(g.id)) || candidates[0]
    const ordered: TaskGroup[] = []
    const seen = new Set<string>()
    while (current && !seen.has(current.id)) {
      seen.add(current.id)
      ordered.push(current)
      current = current.config.next_group_id ? byID.get(current.config.next_group_id) : undefined
    }
    for (const group of candidates) {
      if (!seen.has(group.id)) ordered.push(group)
    }
    return ordered
  })()
  const roots = groups.filter(g => !g.parent_id && (showHidden || !g.config.hidden) && g.config.role !== 'state' && g.config.role !== 'completed' && g.config.role !== 'date' && g.config.role !== 'notify' && g.config.role !== 'repeat' && !SMART_ROLES.includes(g.config.role || '') && g.config.role !== 'planned')
  const childrenOf = (id: string) => groups.filter(g => g.parent_id === id && (showHidden || !g.config.hidden)).sort((a, b) => a.sort_order.localeCompare(b.sort_order))

  const activeCount = (g: TaskGroup) => {
    if (g.config.role === 'completed') return g.total_count
    if (g.config.role === 'planned' || g.config.role === 'folder') return countDescendants(groups, g.id)
    return g.task_count
  }

  const select = (id: string) => {
    onSelectGroup(id)
    onCloseMobile()
  }

  const toggleFolder = (id: string) => setFolders(prev => ({ ...prev, [id]: !(prev[id] ?? true) }))

  const renderRow = (g: TaskGroup, depth = 0, isChild = false) => {
    const kids = childrenOf(g.id)
    const isFolder = g.config.role === 'folder' || kids.length > 0
    const isState = g.config.role === 'state'
    const open = folders[g.id] ?? true
    const active = activeKind === 'group' && activeId === g.id
    return (
      <div key={g.id} className="tree-branch">
        <div
          data-group-id={g.id}
          className={`nav-row nav-row--tree ${active ? 'is-active' : ''} ${dropId === g.id ? 'is-drop-target' : ''} ${taskOverId === g.id ? 'is-task-drop-target' : ''} ${g.config.hidden ? 'is-hidden-group' : ''}`}
          style={{ paddingLeft: `${10 + depth * 14}px` }}
          draggable
          onDragStart={e => {
            setDragId(g.id)
            e.dataTransfer.effectAllowed = 'move'
            e.dataTransfer.setData('text/group-id', g.id)
          }}
          onDragEnd={() => { setDragId(null); setDropId(null) }}
          onDragOver={e => {
            if (isTaskDrag(e)) { taskDragOver(e, g); return }
            if (!dragId || dragId === g.id) return
            e.preventDefault()
            setDropId(g.id)
          }}
          onDragLeave={e => {
            if (isTaskDrag(e)) taskDragLeave()
            else setDropId(current => current === g.id ? null : current)
          }}
          onDrop={e => {
            if (isTaskDrag(e)) { taskDrop(e, g); return }
            e.preventDefault()
            const dragged = e.dataTransfer.getData('text/group-id') || dragId
            if (dragged && dragged !== g.id) onReorderGroup(dragged, g.id)
            setDragId(null)
            setDropId(null)
          }}
          onClick={() => select(g.id)}
        >
          {isFolder ? (
            <button
              className="tree-chevron"
              onClick={e => { e.stopPropagation(); toggleFolder(g.id) }}
              aria-label={open ? 'Collapse' : 'Expand'}
            >
              {open ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
            </button>
          ) : (
            <span className="tree-chevron tree-chevron--empty" />
          )}
          <span className={`nav-icon nav-icon--group ${g.config.color ? 'has-color' : ''}`} style={g.config.color ? { color: g.config.color } : undefined}>
            <GroupIcon group={g} size={16} open={isFolder && open} />
          </span>
          <span className="nav-label">{g.name}</span>
          {activeCount(g) > 0 && <span className="nav-count">{activeCount(g)}</span>}
          {!isState && <span className="nav-grip"><GripVertical size={13} /></span>}
          <button
            className="nav-more"
            aria-label="List options"
            onClick={e => { e.stopPropagation(); setMenuFor(menuFor === g.id ? null : g.id) }}
          >
            <MoreHorizontal size={15} />
          </button>
          {menuFor === g.id && (
            <div className="context-menu" ref={menuRef} onClick={e => e.stopPropagation()} style={{ top: 32, left: `${24 + depth * 14}px` }}>
              {isFolder && (
                <button onClick={() => { setMenuFor(null); onCreateGroup(g.id) }}>
                  <FolderPlus size={15} /> New sub-list
                </button>
              )}
              <button onClick={() => { setMenuFor(null); onRenameGroup(g) }}>
                <Pencil size={15} /> Rename
              </button>
              <button onClick={() => { setMenuFor(null); onToggleHidden(g) }}>
                {g.config.hidden ? <Eye size={15} /> : <EyeOff size={15} />} {g.config.hidden ? 'Show group' : 'Hide group'}
              </button>
              <button className="danger" onClick={() => { setMenuFor(null); onDeleteGroup(g) }}>
                <Trash2 size={15} /> Delete list
              </button>
            </div>
          )}
        </div>
        {isFolder && open && kids.length > 0 && (
          <div className="tree-children">
            {kids.map(child => renderRow(child, depth + 1, true))}
          </div>
        )}
        {isFolder && open && kids.length === 0 && isChild && (
          <div className="tree-empty" style={{ paddingLeft: `${38 + depth * 14}px` }}>Empty folder</div>
        )}
      </div>
    )
  }

  return (
    <aside className={`sidebar ${collapsed ? 'is-collapsed' : ''}`}>
      <div className="sidebar-top">
        <div className="brand">
          <BrandMark size={31} />
          <div className="brand-copy">
            <span className="brand-name">p2611001</span>
          </div>
          <button className="icon-button sidebar-close" onClick={onCloseMobile} aria-label="Close menu"><X size={18} /></button>
        </div>

        <label className="search-box">
          <Search size={16} />
          <input
            ref={searchRef}
            value={search}
            onChange={e => onSearch(e.target.value)}
            placeholder="Search tasks & notes"
            aria-label="Search tasks & notes"
          />
          {search ? (
            <button onClick={() => onSearch('')} aria-label="Clear search"><X size={14} /></button>
          ) : (
            <span className="search-kbd" title="Press F to search">F</span>
          )}
        </label>
      </div>

      <div className="sidebar-scroll">
        <div className="nav-section">
          {myday && (
            <button
              data-group-id={myday.id}
              className={`nav-row nav-row--smart ${activeKind === 'group' && activeId === myday.id ? 'is-active' : ''} ${taskOverId === myday.id ? 'is-task-drop-target' : ''}`}
              onClick={() => select(myday.id)}
              onDragOver={e => taskDragOver(e, myday)}
              onDragLeave={taskDragLeave}
              onDrop={e => taskDrop(e, myday)}
            >
              <span className="nav-icon nav-icon--sun"><Sun size={17} /></span>
              <span className="nav-label">My Day</span>
              <span className="nav-count">{myday.task_count}</span>
            </button>
          )}
          {important && (
            <button
              data-group-id={important.id}
              className={`nav-row nav-row--smart ${activeKind === 'group' && activeId === important.id ? 'is-active' : ''} ${taskOverId === important.id ? 'is-task-drop-target' : ''}`}
              onClick={() => select(important.id)}
              onDragOver={e => taskDragOver(e, important)}
              onDragLeave={taskDragLeave}
              onDrop={e => taskDrop(e, important)}
            >
              <span className="nav-icon nav-icon--star"><Star size={17} /></span>
              <span className="nav-label">Important</span>
              <span className="nav-count">{important.task_count}</span>
            </button>
          )}
          {planned && (
            <button data-group-id={planned.id} className={`nav-row nav-row--smart ${activeKind === 'group' && activeId === planned.id ? 'is-active' : ''}`} onClick={() => select(planned.id)}>
              <span className="nav-icon nav-icon--calendar"><CalendarDays size={17} /></span>
              <span className="nav-label">Planned</span>
              <span className="nav-count">{countDescendants(groups, planned.id)}</span>
            </button>
          )}
          <button className={`nav-row nav-row--smart ${activeKind === 'all' ? 'is-active' : ''}`} onClick={() => { onSelectAll(); onCloseMobile() }}>
            <span className="nav-icon nav-icon--all"><LayoutList size={17} /></span>
            <span className="nav-label">All Tasks</span>
            <span className="nav-count">{allTaskCount}</span>
          </button>
        </div>

        <div className="nav-divider" />

        {stateGroups.length > 0 && (
          <>
            <div className="nav-section">
              <div className="nav-heading">
                <span>Status</span>
              </div>
              <div className="tree">
                {stateGroups.map(g => renderRow(g))}
              </div>
            </div>
            <div className="nav-divider" />
          </>
        )}

        <div className="nav-section">
          <div className="nav-heading">
            <span>My Lists</span>
            <div className="nav-heading__actions">
              {hasHidden && (
                <button
                  className={`mini-add ${showHidden ? 'is-on' : ''}`}
                  aria-label={showHidden ? 'Hide hidden groups' : 'Show hidden groups'}
                  title={showHidden ? 'Hide hidden groups' : 'Show hidden groups'}
                  onClick={() => setShowHidden(v => !v)}
                >
                  {showHidden ? <Eye size={14} /> : <EyeOff size={14} />}
                </button>
              )}
              <button className="mini-add" aria-label="New list" onClick={() => onCreateGroup(null)}><Plus size={14} /></button>
            </div>
          </div>
          <div className="tree">
            {roots.map(g => renderRow(g))}
          </div>
        </div>

        {completed && (showHidden || !completed.config.hidden) && (
          <>
            <div className="nav-divider" />
            <div className="nav-section">
              <div
                data-group-id={completed.id}
                className={`nav-row nav-row--smart nav-row--muted ${activeKind === 'group' && activeId === completed.id ? 'is-active' : ''} ${taskOverId === completed.id ? 'is-task-drop-target' : ''} ${completed.config.hidden ? 'is-hidden-group' : ''}`}
                role="button"
                tabIndex={0}
                onClick={() => select(completed.id)}
                onKeyDown={e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); select(completed.id) } }}
                onDragOver={e => taskDragOver(e, completed)}
                onDragLeave={taskDragLeave}
                onDrop={e => taskDrop(e, completed)}
              >
                <span className="nav-icon nav-icon--done"><CheckCircle2 size={17} /></span>
                <span className="nav-label">Completed</span>
                <span className="nav-count">{completed.total_count}</span>
                <button
                  className="nav-more"
                  aria-label="Completed group options"
                  onClick={e => { e.stopPropagation(); setMenuFor(menuFor === completed.id ? null : completed.id) }}
                >
                  <MoreHorizontal size={15} />
                </button>
                {menuFor === completed.id && (
                  <div className="context-menu" ref={menuRef} onClick={e => e.stopPropagation()} style={{ top: 32, left: 24 }}>
                    <button onClick={() => { setMenuFor(null); onToggleHidden(completed) }}>
                      {completed.config.hidden ? <Eye size={15} /> : <EyeOff size={15} />} {completed.config.hidden ? 'Show group' : 'Hide group'}
                    </button>
                  </div>
                )}
              </div>
            </div>
          </>
        )}
      </div>

    </aside>
  )
}
