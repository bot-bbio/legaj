-- Follow-up kinds and questions per application (R84, R85, D90 d). The
-- number is the next free one when track I lands (D82).
--
-- SQLite can't change a CHECK or a foreign key's ON DELETE in place, so
-- followups is rebuilt with the 12-step procedure 0007 uses: create the new
-- table, copy every row, drop the old table, rename the new one, recreate
-- its index. The runner runs this with foreign keys off and checks every
-- reference before it commits (D66). Columns, defaults and the index are
-- those of 0002 and 0005, in their order, except:
--   kind          check-in and custom join the two old kinds (R84);
--   round_id      a deleted round now unlinks its follow-ups instead of
--                 deleting them, so sent history survives (R84).
-- and three columns are added at the end:
--   due_kind,     the due item a follow-up was opened from (R84): its kind
--   due_round_id  (never custom, which is never due: R86) and its round
--                 (NULL for a nudge). NULL kind: written with no due item.
--                 A deleted round clears due_round_id. Every row from before
--                 was written for its own kind and round, which is the due
--                 item it answers, so they're copied from kind and round_id;
--   model         the model of the last guided rewrite (R87, R68); '' none.
CREATE TABLE followups_new (
    id             INTEGER PRIMARY KEY,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    round_id       INTEGER REFERENCES rounds(id) ON DELETE SET NULL,  -- the round it's about, if any
    kind           TEXT    NOT NULL CHECK (kind IN ('applied_nudge', 'thank_you', 'check_in', 'custom')),
    status         TEXT    NOT NULL CHECK (status IN ('draft', 'sent', 'skipped')),
    subject        TEXT    NOT NULL DEFAULT '',
    body           TEXT    NOT NULL DEFAULT '',
    created_at     TEXT    NOT NULL,
    resolved_at    TEXT,
    recipient      TEXT    NOT NULL DEFAULT '',                       -- R29 (0005)
    due_kind       TEXT    CHECK (due_kind IS NULL OR due_kind IN ('applied_nudge', 'thank_you', 'check_in')),
    due_round_id   INTEGER REFERENCES rounds(id) ON DELETE SET NULL,
    model          TEXT    NOT NULL DEFAULT ''
) STRICT;

INSERT INTO followups_new (id, application_id, round_id, kind, status, subject, body, created_at, resolved_at,
    recipient, due_kind, due_round_id)
SELECT id, application_id, round_id, kind, status, subject, body, created_at, resolved_at,
    recipient, kind, round_id
FROM followups;

DROP TABLE followups;
ALTER TABLE followups_new RENAME TO followups;

CREATE INDEX followups_app ON followups (application_id);

-- The application's questions to ask and the model that wrote them (R85,
-- R68), stored as rounds.questions is (0002, 0006). rounds.questions stays,
-- unused (D83).
ALTER TABLE applications ADD COLUMN questions TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(questions));
ALTER TABLE applications ADD COLUMN questions_model TEXT NOT NULL DEFAULT '';
