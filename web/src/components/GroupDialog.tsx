import { useEffect, useState } from 'react'
import { Folder, LayoutList, Check } from 'lucide-react'
import type { TaskGroup } from '../types'
import { Modal } from './Modal'

export type GroupSaveInput = {
  name: string
  role: 'list' | 'folder'
  parentId: string | null
  color: string
}

const COLORS = ['#5b6ee1', '#db7c4c', '#3f8f76', '#b06a9f', '#c29a3b', '#6d7f8c', '#b35d5d', '#6f61c7']

export function GroupDialog({
  open,
  mode,
  group,
  initialParentId,
  groups,
  onClose,
  onSave,
}: {
  open: boolean
  mode: 'create' | 'rename'
  group?: TaskGroup | null
  initialParentId?: string | null
  groups: TaskGroup[]
  onClose: () => void
  onSave: (input: GroupSaveInput) => Promise<boolean>
}) {
  const [name, setName] = useState('')
  const [role, setRole] = useState<'list' | 'folder'>('list')
  const [parentId, setParentId] = useState<string>('')
  const [color, setColor] = useState(COLORS[0])
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    if (mode === 'rename' && group) {
      setName(group.name)
      setRole(group.config.role === 'folder' ? 'folder' : 'list')
      setParentId(group.parent_id || '')
      setColor(group.config.color || COLORS[0])
    } else {
      setName('')
      setRole(initialParentId ? 'list' : 'list')
      setParentId(initialParentId || '')
      setColor(COLORS[Math.floor(Math.random() * COLORS.length)])
    }
  }, [open, mode, group, initialParentId])

  const folderOptions = groups.filter(g => g.config.role === 'folder' && g.id !== group?.id)

  const submit = async () => {
    if (!name.trim() || busy) return
    setBusy(true)
    const ok = await onSave({ name: name.trim(), role, parentId: parentId || null, color })
    setBusy(false)
    if (ok) onClose()
  }

  return (
    <Modal
      open={open}
      title={mode === 'create' ? 'New List' : 'Rename List'}
      subtitle={mode === 'create' ? 'Give your tasks a clear place to live.' : undefined}
      onClose={onClose}
      footer={
        <>
          <button className="button button--ghost" onClick={onClose}>Cancel</button>
          <button className="button button--primary" onClick={() => void submit()} disabled={!name.trim() || busy}>
            {busy ? 'Saving…' : mode === 'create' ? 'Create list' : 'Save name'}
          </button>
        </>
      }
    >
      <div className="field">
        <label htmlFor="group-name">Name</label>
        <input
          id="group-name"
          autoFocus
          value={name}
          maxLength={100}
          onChange={e => setName(e.target.value)}
          onKeyDown={e => { if (e.key === 'Enter' && !e.nativeEvent.isComposing) void submit() }}
          placeholder="e.g., Product Launch"
        />
      </div>

      {mode === 'create' && (
        <>
          <div className="field">
            <label>Type</label>
            <div className="segmented">
              <button type="button" className={role === 'list' ? 'is-active' : ''} onClick={() => setRole('list')}>
                <LayoutList size={16} /> List
              </button>
              <button type="button" className={role === 'folder' ? 'is-active' : ''} onClick={() => setRole('folder')}>
                <Folder size={16} /> Folder
              </button>
            </div>
          </div>
          <div className="field">
            <label htmlFor="group-parent">Location</label>
            <select id="group-parent" value={parentId} onChange={e => setParentId(e.target.value)}>
              <option value="">Top level</option>
              {folderOptions.map(g => <option key={g.id} value={g.id}>Inside "{g.name}"</option>)}
            </select>
          </div>
          <div className="field">
            <label>Color</label>
            <div className="color-row">
              {COLORS.map(c => (
                <button
                  key={c}
                  type="button"
                  className={`color-dot ${color === c ? 'is-active' : ''}`}
                  style={{ background: c }}
                  onClick={() => setColor(c)}
                  aria-label={`Select color ${c}`}
                >
                  {color === c && <Check size={12} />}
                </button>
              ))}
            </div>
          </div>
        </>
      )}

      {mode === 'rename' && group && (
        <p className="dialog-hint">Renaming only changes the display name and does not affect tasks or workflows.</p>
      )}
    </Modal>
  )
}
