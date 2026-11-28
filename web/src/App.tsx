import { useCallback, useEffect, useRef, useState, type MouseEvent as ReactMouseEvent } from 'react'
import { AlertTriangle, CheckCircle2, Clipboard, Copy, Eye, EyeOff, FolderPlus, GitBranch, Minus, MoveRight, Pencil, Plus, RefreshCw, Scissors, Star, Sun, Trash2 } from 'lucide-react'
import { api, onUnauthorized } from './api'
import type { AuthUser, FlowOption, MenuConfig, Suggestions, Task, TaskGroup } from './types'
import { Sidebar } from './components/Sidebar'
import { MainPane } from './components/MainPane'
import { DetailsPanel } from './components/DetailsPanel'
import { GroupDialog, type GroupSaveInput } from './components/GroupDialog'
import { GroupManagerDialog } from './components/GroupManagerDialog'
import { ConfirmDialog } from './components/Modal'
import { ToastStack, type ToastItem } from './components/Toast'
import { LoginPage } from './components/LoginPage'
import { UserMenu } from './components/UserMenu'
import { PasswordDialog } from './components/PasswordDialog'
import { BranchDialog } from './components/BranchDialog'
import { ContextMenu, type ContextMenuItem } from './components/ContextMenu'
import { BrandMark } from './components/BrandMark'
import { applyTheme, initialTheme, type Theme } from './lib/theme'
import { rankBetween, rankAfter } from './lib/rank'

type View = { kind: 'group'; id: string } | { kind: 'all' } | { kind: 'search'; q: string }

type DialogState = {
  open: boolean
  mode: 'create' | 'rename'
  group?: TaskGroup | null
  parentId?: string | null
}

type ConfirmState =
  | { kind: 'task'; task: Task }
  | { kind: 'group'; group: TaskGroup }
  | null

function readHash(): View | null {
  const hash = window.location.hash
  if (hash.startsWith('#/g/')) return { kind: 'group', id: decodeURIComponent(hash.slice(4)) }
  if (hash === '#/all') return { kind: 'all' }
  if (hash.startsWith('#/search')) {
    const q = new URLSearchParams(hash.split('?')[1] || '').get('q') || ''
    return { kind: 'search', q }
  }
  return null
}

function writeHash(v: View) {
  if (v.kind === 'group') window.location.hash = `#/g/${v.id}`
  else if (v.kind === 'all') window.location.hash = '#/all'
  else window.location.hash = `#/search?q=${encodeURIComponent(v.q)}`
}

function fallbackMenuConfig(groups: TaskGroup[]): MenuConfig {
  const membership_actions = []
  for (const group of groups) {
    const role = group.config.role
    if (role === 'myday' || role === 'important') {
      membership_actions.push({
        id: role, target: group.name, mode: 'toggle' as const, label: group.name,
        order: role === 'myday' ? 10 : 20, enabled: true,
      })
    }
  }
  return { version: 1, show_move: true, show_flow: true, membership_actions, move_rules: [] }
}

