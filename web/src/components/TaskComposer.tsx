import { useEffect, useRef, useState } from 'react'
import { ArrowUp, CornerDownLeft, Plus } from 'lucide-react'

export function TaskComposer({
  label,
  onAdd,
}: {
  label: string
  onAdd: (title: string) => Promise<boolean>
}) {
  const [value, setValue] = useState('')
  const [focused, setFocused] = useState(false)
  const [busy, setBusy] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return
      const target = e.target as HTMLElement | null
      if (target && (['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName) || target.isContentEditable)) return
      if (document.querySelector('.modal-layer')) return
      if (e.key.toLowerCase() === 'n') {
        e.preventDefault()
        inputRef.current?.focus()
      }
    }
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [])

  const submit = async () => {
    const title = value.trim()
    if (!title || busy) return
    setBusy(true)
    const ok = await onAdd(title)
    setBusy(false)
    if (ok) {
      setValue('')
      inputRef.current?.focus()
    }
  }

  return (
    <div className={`composer ${focused ? 'is-focused' : ''}`}>
      <div className="composer-plus"><Plus size={18} /></div>
      <div className="composer-field">
        <input
          ref={inputRef}
          value={value}
          onChange={e => setValue(e.target.value)}
          onFocus={() => setFocused(true)}
          onBlur={() => setFocused(false)}
          onKeyDown={e => {
            if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
              e.preventDefault()
              void submit()
            } else if (e.key === 'Escape') {
              e.currentTarget.blur()
            }
          }}
          placeholder={label}
          aria-label={label}
        />
        <div className="composer-meta">
          <span>{focused ? 'Enter to add · Esc to dismiss' : 'Press N to quick add'}</span>
          <span className="composer-hint"><CornerDownLeft size={11} /> Enter</span>
        </div>
      </div>
      <button
        className={`composer-submit ${value.trim() ? 'is-ready' : ''}`}
        onClick={() => void submit()}
        disabled={!value.trim() || busy}
        aria-label="Add task"
      >
        <ArrowUp size={17} />
      </button>
    </div>
  )
}
