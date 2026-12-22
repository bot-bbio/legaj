-- 0007: the Ghosted stage (R49). SQLite can't change a CHECK in place, so
-- applications is rebuilt with SQLite's 12-step procedure: create the new
-- table, copy every row, drop the old table, rename the new one, then
-- recreate its indexes. The runner runs this with foreign keys off and
-- checks every reference before it commits (D66), so the drop doesn't
-- cascade into documents, answers, rounds, follow-ups or stage events.
-- Columns, defaults and indexes are exactly those of 0002-0004.
CREATE TABLE applications_new (
    id             INTEGER PRIMARY KEY,
    company        TEXT    NOT NULL DEFAULT '',   -- '' = "Needs company" (R19)
    role           TEXT    NOT NULL DEFAULT '',
    location       TEXT    NOT NULL DEFAULT '',
    url            TEXT    NOT NULL DEFAULT '',   -- as clipped or pasted
    canonical_url  TEXT    NOT NULL DEFAULT '',   -- for dedupe (R15); '' = none
    description    TEXT    NOT NULL DEFAULT '',   -- the job description (R16)
    source         TEXT    NOT NULL CHECK (source IN ('clip', 'paste')),
    stage          TEXT    NOT NULL DEFAULT 'lead'
                   CHECK (stage IN ('lead', 'ready', 'applied', 'interviewing', 'offer', 'rejected', 'withdrawn', 'ghosted')),
    applied_at     TEXT,
    resume_file_id INTEGER REFERENCES resume_files(id) ON DELETE RESTRICT,  -- version used to apply (R10)
    notes          TEXT    NOT NULL DEFAULT '',
    created_at     TEXT    NOT NULL,
    updated_at     TEXT    NOT NULL,
    deleted_at     TEXT,                           -- soft delete, purged after the undo window (R13)
    delete_token   TEXT,                           -- the delete that removed it (0003)
    materials      TEXT    NOT NULL DEFAULT 'letter'
                   CHECK (materials IN ('', 'letter', 'answers', 'both'))  -- R26 (0004)
) STRICT;

INSERT INTO applications_new (id, company, role, location, url, canonical_url, description, source, stage,
    applied_at, resume_file_id, notes, created_at, updated_at, deleted_at, delete_token, materials)
SELECT id, company, role, location, url, canonical_url, description, source, stage,
    applied_at, resume_file_id, notes, created_at, updated_at, deleted_at, delete_token, materials
FROM applications;

DROP TABLE applications;
ALTER TABLE applications_new RENAME TO applications;

CREATE UNIQUE INDEX applications_canonical_url_live
    ON applications (canonical_url)
    WHERE deleted_at IS NULL AND canonical_url <> '';
CREATE INDEX applications_live_stage   ON applications (stage)      WHERE deleted_at IS NULL;
CREATE INDEX applications_live_created ON applications (created_at) WHERE deleted_at IS NULL;
CREATE INDEX applications_delete_token ON applications (delete_token) WHERE delete_token IS NOT NULL;
