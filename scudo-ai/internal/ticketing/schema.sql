CREATE TABLE IF NOT EXISTS tickets (
    id TEXT PRIMARY KEY NOT NULL,
    title TEXT NOT NULL CHECK (length(trim(title)) > 0),
    description TEXT NOT NULL DEFAULT '',
    acceptance_criteria TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('TODO', 'IN_PROGRESS', 'REVIEW', 'DONE', 'FAILED')),
    priority TEXT NOT NULL CHECK (priority IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    assigned_model TEXT NOT NULL DEFAULT '',
    execution_log TEXT NOT NULL DEFAULT '',
    verify_cmd TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS micro_tasks (
    id TEXT PRIMARY KEY NOT NULL,
    ticket_id TEXT NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    sequence_order INTEGER NOT NULL CHECK (sequence_order > 0),
    title TEXT NOT NULL CHECK (length(trim(title)) > 0),
    description TEXT NOT NULL DEFAULT '',
    acceptance_criteria TEXT NOT NULL DEFAULT '',
    target_file TEXT NOT NULL DEFAULT '',
    dependency_contracts TEXT NOT NULL DEFAULT '[]',
    skills TEXT NOT NULL DEFAULT '[]',
    verify_cmd TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('TODO', 'IN_PROGRESS', 'REVIEW', 'DONE', 'FAILED')),
    handoff_summary TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (ticket_id, sequence_order)
);

CREATE INDEX IF NOT EXISTS idx_tickets_status_priority
    ON tickets(status, priority);
CREATE INDEX IF NOT EXISTS idx_tickets_created_at
    ON tickets(created_at);
CREATE INDEX IF NOT EXISTS idx_micro_tasks_ticket_order
    ON micro_tasks(ticket_id, sequence_order);
CREATE INDEX IF NOT EXISTS idx_micro_tasks_status
    ON micro_tasks(status);
