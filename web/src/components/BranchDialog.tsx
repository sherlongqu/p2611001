import { ArrowRight, CornerUpLeft, GitBranch } from 'lucide-react'
import type { FlowOption, Task } from '../types'
import { Modal } from './Modal'

export function BranchDialog({
  task,
  mode,
  options,
  onSelect,
  onClose,
}: {
  task: Task | null
  mode: 'next' | 'previous'
  options: FlowOption[]
  onSelect: (groupId: string) => void
  onClose: () => void
}) {
  return (
    <Modal
      open={!!task}
      title={mode === 'next' ? 'Choose next stage' : 'Choose previous stage'}
      subtitle={task ? `${task.state?.flow_name || 'Workflow'} · Current: "${task.state?.name || ''}"` : undefined}
      onClose={onClose}
      width={430}
    >
      <div className="branch-current">
        <span className="branch-current__icon"><GitBranch size={15} /></span>
        <div>
          <strong>{task?.title}</strong>
          <em>{mode === 'next' ? 'Multiple next stages exist. Choose which group to move this task to.' : 'Multiple previous stages exist. Choose which group to revert this task to.'}</em>
        </div>
      </div>
      <div className="branch-options">
        {options.map(option => (
          <button key={option.id} className="branch-option" onClick={() => onSelect(option.id)}>
            <span className={`branch-option__mark branch-option__mark--${option.role || 'list'}`} />
            <span className="branch-option__copy">
              <strong>{option.name}</strong>
              <em>{option.role === 'state' ? 'Status group' : option.role === 'completed' ? 'Completed group' : 'List / Workflow node'}</em>
            </span>
            {mode === 'next' ? <ArrowRight size={16} /> : <CornerUpLeft size={16} />}
          </button>
        ))}
      </div>
    </Modal>
  )
}
