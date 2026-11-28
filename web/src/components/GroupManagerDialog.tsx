import { useEffect, useMemo, useRef, useState } from 'react'
import {
  AlertCircle,
  ArrowUpRight,
  Braces,
  Check,
  Clipboard,
  Copy,
  Eye,
  EyeOff,
  FolderKanban,
  GitBranch,
  Loader2,
  Lock,
  Pencil,
  Plus,
  Search,
  Trash2,
  Wand2,
} from 'lucide-react'
import { api } from '../api'
import type { FlowConfig, FlowEditorDefinition, FlowGroupOption, MenuConfig, TaskGroup } from '../types'
import { Modal } from './Modal'
import { GroupIcon } from './GroupIcon'

const SAMPLE = `{
  "version": 1,
  "flows": [
    {
      "id": "delivery",
      "name": "Delivery Flow",
      "nodes": {
        "In Progress": ["Pending Handover"],
        "Pending Handover": ["Handed Over", "Other"],
        "Handed Over": [],
        "Other": []
      }
    }
  ]
}`

const SYSTEM_ROLES = new Set(['myday', 'important', 'planned', 'date', 'notify', 'repeat'])
const ROLE_LABELS: Record<string, string> = {
  list: 'List',
  folder: 'Folder',
  state: 'Status',
  completed: 'Completed',
  myday: 'My Day',
  important: 'Important',
  planned: 'Planned',
  date: 'Date',
  notify: 'Reminder',
  repeat: 'Repeat',
}

function templateFor(groups: FlowGroupOption[]): { json: FlowEditorDefinition; missing: string[] } | null {
  const byName = new Map(groups.map(g => [g.name, g]))
  const names = ['In Progress', 'Pending Handover', 'Handed Over', 'Other']
  const missing = names.filter(n => !byName.has(n))
  if (missing.length) return null
  return {
    json: {
      version: 1,
      flows: [{
        id: 'delivery',
        name: 'Delivery Flow',
        nodes: {
          'In Progress': { next: ['Pending Handover'] },
          'Pending Handover': { next: ['Handed Over', 'Other'] },
          'Handed Over': { next: [] },
          'Other': { next: [] },
        },
      }],
    },
    missing: [],
  }
}

