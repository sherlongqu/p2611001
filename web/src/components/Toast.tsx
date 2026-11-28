import { CheckCircle2, AlertCircle, Info, X } from 'lucide-react'

export type ToastItem = {
  id: number
  message: string
  tone?: 'success' | 'error' | 'info'
}

export function ToastStack({ items, onClose }: { items: ToastItem[]; onClose: (id: number) => void }) {
  return (
    <div className="toast-stack">
      {items.map(item => (
        <div key={item.id} className={`toast toast--${item.tone || 'info'}`}>
          {item.tone === 'error' ? <AlertCircle size={17} /> : item.tone === 'success' ? <CheckCircle2 size={17} /> : <Info size={17} />}
          <span>{item.message}</span>
          <button onClick={() => onClose(item.id)} aria-label="Dismiss notification"><X size={14} /></button>
        </div>
      ))}
    </div>
  )
}