function Workspace({
  user,
  theme,
  onToggleTheme,
  onLogout,
}: {
  user: AuthUser
  theme: Theme
  onToggleTheme: () => void
  onLogout: () => void
}) {
  const [groups, setGroups] = useState<TaskGroup[]>([])
  const [allTasks, setAllTasks] = useState<Task[]>([])
  const [tasks, setTasks] = useState<Task[]>([])
  const [view, setView] = useState<View | null>(null)
  const [loading, setLoading] = useState(true)
  const [fatal, setFatal] = useState<string | null>(null)
  const groupsRef = useRef<TaskGroup[]>([])
  const viewRef = useRef<View | null>(null)
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [detail, setDetail] = useState<Task | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [suggestions, setSuggestions] = useState<Suggestions | null>(null)
  const [suggestionsHidden, setSuggestionsHidden] = useState(false)
  const [search, setSearch] = useState('')
  const searchTimer = useRef<number | null>(null)
  const [toasts, setToasts] = useState<ToastItem[]>([])
  const toastId = useRef(1)
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [dialog, setDialog] = useState<DialogState>({ open: false, mode: 'create' })
  const [groupManagerOpen, setGroupManagerOpen] = useState(false)
  const [menuConfig, setMenuConfig] = useState<MenuConfig | null>(null)
  const [userMenuOpen, setUserMenuOpen] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  const [branch, setBranch] = useState<{ task: Task; mode: 'next' | 'previous'; options: FlowOption[] } | null>(null)
  const [contextMenu, setContextMenu] = useState<{ x: number; y: number; items: ContextMenuItem[] } | null>(null)
  const [confirm, setConfirm] = useState<ConfirmState>(null)
  const reloadTimer = useRef<number | null>(null)

  groupsRef.current = groups
  viewRef.current = view

  const pushToast = useCallback((message: string, tone: ToastItem['tone'] = 'info') => {
    const id = toastId.current++
    setToasts(prev => [...prev, { id, message, tone }])
    window.setTimeout(() => setToasts(prev => prev.filter(t => t.id !== id)), 3800)
  }, [])

  const refreshGroups = useCallback(async () => {
    try {
      const data = await api.listGroups()
      setGroups(data.groups)
      groupsRef.current = data.groups
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to sync lists', 'error')
    }
  }, [pushToast])

  const refreshMenuConfig = useCallback(async () => {
    try {
      const data = await api.getContextMenu()
      setMenuConfig(data.definition)
    } catch { /* keep the previous or fallback config */ }
  }, [])

  const refreshOverview = useCallback(async () => {
    try {
      const data = await api.listTasks()
      setAllTasks(data.tasks)
    } catch { /* transient */ }
  }, [])

  const loadCurrent = useCallback(async (silent = false) => {
    const v = viewRef.current
    if (!v) return
    if (!silent) setLoading(true)
    try {
      if (v.kind === 'all') {
        const data = await api.listTasks()
        setTasks(data.tasks)
        setSuggestions(null)
      } else if (v.kind === 'search') {
        const data = await api.listTasks(v.q)
        setTasks(data.tasks)
        setSuggestions(null)
      } else {
        const group = groupsRef.current.find(g => g.id === v.id)
        if (!group) return
        const includeChildren = group.config.role === 'planned' || group.config.role === 'folder'
        const data = await api.groupTasks(group.id, includeChildren)
        if (viewRef.current?.kind !== 'group' || viewRef.current.id !== group.id) return
        setTasks(data.tasks)
        if (group.config.role === 'myday') {
          const s = await api.suggestions(group.id)
          setSuggestions(s)
        } else {
          setSuggestions(null)
        }
      }
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to load tasks', 'error')
    } finally {
      if (!silent) setLoading(false)
    }
  }, [pushToast])

  const reloadSoon = useCallback(() => {
    if (reloadTimer.current) window.clearTimeout(reloadTimer.current)
    reloadTimer.current = window.setTimeout(() => {
      void refreshGroups()
      void refreshOverview()
      void loadCurrent(true)
    }, 220)
  }, [refreshGroups, refreshOverview, loadCurrent])

  useEffect(() => {
    let cancelled = false
    const boot = async () => {
      try {
        const [data, menuData] = await Promise.all([
          api.listGroups(),
          api.getContextMenu().catch(() => null),
        ])
        if (cancelled) return
        setGroups(data.groups)
        groupsRef.current = data.groups
        setMenuConfig(menuData?.definition || fallbackMenuConfig(data.groups))
        const initial = readHash()
        if (initial && (initial.kind !== 'group' || data.groups.some(g => g.id === initial.id))) {
          setView(initial)
          viewRef.current = initial
          if (initial.kind === 'search') setSearch(initial.q)
        } else {
          const myday = data.groups.find(g => g.config.role === 'myday')
          const fallback: View = myday && myday.total_count > 0 ? { kind: 'group', id: myday.id } : { kind: 'all' }
          setView(fallback)
          viewRef.current = fallback
          writeHash(fallback)
        }
        void refreshOverview()
      } catch (err) {
        if (!cancelled) setFatal(err instanceof Error ? err.message : 'Unable to connect to backend API')
      }
    }
    void boot()
    return () => { cancelled = true }
  }, [refreshOverview])

  useEffect(() => {
    const onHash = () => {
      const v = readHash()
      if (v) {
        setView(v)
        viewRef.current = v
        if (v.kind === 'search') setSearch(v.q)
        else setSearch('')
      }
    }
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  useEffect(() => {
    if (!view) return
    void loadCurrent(false)
  }, [view, loadCurrent])

  useEffect(() => {
    return () => {
      if (searchTimer.current) window.clearTimeout(searchTimer.current)
      if (reloadTimer.current) window.clearTimeout(reloadTimer.current)
    }
  }, [])

  const navigate = useCallback((next: View, clearSearch = false) => {
    if (clearSearch) {
      setSearch('')
      if (searchTimer.current) window.clearTimeout(searchTimer.current)
    }
    setView(next)
    viewRef.current = next
    writeHash(next)
  }, [])

  const activeGroup = view?.kind === 'group' ? groups.find(g => g.id === view.id) : undefined
  const activeRole = activeGroup?.config.role

  const selectGroup = useCallback((id: string) => {
    navigate({ kind: 'group', id }, true)
    setSidebarOpen(false)
  }, [navigate])

  const selectAll = useCallback(() => {
    navigate({ kind: 'all' }, true)
    setSidebarOpen(false)
  }, [navigate])

  const handleSearch = (value: string) => {
    setSearch(value)
    if (searchTimer.current) window.clearTimeout(searchTimer.current)
    if (value.trim()) {
      searchTimer.current = window.setTimeout(() => {
        navigate({ kind: 'search', q: value.trim() })
      }, 260)
    } else if (viewRef.current?.kind === 'search') {
      const myday = groupsRef.current.find(g => g.config.role === 'myday')
      navigate(myday ? { kind: 'group', id: myday.id } : { kind: 'all' })
    }
  }

  const updateEverywhere = useCallback((updated: Task) => {
    setTasks(prev => prev.map(t => t.id === updated.id ? { ...t, ...updated, logs: updated.logs ?? t.logs } : t))
    setAllTasks(prev => prev.map(t => t.id === updated.id ? { ...t, ...updated, logs: updated.logs ?? t.logs } : t))
    setDetail(prev => prev && prev.id === updated.id ? { ...prev, ...updated, logs: updated.logs ?? prev.logs } : prev)
  }, [])

  const openTask = useCallback(async (taskOrId: Task | string) => {
    const id = typeof taskOrId === 'string' ? taskOrId : taskOrId.id
    setSelectedId(id)
    setDetail(typeof taskOrId === 'string' ? null : taskOrId)
    setDetailLoading(true)
    try {
      const data = await api.getTask(id)
      setDetail(data.task)
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to load tasks', 'error')
      setSelectedId(null)
    } finally {
      setDetailLoading(false)
    }
  }, [pushToast])

  const closeTask = () => {
    setSelectedId(null)
    setDetail(null)
  }

  const handleAdd = async (title: string) => {
    let groupId: string | null = null
    if (view?.kind === 'group' && activeGroup) {
      if (['list', 'folder', 'myday', 'important'].includes(activeRole || '')) groupId = activeGroup.id
    }
    try {
      const data = await api.createTask({ title, group_id: groupId })
      setTasks(prev => [...prev, data.task])
      setAllTasks(prev => [data.task, ...prev])
      void refreshGroups()
      if (activeRole === 'myday') void reloadSoon()
      return true
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to create task', 'error')
      return false
    }
  }

  const handleToggleState = async (task: Task, choiceId?: string) => {
    const isRevert = task.completed
    const options = isRevert ? (task.state?.previous_groups || []) : (task.state?.next_groups || [])
    if (!choiceId) {
      if (task.state && options.length === 0) {
        pushToast(isRevert ? 'No previous stage available to revert to' : 'Task has reached the final stage', 'info')
        return
      }
      if (options.length > 1) {
        setBranch({ task, mode: isRevert ? 'previous' : 'next', options })
        return
      }
    }
    const chosen = choiceId || options[0]?.id
    try {
      const data = isRevert
        ? await api.revert(task.id, chosen)
        : await api.advance(task.id, chosen)
      updateEverywhere(data.task)
      setDetail(prev => prev && prev.id === task.id ? data.task : prev)
      void refreshGroups()
      void refreshOverview()
      reloadSoon()
      setBranch(null)
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to update status', 'error')
    }
  }

  const handleToggleImportant = async (task: Task) => {
    const important = groups.find(g => g.config.role === 'important')
    if (!important) {
      pushToast('"Important" group not found', 'error')
      return
    }
    const optimistic = { ...task, important: !task.important }
    updateEverywhere(optimistic)
    try {
      const data = task.important
        ? await api.removeGroup(task.id, important.id)
        : await api.addGroup(task.id, important.id)
      updateEverywhere(data.task)
      setDetail(prev => prev && prev.id === task.id ? data.task : prev)
      void refreshGroups()
      if (activeRole === 'important' && !data.task.important) reloadSoon()
    } catch (err) {
      updateEverywhere(task)
      pushToast(err instanceof Error ? err.message : 'Update failed', 'error')
    }
  }

  const handleToggleMyDay = async (task: Task) => {
    const myday = groups.find(g => g.config.role === 'myday')
    if (!myday) {
      pushToast('"My Day" group not found', 'error')
      return
    }
    const optimistic = { ...task, my_day: !task.my_day }
    updateEverywhere(optimistic)
    try {
      const data = task.my_day
        ? await api.removeGroup(task.id, myday.id)
        : await api.addGroup(task.id, myday.id)
      updateEverywhere(data.task)
      setDetail(prev => prev && prev.id === task.id ? data.task : prev)
      void refreshGroups()
      if (activeRole === 'myday') {
        if (!data.task.my_day) reloadSoon()
        if (suggestions) {
          setSuggestions({
            ...suggestions,
            yesterday: suggestions.yesterday.filter(t => t.id !== task.id),
            due: suggestions.due.filter(t => t.id !== task.id),
          })
        }
      }
    } catch (err) {
      updateEverywhere(task)
      pushToast(err instanceof Error ? err.message : 'Update failed', 'error')
    }
  }

  const handleSuggestionAdd = async (task: Task) => {
    const myday = groups.find(g => g.config.role === 'myday')
    if (!myday) return
    try {
      const data = await api.addGroup(task.id, myday.id)
      updateEverywhere(data.task)
      setSuggestions(prev => prev ? {
        ...prev,
        yesterday: prev.yesterday.filter(t => t.id !== task.id),
        due: prev.due.filter(t => t.id !== task.id),
      } : prev)
      void refreshGroups()
      pushToast('Added to My Day', 'success')
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to add', 'error')
    }
  }

  const handleReorderTask = async (draggedId: string, targetId: string | null, atEnd: boolean) => {
    const groupId = view?.kind === 'group' && activeGroup && ['list', 'myday', 'important', 'state'].includes(activeRole || '')
      ? activeGroup.id
      : null
    if (!groupId) return
    const active = tasks.filter(t => !t.completed)
    const dragged = active.find(t => t.id === draggedId)
    if (!dragged) return
    const remaining = active.filter(t => t.id !== draggedId)
    let index = remaining.length
    if (!atEnd && targetId) {
      const targetIndex = remaining.findIndex(t => t.id === targetId)
      if (targetIndex >= 0) index = targetIndex
    }
    const prev = index > 0 ? remaining[index - 1]?.sort_order : undefined
    const next = index < remaining.length ? remaining[index]?.sort_order : undefined
    let order = ''
    try {
      order = rankBetween(prev, next)
    } catch {
      order = rankAfter(remaining[remaining.length - 1]?.sort_order)
    }
    const updated = { ...dragged, sort_order: order }
    const reordered = [...remaining]
    reordered.splice(index, 0, updated)
    const completed = tasks.filter(t => t.completed)
    setTasks([...reordered, ...completed])
    setAllTasks(prevTasks => prevTasks.map(t => t.id === draggedId ? { ...t, sort_order: order } : t))
    try {
      await api.sortTask(draggedId, groupId, order)
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to reorder', 'error')
      void loadCurrent(true)
    }
  }

  const handleTaskDrop = async (taskId: string, sourceGroupId: string, targetGroupId: string) => {
    const task = allTasks.find(t => t.id === taskId) || tasks.find(t => t.id === taskId) || (detail?.id === taskId ? detail : undefined)
    const target = groupsRef.current.find(g => g.id === targetGroupId)
    if (!task || !target) return
    if (sourceGroupId === targetGroupId) {
      pushToast('Task is already in this group', 'success')
      return
    }
    if (task.groups.some(g => g.id === targetGroupId)) {
      pushToast('Task is already in this group', 'success')
      return
    }
    try {
      const data = await api.dropTaskGroup(taskId, sourceGroupId, targetGroupId)
      updateEverywhere(data.task)
      setDetail(prev => prev && prev.id === taskId ? data.task : prev)
      void refreshGroups()
      reloadSoon()
      if (data.operation === 'moved') pushToast(`Moved to "${target.name}"`, 'success')
      else if (data.operation === 'flow_switched') pushToast(`Added to "${target.name}", workflow switched`, 'success')
      else if (data.operation === 'added') pushToast(`Added to "${target.name}"`, 'success')
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to drop into group', 'error')
    }
  }

  const handleToggleGroupHidden = async (group: TaskGroup) => {
    const hidden = !group.config.hidden
    try {
      const data = await api.updateGroup(group.id, { config: { ...group.config, hidden } })
      setGroups(prev => prev.map(g => g.id === group.id ? data.group : g))
      void refreshGroups()
      if (hidden && viewRef.current?.kind === 'group' && viewRef.current.id === group.id) {
        const myday = groupsRef.current.find(g => g.config.role === 'myday')
        navigate(myday ? { kind: 'group', id: myday.id } : { kind: 'all' }, true)
      }
      pushToast(hidden ? `"${group.name}" hidden and excluded from counts` : `"${group.name}" is now visible`, 'success')
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to update group settings', 'error')
    }
  }

  const runMembershipAction = async (task: Task, target: TaskGroup, mode: 'toggle' | 'add' | 'remove') => {
    const has = task.groups.some(g => g.id === target.id)
    const remove = mode === 'remove' || (mode === 'toggle' && has)
    if (mode === 'add' && has) return
    if (mode === 'remove' && !has) return
    try {
      const data = remove ? await api.removeGroup(task.id, target.id) : await api.addGroup(task.id, target.id)
      updateEverywhere(data.task)
      setDetail(prev => prev && prev.id === task.id ? data.task : prev)
      void refreshGroups()
      reloadSoon()
      pushToast(remove ? `Removed from "${target.name}"` : `Added to "${target.name}"`, 'success')
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Group action failed', 'error')
    }
  }

  const runMoveAction = async (task: Task, from: TaskGroup, to: TaskGroup) => {
    try {
      const data = await api.moveTask(task.id, from.id, to.id)
      updateEverywhere(data.task)
      setDetail(prev => prev && prev.id === task.id ? data.task : prev)
      void refreshGroups()
      reloadSoon()
      pushToast(`Moved from "${from.name}" to "${to.name}"`, 'success')
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to move task', 'error')
    }
  }

  const handleContextMenu = (e: ReactMouseEvent<HTMLDivElement>) => {
    const target = e.target as HTMLElement
    if (target.closest('.modal-layer, .preview-layer, .context-menu, .login-frame')) return
    const textArea = target.closest<HTMLTextAreaElement>('textarea')
    const textInput = target.closest<HTMLInputElement>('input')
    const inputTypes = ['text', 'search', 'email', 'url', 'tel', 'password', 'number']
    const editable = textArea || (textInput && inputTypes.includes(textInput.type) ? textInput : null)
    if (editable) {
      e.preventDefault()
      const start = editable.selectionStart ?? 0
      const end = editable.selectionEnd ?? start
      const hasSelection = end > start
      const insert = (text: string) => {
        const next = editable.value.slice(0, start) + text + editable.value.slice(end)
        const proto = editable instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
        const setter = Object.getOwnPropertyDescriptor(proto, 'value')?.set
        setter?.call(editable, next)
        editable.dispatchEvent(new Event('input', { bubbles: true }))
        editable.focus()
        editable.setSelectionRange(start + text.length, start + text.length)
      }
      setContextMenu({
        x: e.clientX, y: e.clientY, items: [
          {
            label: 'Cut', icon: Scissors, disabled: !hasSelection,
            onSelect: () => { editable.focus(); editable.setSelectionRange(start, end); document.execCommand('cut') },
          },
          {
            label: 'Copy', icon: Copy, disabled: !hasSelection,
            onSelect: () => { editable.focus(); editable.setSelectionRange(start, end); document.execCommand('copy') },
          },
          {
            label: 'Paste', icon: Clipboard,
            onSelect: () => { void navigator.clipboard.readText().then(text => insert(text)).catch(() => pushToast('Unable to read clipboard', 'error')) },
          },
          {
            label: 'Select All', icon: CheckCircle2,
            onSelect: () => { editable.focus(); editable.select() },
          },
        ],
      })
      return
    }
    e.preventDefault()
    const taskID = target.closest<HTMLElement>('[data-task-id]')?.dataset.taskId
    const groupID = target.closest<HTMLElement>('[data-group-id]')?.dataset.groupId
    const task = taskID
      ? (tasks.find(t => t.id === taskID) || allTasks.find(t => t.id === taskID) || (detail?.id === taskID ? detail : undefined))
      : undefined
    const group = groupID ? groups.find(g => g.id === groupID) : undefined
    const x = e.clientX
    const y = e.clientY
    if (task) {
      const effective = menuConfig || fallbackMenuConfig(groups)
      const items: Array<{ order: number; item: ContextMenuItem }> = []
      const add = (order: number, item: ContextMenuItem) => items.push({ order, item })
      add(-100, { label: 'Open task', icon: Eye, onSelect: () => void openTask(task) })
      const groupByName = (name: string) => groups.find(g => g.name === name)
      for (const action of effective.membership_actions) {
        if (!action.enabled) continue
        const target = groupByName(action.target)
        if (!target) continue
        const has = task.groups.some(g => g.id === target.id)
        if (action.mode === 'add' && has) continue
        if (action.mode === 'remove' && !has) continue
        const remove = action.mode === 'remove' || (action.mode === 'toggle' && has)
        const base = action.label || target.name
        add(action.order, {
          label: `${remove ? 'Remove from ' : 'Add to '}${base}`,
          icon: remove ? Minus : (target.config.role === 'important' ? Star : target.config.role === 'myday' ? Sun : Plus),
          onSelect: () => void runMembershipAction(task, target, action.mode),
        })
      }
      if (effective.show_flow && !task.completed && (task.state?.next_groups.length || 0) > 0) {
        const nextNames = task.state!.next_groups.map(g => g.name)
        add(30, {
          label: nextNames.length === 1 ? `Move to next stage: ${nextNames[0]}` : 'Move to next stage',
          icon: GitBranch,
          onSelect: () => void handleToggleState(task),
        })
      }
      if (effective.show_move) {
        for (const rule of effective.move_rules) {
          if (!rule.show) continue
          const source = groupByName(rule.source)
          if (!source || !task.groups.some(g => g.id === source.id)) continue
          for (const targetName of rule.targets) {
            const target = groupByName(targetName)
            if (!target || target.id === source.id || task.groups.some(g => g.id === target.id)) continue
            add(rule.order, {
              label: `Move: ${source.name} → ${target.name}`,
              icon: MoveRight,
              onSelect: () => void runMoveAction(task, source, target),
            })
          }
        }
      }
      add(900, { label: 'Copy task title', icon: Copy, onSelect: () => { void navigator.clipboard.writeText(task.title).then(() => pushToast('Title copied', 'success')).catch(() => pushToast('Copy failed', 'error')) } })
      add(1000, { label: 'Delete task', icon: Trash2, danger: true, onSelect: () => setConfirm({ kind: 'task', task }) })
      setContextMenu({ x, y, items: items.sort((a, b) => a.order - b.order).map(x => x.item) })
      return
    }
    if (group) {
      const role = group.config.role || 'list'
      const managed = role === 'list' || role === 'folder'
      const hideable = managed || role === 'completed'
      const items: ContextMenuItem[] = [
        { label: 'Open group', icon: Eye, onSelect: () => selectGroup(group.id) },
      ]
      if (managed) {
        items.push({ label: 'New sub-list', icon: FolderPlus, onSelect: () => setDialog({ open: true, mode: 'create', parentId: group.id }) })
        items.push({ label: 'Rename', icon: Pencil, onSelect: () => setDialog({ open: true, mode: 'rename', group }) })
      }
      if (hideable) {
        items.push({ label: group.config.hidden ? 'Show group' : 'Hide group', icon: group.config.hidden ? Eye : EyeOff, onSelect: () => void handleToggleGroupHidden(group) })
      }
      if (managed) {
        items.push({ label: 'Delete group', icon: Trash2, danger: true, onSelect: () => setConfirm({ kind: 'group', group }) })
      }
      setContextMenu({ x, y, items })
      return
    }
    const composer = document.querySelector<HTMLInputElement>('.composer input')
    const items: ContextMenuItem[] = []
    if (composer) {
      items.push({ label: 'New task', icon: Plus, onSelect: () => composer.focus() })
    }
    items.push({ label: 'Refresh view', icon: RefreshCw, onSelect: () => { void refreshGroups(); void refreshOverview(); void loadCurrent(true) } })
    items.push({ label: 'Copy page link', icon: Copy, onSelect: () => { void navigator.clipboard.writeText(window.location.href).then(() => pushToast('Link copied', 'success')).catch(() => pushToast('Copy failed', 'error')) } })
    setContextMenu({ x, y, items })
  }

  const handleReorderGroup = async (draggedId: string, targetId: string) => {
    const all = groupsRef.current
    const dragged = all.find(g => g.id === draggedId)
    const target = all.find(g => g.id === targetId)
    if (!dragged || !target) return
    try {
      if (target.config.role === 'folder' && dragged.parent_id !== target.id) {
        const data = await api.updateGroup(draggedId, { parent_id: target.id, move: true })
        setGroups(prev => prev.map(g => g.id === draggedId ? data.group : g))
        pushToast(`Moved into "${target.name}"`, 'success')
        void refreshGroups()
        return
      }
      const parentId = target.parent_id
      const siblings = all
        .filter(g => g.id !== draggedId && (g.parent_id || null) === (parentId || null))
        .sort((a, b) => a.sort_order.localeCompare(b.sort_order))
      const idx = siblings.findIndex(g => g.id === targetId)
      const prev = idx > 0 ? siblings[idx - 1]?.sort_order : undefined
      const next = idx >= 0 ? siblings[idx]?.sort_order : undefined
      const order = rankBetween(prev, next)
      const data = await api.updateGroup(draggedId, {
        parent_id: parentId || '',
        move: true,
        sort_order: order,
      })
      setGroups(prevGroups => prevGroups.map(g => g.id === draggedId ? data.group : g))
      void refreshGroups()
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to move list', 'error')
      void refreshGroups()
    }
  }

  const saveGroup = async (input: GroupSaveInput) => {
    try {
      if (dialog.mode === 'rename' && dialog.group) {
        const data = await api.updateGroup(dialog.group.id, { name: input.name })
        setGroups(prev => prev.map(g => g.id === data.group.id ? data.group : g))
        pushToast('Renamed', 'success')
        void refreshGroups()
        void refreshMenuConfig()
      } else {
        const data = await api.createGroup({
          name: input.name,
          parent_id: input.parentId,
          config: {
            role: input.role,
            color: input.color,
            icon: input.role === 'folder' ? 'folder' : 'layers',
          },
        })
        await refreshGroups()
        pushToast(input.role === 'folder' ? 'Folder created' : 'List created', 'success')
        navigate({ kind: 'group', id: data.group.id }, true)
      }
      return true
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Failed to save list', 'error')
      return false
    }
  }

  const performDelete = async () => {
    if (!confirm) return
    try {
      if (confirm.kind === 'task') {
        await api.deleteTask(confirm.task.id)
        setTasks(prev => prev.filter(t => t.id !== confirm.task.id))
        setAllTasks(prev => prev.filter(t => t.id !== confirm.task.id))
        if (selectedId === confirm.task.id) closeTask()
        pushToast('Task deleted', 'success')
        reloadSoon()
      } else {
        const removed = confirm.group
        await api.deleteGroup(removed.id, false)
        await refreshGroups()
        void refreshMenuConfig()
        if (view?.kind === 'group' && view.id === removed.id) {
          const myday = groupsRef.current.find(g => g.config.role === 'myday')
          navigate(myday ? { kind: 'group', id: myday.id } : { kind: 'all' }, true)
        } else {
          reloadSoon()
        }
        pushToast('List deleted; tasks were kept', 'success')
      }
    } catch (err) {
      pushToast(err instanceof Error ? err.message : 'Delete failed', 'error')
    } finally {
      setConfirm(null)
    }
  }

  if (fatal) {
    return (
      <div className="fatal-screen">
        <div className="fatal-card">
          <span className="fatal-icon"><AlertTriangle size={24} /></span>
          <h1>Unable to connect to p2611001</h1>
          <p>{fatal}</p>
          <button className="button button--primary" onClick={() => window.location.reload()}>
            <RefreshCw size={15} /> Reconnect
          </button>
          <em>Make sure the backend API is running and VITE_API_BASE points to the right address.</em>
        </div>
      </div>
    )
  }

  const mode: 'group' | 'all' | 'search' = view?.kind || 'all'
  const composerVisible = !!view && !['planned', 'completed'].includes(activeRole || '') && view.kind !== 'search'
  const composerLabel = mode === 'all'
    ? 'Add a task…'
    : activeRole === 'myday'
      ? 'Add to My Day…'
      : activeRole === 'important'
        ? 'Add to Important…'
        : `Add a task in "${activeGroup?.name || ''}"…`

  return (
    <div className={`app-shell ${selectedId ? 'has-details' : ''} ${sidebarOpen ? 'sidebar-open' : ''}`} onContextMenu={handleContextMenu}>
      <Sidebar
        groups={groups}
        tasks={allTasks}
        allTaskCount={allTasks.length}
        activeId={view?.kind === 'group' ? view.id : null}
        activeKind={mode}
        onSelectGroup={selectGroup}
        onSelectAll={selectAll}
        search={search}
        onSearch={handleSearch}
        onCreateGroup={parentId => setDialog({ open: true, mode: 'create', parentId })}
        onRenameGroup={group => setDialog({ open: true, mode: 'rename', group })}
        onDeleteGroup={group => setConfirm({ kind: 'group', group })}
        onToggleHidden={group => void handleToggleGroupHidden(group)}
        onReorderGroup={(a, b) => void handleReorderGroup(a, b)}
        onTaskDrop={(taskId, sourceGroupId, targetGroupId) => void handleTaskDrop(taskId, sourceGroupId, targetGroupId)}
        collapsed={!sidebarOpen}
        onCloseMobile={() => setSidebarOpen(false)}
      />

      <MainPane
        mode={mode}
        group={activeGroup}
        groups={groups}
        tasks={tasks}
        loading={loading}
        search={view?.kind === 'search' ? view.q : ''}
        suggestions={suggestions}
        suggestionsHidden={suggestionsHidden}
        onDismissSuggestions={() => setSuggestionsHidden(true)}
        onSuggestionAdd={task => void handleSuggestionAdd(task)}
        onOpen={task => void openTask(task)}
        onToggleState={task => void handleToggleState(task)}
        onToggleImportant={task => void handleToggleImportant(task)}
        onToggleMyDay={task => void handleToggleMyDay(task)}
        onAdd={handleAdd}
        composerLabel={composerLabel}
        showComposer={composerVisible}
        sortableGroupId={view?.kind === 'group' && ['list', 'myday', 'important', 'state'].includes(activeRole || '') ? activeGroup?.id || null : null}
        onReorderTask={(a, b, c) => void handleReorderTask(a, b, c)}
        onOpenSidebar={() => setSidebarOpen(true)}
        onOpenUserMenu={() => setUserMenuOpen(true)}
        userInitial={user.username.slice(0, 1).toUpperCase()}
        theme={theme}
        onToggleTheme={onToggleTheme}
      />

      {selectedId && (
        <DetailsPanel
          task={detail}
          groups={groups}
          loading={detailLoading}
          onClose={closeTask}
          onUpdated={updateEverywhere}
          onDelete={task => setConfirm({ kind: 'task', task })}
          onToggleState={task => void handleToggleState(task)}
          onToggleImportant={task => void handleToggleImportant(task)}
          onToggleMyDay={task => void handleToggleMyDay(task)}
          onRefreshGroups={() => { void refreshGroups(); void refreshOverview(); reloadSoon() }}
          onError={message => pushToast(message, 'error')}
          onSuccess={message => pushToast(message, 'success')}
        />
      )}

      {sidebarOpen && <div className="mobile-scrim" onClick={() => setSidebarOpen(false)} />}

      <GroupManagerDialog
        open={groupManagerOpen}
        groups={groups}
        onClose={() => setGroupManagerOpen(false)}
        onSaved={() => { void refreshGroups(); void refreshOverview(); reloadSoon() }}
        onCreateGroup={parentId => setDialog({ open: true, mode: 'create', parentId })}
        onRenameGroup={group => setDialog({ open: true, mode: 'rename', group })}
        onDeleteGroup={group => setConfirm({ kind: 'group', group })}
        onToggleHidden={group => void handleToggleGroupHidden(group)}
        onOpenGroup={id => { setGroupManagerOpen(false); selectGroup(id) }}
        menuConfig={menuConfig}
        onMenuSaved={config => setMenuConfig(config)}
      />

      <GroupDialog
        open={dialog.open}
        mode={dialog.mode}
        group={dialog.group}
        initialParentId={dialog.parentId}
        groups={groups}
        onClose={() => setDialog({ ...dialog, open: false })}
        onSave={saveGroup}
      />

      <BranchDialog
        task={branch?.task || null}
        mode={branch?.mode || 'next'}
        options={branch?.options || []}
        onSelect={groupId => { if (branch) void handleToggleState(branch.task, groupId) }}
        onClose={() => setBranch(null)}
      />

      <ConfirmDialog
        open={!!confirm}
        title={confirm?.kind === 'task' ? 'Delete this task?' : 'Delete this list?'}
        message={confirm?.kind === 'task'
          ? `Notes, subtasks, attachments, and activity logs for "${confirm.task.title}" will be permanently deleted and cannot be undone.`
          : confirm?.kind === 'group'
            ? `Deleting "${confirm.group.name}" will keep its tasks in other lists.${confirm.group.config.role === 'folder' ? ' Sub-lists will move up one level.' : ''}`
            : ''}
        onConfirm={() => void performDelete()}
        onClose={() => setConfirm(null)}
      />

      <UserMenu
        open={userMenuOpen}
        user={user}
        theme={theme}
        onClose={() => setUserMenuOpen(false)}
        onToggleTheme={onToggleTheme}
        onGroupManager={() => setGroupManagerOpen(true)}
        onPassword={() => setPasswordOpen(true)}
        onLogout={onLogout}
      />

      <PasswordDialog
        open={passwordOpen}
        onClose={() => setPasswordOpen(false)}
        onSuccess={() => pushToast('Password updated; other devices signed out', 'success')}
      />

      {contextMenu && (
        <ContextMenu x={contextMenu.x} y={contextMenu.y} items={contextMenu.items} onClose={() => setContextMenu(null)} />
      )}

      <ToastStack items={toasts} onClose={id => setToasts(prev => prev.filter(t => t.id !== id))} />
    </div>
  )
}


type AuthState = { status: 'loading' } | { status: 'anonymous' } | { status: 'authenticated'; user: AuthUser }

function AuthSplash({ theme }: { theme: Theme }) {
  return (
    <div className="auth-splash">
      <div className="auth-splash__mark"><BrandMark size={42} /></div>
      <span className="auth-splash__name">p2611001</span>
      <div className="auth-splash__bar"><i /></div>
      <em>{theme === 'dark' ? 'Entering your quiet space…' : 'Preparing your day…'}</em>
    </div>
  )
}

export default function App() {
  const [theme, setThemeState] = useState<Theme>(() => initialTheme())
  const [auth, setAuth] = useState<AuthState>({ status: 'loading' })

  const setTheme = useCallback((next: Theme) => {
    setThemeState(next)
    applyTheme(next)
  }, [])

  useEffect(() => {
    applyTheme(theme)
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', theme === 'dark' ? '#121713' : '#f3efe5')
  }, [theme])

  useEffect(() => {
    let cancelled = false
    const off = onUnauthorized(() => setAuth({ status: 'anonymous' }))
    api.me()
      .then(data => { if (!cancelled) setAuth({ status: 'authenticated', user: data.user }) })
      .catch(() => { if (!cancelled) setAuth({ status: 'anonymous' }) })
    return () => { cancelled = true; off() }
  }, [])

  const login = async (username: string, password: string) => {
    try {
      const data = await api.login(username, password)
      localStorage.setItem('nest-username', username)
      setAuth({ status: 'authenticated', user: data.user })
      return { ok: true }
    } catch (err) {
      return { ok: false, error: err instanceof Error ? err.message : 'Sign in failed' }
    }
  }

  const logout = async () => {
    try { await api.logout() } catch { /* session may already be gone */ }
    setAuth({ status: 'anonymous' })
  }

  if (auth.status === 'loading') return <AuthSplash theme={theme} />
  if (auth.status === 'anonymous') {
    return (
      <LoginPage
        theme={theme}
        onToggleTheme={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
        onLogin={login}
      />
    )
  }
  return (
    <Workspace
      user={auth.user}
      theme={theme}
      onToggleTheme={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
      onLogout={() => void logout()}
    />
  )
}
