-- 0008: the baseline of the last resume read (R64): a JSON object with a
-- hash of each profile section as that read gave it. A section whose hash
-- differs now was edited by hand since. NULL when the profile has never
-- been saved from a read (every V2 profile), which makes every non-empty
-- section count as edited (P-F8).
ALTER TABLE profile ADD COLUMN last_read TEXT CHECK (last_read IS NULL OR json_valid(last_read));
