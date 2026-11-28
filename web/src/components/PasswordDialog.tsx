import { useEffect, useState } from 'react'
import { Eye, EyeOff, LockKeyhole } from 'lucide-react'
import { api } from '../api'
import { Modal } from './Modal'

export function PasswordDialog({
  open,
  onClose,
  onSuccess,
}: {
  open: boolean
  onClose: () => void
  onSuccess: () => void
}) {
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [show, setShow] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    setCurrent(''); setNext(''); setConfirm(''); setShow(false); setError(''); setBusy(false)
  }, [open])

  const submit = async () => {
    if (next.length < 10) { setError('New password must be at least 10 characters'); return }
    if (next !== confirm) { setError('New passwords do not match'); return }
    setBusy(true); setError('')
    try {
      await api.changePassword(current, next)
      onSuccess()
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to change password')
    } finally { setBusy(false) }
  }

  return (
    <Modal
      open={open}
      title="Change Password"
      subtitle="After updating, sessions on other devices will be signed out immediately."
      onClose={onClose}
      width={430}
      footer={
        <>
          <button className="button button--ghost" onClick={onClose}>Cancel</button>
          <button className="button button--primary" onClick={() => void submit()} disabled={busy || !current || !next || !confirm}>
            {busy ? 'Saving…' : 'Update password'}
          </button>
        </>
      }
    >
      <div className="password-fields">
        <label className="field">
          <span>Current password</span>
          <div className="password-input">
            <LockKeyhole size={15} />
            <input type={show ? 'text' : 'password'} autoComplete="current-password" value={current} onChange={e => setCurrent(e.target.value)} />
            <button type="button" onClick={() => setShow(v => !v)} aria-label="Show password">{show ? <EyeOff size={15} /> : <Eye size={15} />}</button>
          </div>
        </label>
        <label className="field">
          <span>New password</span>
          <div className="password-input">
            <LockKeyhole size={15} />
            <input type={show ? 'text' : 'password'} autoComplete="new-password" value={next} onChange={e => setNext(e.target.value)} />
          </div>
        </label>
        <label className="field">
          <span>Confirm new password</span>
          <div className="password-input">
            <LockKeyhole size={15} />
            <input type={show ? 'text' : 'password'} autoComplete="new-password" value={confirm} onChange={e => setConfirm(e.target.value)}
              onKeyDown={e => { if (e.key === 'Enter') void submit() }} />
          </div>
        </label>
        {error && <div className="login-error">{error}</div>}
      </div>
    </Modal>
  )
}
