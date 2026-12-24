-- 0011: per application, the letter focus the user picked on the job page
-- (R94; '' means LeGaJ matches the kind of job) and the reason the last
-- letter draft failed (R91; '' when the last one succeeded or none failed).
-- Track L's migration: renumbered to the next free version if another
-- track's lands first (D82).
ALTER TABLE applications ADD COLUMN letter_focus TEXT NOT NULL DEFAULT '';
ALTER TABLE applications ADD COLUMN letter_failure TEXT NOT NULL DEFAULT '';