export function GroupManagerDialog({
  open,
  groups,
  onClose,
  onSaved,
  onCreateGroup,
  onRenameGroup,
  onDeleteGroup,
  onToggleHidden,
  onOpenGroup,
  menuConfig,
  onMenuSaved,
}: {
  open: boolean
  groups: TaskGroup[]
  onClose: () => void
  onSaved: () => void
  onCreateGroup: (parentId?: string | null) => void
  onRenameGroup: (group: TaskGroup) => void
  onDeleteGroup: (group: TaskGroup) => void
  onToggleHidden: (group: TaskGroup) => void
  onOpenGroup: (id: string) => void
  menuConfig: MenuConfig | null
  onMenuSaved: (config: MenuConfig) => void
}) {
  const [tab, setTab] = useState<'groups' | 'flows' | 'menu'>('groups')
  const [search, setSearch] = useState('')
  const [config, setConfig] = useState<FlowConfig | null>(null)
  const [text, setText] = useState('')
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const [copied, setCopied] = useState(false)
  const [menuText, setMenuText] = useState('')
  const [menuSaving, setMenuSaving] = useState(false)
  const [menuSaved, setMenuSaved] = useState(false)
  const [menuError, setMenuError] = useState('')
  const textRef = useRef<HTMLTextAreaElement>(null)
  const menuRef = useRef<HTMLTextAreaElement>(null)

  useEffect(() => {
    if (!open) return
    let cancelled = false
    setTab('groups')
    setSearch('')
    setLoading(true)
    setError('')
    setSaved(false)
    api.getFlows()
      .then(data => {
        if (cancelled) return
        setConfig(data)
        setText(JSON.stringify(data.definition, null, 2))
      })
      .catch(err => {
        if (!cancelled) setError(err instanceof Error ? err.message : 'Failed to load workflows')
      })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [open])

  useEffect(() => {
    if (open && menuConfig) {
      setMenuText(JSON.stringify(menuConfig, null, 2))
      setMenuError('')
    }
  }, [open, menuConfig])

  const flowGroups = useMemo(
    () => (config?.groups || []).filter(g => ['list', 'state', 'completed'].includes(g.role)),
    [config],
  )

  const groupMap = useMemo(() => new Map(groups.map(g => [g.id, g])), [groups])
  const groupPath = (group: TaskGroup) => {
    const names = [group.name]
    let parent = group.parent_id ? groupMap.get(group.parent_id) : undefined
    let guard = 0
    while (parent && guard < 20) {
      names.unshift(parent.name)
      parent = parent.parent_id ? groupMap.get(parent.parent_id) : undefined
      guard++
    }
    return names.join(' / ')
  }

  const visibleGroups = useMemo(() => {
    const q = search.trim().toLowerCase()
    return [...groups]
      .filter(g => !q || g.name.toLowerCase().includes(q) || groupPath(g).toLowerCase().includes(q) || (ROLE_LABELS[g.config.role || 'list'] || g.config.role || '').toLowerCase().includes(q))
      .sort((a, b) => groupPath(a).localeCompare(groupPath(b), 'en-US'))
  }, [groups, search, groupMap])

  const formatJSON = () => {
    try {
      const parsed = JSON.parse(text)
      setText(JSON.stringify(parsed, null, 2))
      setError('')
    } catch (err) {
      setError(err instanceof Error ? `Invalid JSON: ${err.message}` : 'Invalid JSON')
    }
  }

  const insertSample = () => {
    let parsed: FlowEditorDefinition
    try {
      parsed = JSON.parse(text)
    } catch {
      setError('Fix the current JSON syntax before inserting the workflow template')
      return
    }
    const template = templateFor(flowGroups)
    if (!template) {
      setError('Could not find the four required groups: In Progress, Pending Handover, Handed Over, Other')
      return
    }
    const flows = (parsed.flows || []).filter(f => f.id !== 'delivery')
    flows.push(template.json.flows[0])
    setText(JSON.stringify({ version: 1, flows }, null, 2))
    setError('')
  }

  const copyExample = async () => {
    try {
      await navigator.clipboard.writeText(SAMPLE)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1500)
    } catch { /* clipboard unavailable */ }
  }

  const save = async () => {
    if (saving) return
    let parsed: FlowEditorDefinition
    try {
      parsed = JSON.parse(text)
    } catch (err) {
      setError(err instanceof Error ? `Invalid JSON: ${err.message}` : 'Invalid JSON')
      return
    }
    setSaving(true)
    setError('')
    setSaved(false)
    try {
      const data = await api.saveFlows(parsed)
      setConfig(data)
      setText(JSON.stringify(data.definition, null, 2))
      setSaved(true)
      onSaved()
      window.setTimeout(() => setSaved(false), 1800)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save workflows')
    } finally {
      setSaving(false)
    }
  }

  const formatMenuJSON = () => {
    try {
      setMenuText(JSON.stringify(JSON.parse(menuText), null, 2))
      setMenuError('')
    } catch (err) {
      setMenuError(err instanceof Error ? `Invalid JSON: ${err.message}` : 'Invalid JSON')
    }
  }

  const saveMenu = async () => {
    if (menuSaving) return
    let parsed: MenuConfig
    try {
      parsed = JSON.parse(menuText)
    } catch (err) {
      setMenuError(err instanceof Error ? `Invalid JSON: ${err.message}` : 'Invalid JSON')
      return
    }
    setMenuSaving(true)
    setMenuError('')
    setMenuSaved(false)
    try {
      const data = await api.saveContextMenu(parsed)
      onMenuSaved(data.definition)
      setMenuText(JSON.stringify(data.definition, null, 2))
      setMenuSaved(true)
      window.setTimeout(() => setMenuSaved(false), 1800)
    } catch (err) {
      setMenuError(err instanceof Error ? err.message : 'Failed to save context menu')
    } finally {
      setMenuSaving(false)
    }
  }

  return (
    <Modal
      open={open}
      title="Group Manager"
      subtitle="Manage all task groups, visibility, workflows, and context menus in one place."
      onClose={onClose}
      width={900}
      footer={tab === 'groups' ? (
        <>
          <button className="button button--ghost" onClick={onClose}>Close</button>
          <button className="button button--primary" onClick={() => onCreateGroup(null)}><Plus size={14} /> New Group</button>
        </>
      ) : tab === 'menu' ? (
        <>
          <span className={`flow-save-state ${menuSaved ? 'is-saved' : ''}`}>{menuSaved ? <><Check size={13} /> Saved</> : ''}</span>
          <button className="button button--ghost" onClick={formatMenuJSON}>Format JSON</button>
          <button className="button button--ghost" onClick={onClose}>Close</button>
          <button className="button button--primary" onClick={() => void saveMenu()} disabled={menuSaving}>
            {menuSaving ? <><Loader2 size={14} className="spin" /> Saving…</> : 'Save Context Menu'}
          </button>
        </>
      ) : (
        <>
          <span className={`flow-save-state ${saved ? 'is-saved' : ''}`}>{saved ? <><Check size={13} /> Saved</> : ''}</span>
          <button className="button button--ghost" onClick={() => void formatJSON()}>Format JSON</button>
          <button className="button button--ghost" onClick={onClose}>Close</button>
          <button className="button button--primary" onClick={() => void save()} disabled={loading || saving}>
            {saving ? <><Loader2 size={14} className="spin" /> Saving…</> : 'Save Workflows'}
          </button>
        </>
      )}
    >
      <div className="gm-tabs">
        <button className={tab === 'groups' ? 'is-active' : ''} onClick={() => setTab('groups')}>
          <FolderKanban size={14} /> Groups <span>{groups.length}</span>
        </button>
        <button className={tab === 'flows' ? 'is-active' : ''} onClick={() => setTab('flows')}>
          <GitBranch size={14} /> Workflows <span>{config?.definition.flows.length ?? 0}</span>
        </button>
        <button className={tab === 'menu' ? 'is-active' : ''} onClick={() => setTab('menu')}>
          <Clipboard size={14} /> Context Menu
        </button>
      </div>

      {tab === 'groups' ? (
        <div className="gm-panel">
          <div className="gm-toolbar">
            <label className="gm-search">
              <Search size={14} />
              <input value={search} onChange={e => setSearch(e.target.value)} placeholder="Search groups" />
            </label>
            <span className="gm-hint">System groups are read-only</span>
          </div>
          <div className="gm-list">
            {visibleGroups.map(group => {
              const role = group.config.role || 'list'
              const system = SYSTEM_ROLES.has(role)
              return (
                <div className="gm-row" key={group.id}>
                  <span className="gm-icon" style={group.config.color ? { color: group.config.color } : undefined}>
                    <GroupIcon group={group} size={16} />
                  </span>
                  <div className="gm-copy">
                    <div className="gm-name-line">
                      <strong>{group.name}</strong>
                      <span className={`gm-role gm-role--${role}`}>{ROLE_LABELS[role] || role}</span>
                      {group.config.hidden && <span className="gm-hidden">Hidden</span>}
                    </div>
                    <span className="gm-path">{groupPath(group)}</span>
                  </div>
                  <span className="gm-count">{group.total_count} items</span>
                  <div className="gm-actions">
                    <button title="Open group" aria-label="Open group" onClick={() => onOpenGroup(group.id)}><ArrowUpRight size={14} /></button>
                    {system ? (
                      <span className="gm-lock" title="System group"><Lock size={13} /></span>
                    ) : (
                      <>
                        <button title="Rename" aria-label="Rename" onClick={() => onRenameGroup(group)}><Pencil size={14} /></button>
                        <button title={group.config.hidden ? 'Show group' : 'Hide group'} aria-label={group.config.hidden ? 'Show group' : 'Hide group'} onClick={() => onToggleHidden(group)}>
                          {group.config.hidden ? <Eye size={14} /> : <EyeOff size={14} />}
                        </button>
                        <button className="is-danger" title="Delete group" aria-label="Delete group" onClick={() => onDeleteGroup(group)}><Trash2 size={14} /></button>
                      </>
                    )}
                  </div>
                </div>
              )
            })}
            {visibleGroups.length === 0 && <div className="gm-empty">No matching groups</div>}
          </div>
        </div>
      ) : tab === 'menu' ? (
        <div className="gm-menu-panel">
          <div className="gm-menu-help">
            <span><code>show_move</code> toggles group moves; <code>membership_actions</code> manages add/remove actions; <code>move_rules</code> configures source and allowed target groups.</span>
          </div>
          <div className="flow-editor-grid">
            <div className="flow-editor-main">
              <textarea
                ref={menuRef}
                className="flow-json"
                value={menuText}
                onChange={e => setMenuText(e.target.value)}
                spellCheck={false}
                aria-label="Context Menu JSON"
              />
              {menuError && <div className="flow-error"><AlertCircle size={14} /> {menuError}</div>}
            </div>
            <aside className="flow-reference">
              <header><Clipboard size={14} /> Available Groups</header>
              <p>Click a name to insert it at the JSON cursor.</p>
              <div className="flow-group-list">
                {groups.map(g => (
                  <button key={g.id} className="flow-group-item" onClick={() => {
                    const el = menuRef.current
                    if (!el) return
                    const start = el.selectionStart ?? menuText.length
                    const end = el.selectionEnd ?? start
                    setMenuText(menuText.slice(0, start) + `"${g.name}"` + menuText.slice(end))
                    requestAnimationFrame(() => {
                      el.focus()
                      el.setSelectionRange(start + g.name.length + 2, start + g.name.length + 2)
                    })
                  }}>
                    <span className={`flow-role flow-role--${g.config.role || 'list'}`} />
                    <span>{g.name}</span>
                    <em>{ROLE_LABELS[g.config.role || 'list'] || 'List'}</em>
                  </button>
                ))}
              </div>
              <div className="flow-reference__note">
                Move rule example: set source to the origin group and targets to allowed destination groups; show controls visibility.
              </div>
            </aside>
          </div>
          <details className="flow-example">
            <summary>View Context Menu JSON example</summary>
            <pre>{`{
  "version": 1,
  "show_move": true,
  "show_flow": true,
  "membership_actions": [
    {"id":"myday","target":"My Day","mode":"toggle","label":"My Day","order":10,"enabled":true}
  ],
  "move_rules": [
    {"id":"example","source":"Pending Handover","targets":["To Do"],"show":true,"order":40}
  ]
}`}</pre>
          </details>
        </div>
      ) : loading ? (
        <div className="flow-loading"><Loader2 size={18} className="spin" /> Loading workflows…</div>
      ) : (
        <>
          {config && (
            <div className="flow-summary">
              <span>Workflows</span>
              {config.definition.flows.map(f => (
                <em key={f.id || f.name}>{f.name}<b>{Object.keys(f.nodes).length}</b></em>
              ))}
            </div>
          )}
          <div className="flow-toolbar">
            <button className="flow-tool" onClick={insertSample}><Wand2 size={14} /> Insert "Delivery Flow" template</button>
            <button className="flow-tool" onClick={() => void copyExample()}><Copy size={14} /> {copied ? 'Example copied' : 'Copy JSON example'}</button>
            <span className="flow-toolbar__hint"><Braces size={13} /> Completion state is determined by groups with <code>role=completed</code></span>
          </div>
          <div className="flow-editor-grid">
            <div className="flow-editor-main">
              <textarea
                ref={textRef}
                className="flow-json"
                value={text}
                onChange={e => setText(e.target.value)}
                spellCheck={false}
                aria-label="Workflow JSON"
              />
              {error && <div className="flow-error"><AlertCircle size={14} /> {error}</div>}
            </div>
            <aside className="flow-reference">
              <header><GitBranch size={14} /> Available Workflow Groups</header>
              <p>Click a name to insert it at the JSON cursor.</p>
              <div className="flow-group-list">
                {flowGroups.map(g => (
                  <button
                    key={g.id}
                    className="flow-group-item"
                    onClick={() => {
                      const el = textRef.current
                      if (!el) return
                      const start = el.selectionStart ?? text.length
                      const end = el.selectionEnd ?? start
                      const next = text.slice(0, start) + `"${g.name}"` + text.slice(end)
                      setText(next)
                      requestAnimationFrame(() => {
                        el.focus()
                        el.setSelectionRange(start + g.name.length + 2, start + g.name.length + 2)
                      })
                    }}
                  >
                    <span className={`flow-role flow-role--${g.role}`} />
                    <span>{g.name}</span>
                    <em>{g.role === 'state' ? 'Status' : g.role === 'completed' ? 'Completed' : 'List'}</em>
                  </button>
                ))}
              </div>
              <div className="flow-reference__note">
                Each group can appear in only one workflow. Branching nodes can specify multiple next targets; cycles are not allowed.
              </div>
            </aside>
          </div>
          <details className="flow-example">
            <summary>View JSON structure example</summary>
            <pre>{SAMPLE}</pre>
          </details>
        </>
      )}
    </Modal>
  )
}
