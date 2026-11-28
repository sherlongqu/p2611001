# p2611001 User Guide

## 1. Login

Open the deployment URL and sign in with your server username and password. On success, the session is stored in an `HttpOnly` cookie. You will need to sign in again after logging out, changing your password, or when the session expires.

## 2. Workspace Layout

- **Left Sidebar**: My Day, Important, Planned, All Tasks, Statuses, and My Lists.
- **Main Task Area**: Tasks in the currently selected list or smart view.
- **Task Details**: Opens when clicking a task row; closing it restores full width to the task list.
- **Bottom Composer**: Adds a new task to the current list.

## 3. Tasks

- Click a task row to open its details panel.
- Click the status circle on the left to advance the workflow; if multiple successors exist, a branch selection dialog opens.
- Click the circle on a completed task to mark it incomplete; completion is managed by `role=completed` task groups.
- In a specific list or status view, drag task rows to reorder them within that group. **All Tasks** and search are aggregated views and do not save custom order.
- You can also drag a task onto a sidebar group: regular lists add membership, while workflow nodes switch or move within the flow.
- Only eligible drop targets highlight in the sidebar; folders, Planned, and aggregated views do not accept drops.
- In the details panel, you can edit the title, subtasks, notes, due date, reminder, recurrence, and group memberships.

## 4. Subtasks

- Click a subtask's text to edit it inline.
- The editor preserves multiline layouts and supports line breaks.
- Click outside or press `Ctrl/Cmd + Enter` to save.
- Press `Esc` to discard changes.
- Click the checkbox on the left to toggle completion, or `x` on the right to delete.
- Drag the handle on the left to reorder subtasks; order is saved with the task.

## 5. Notes

The notes editor grows automatically with its content so you can read the full text while scrolling the details panel.

## 6. Task Group Manager

Status groups such as `To Do` and `In Progress` appear in the **Status** section of the sidebar rather than under **My Lists**.

- Open **Avatar Menu -> Group Manager** to view all task groups, including status, completed, hidden, and system groups.
- The **Groups** tab supports searching, creating, opening, renaming, hiding/showing, and deleting groups.
- System groups (My Day, Important, Planned, Date, Notify, Repeat) are read-only to protect built-in rules.
- The **Flows** tab provides a JSON editor for multi-flow definitions.
- The **Context Menu** tab configures add/remove group actions, move rules, and advancing to the next stage.
- Hidden groups are omitted from the sidebar by default and report a count of `0`; click the eye icon next to **My Lists** to temporarily show them.

## 7. Workflows

Open **Group Manager -> Flows** from the account menu to define multiple workflows in JSON. Workflow nodes only define `next` edges; task completion is determined by membership in a `role=completed` task group rather than a `done` field.

## 8. Attachments

Click an attachment name in the details panel to preview:

- Images
- Plain text
- Markdown
- HTML (isolated sandbox, scripts disabled)
- PDF (built-in browser viewer)

All other formats provide a direct download button.

## 9. Context Menu

Right-clicking a task, task group, or empty area opens the in-app context menu instead of the browser's default menu.

Task context menu actions are generated from **Group Manager -> Context Menu**:

- **Open**, **Copy Title**, **Delete**: Built-in system actions
- **Add/Remove My Day, Important**: Group membership actions
- **Move to Next Stage**: Advances along workflow nodes
- **Move**: Moves from a source group to a target group based on `move_rules`

Task group right-click actions: Open, New Sublist, Rename, Hide/Show, Delete.

Text inputs also have a custom context menu: Cut, Copy, Paste, Select All.

### Context Menu Configuration Fields

- `show_move`: Whether to display move actions
- `show_flow`: Whether to display "Move to next stage"
- `membership_actions`: Group toggle/add/remove actions (`mode`: `toggle`, `add`, or `remove`)
- `move_rules`: `source` group and allowed `targets`
- `enabled` / `show`: Toggle individual rules
- Group names track current group names and update automatically when a group is renamed

## 10. Keyboard Shortcuts

| Shortcut | Action |
| --- | --- |
| `F` | Focus sidebar search |
| `Ctrl/Cmd + K` | Focus search |
| `N` | Focus bottom task composer |
| `Enter` | Add task |
| `Esc` | Blur task composer |
| `Ctrl/Cmd + Enter` | Save subtask edit |
| `Esc` | Cancel subtask edit |

## 11. Search

Press `F` or click the search box and enter keywords matching titles, notes, or subtasks. Clear the search box to return to the active list.

## 12. Account

The avatar menu in the top-right corner provides theme switching, Group Manager, password change, and sign out.
