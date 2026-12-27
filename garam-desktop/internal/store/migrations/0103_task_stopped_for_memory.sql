-- Whether a command of the task was stopped for memory (MSG-18).
ALTER TABLE tasks ADD COLUMN stopped_for_memory INTEGER NOT NULL DEFAULT 0;

DROP TRIGGER changes_message_task_changed;

-- A message of a chat says how its task stands.
CREATE TRIGGER changes_message_task_changed
AFTER UPDATE OF state, reason, moved_to, restarted, began, would_forget, stopped_for_memory ON tasks
WHEN (NEW.state IS NOT OLD.state OR NEW.reason IS NOT OLD.reason OR
    NEW.moved_to IS NOT OLD.moved_to OR NEW.restarted IS NOT OLD.restarted OR
    NEW.began IS NOT OLD.began OR NEW.would_forget IS NOT OLD.would_forget OR
    NEW.stopped_for_memory IS NOT OLD.stopped_for_memory)
    AND EXISTS (SELECT 1 FROM messages WHERE id = NEW.message
        AND (kind = 'chat' OR result = 1) AND state = 'sent')
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = NEW.message;
    INSERT INTO changes (kind, item, side_a, side_b)
    SELECT 'message', id, min(sender, recipient), max(sender, recipient)
    FROM messages WHERE id = NEW.message;
END;
