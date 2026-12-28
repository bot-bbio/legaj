-- 0009: where the resume's copy sits in the save folder (R54), relative to it,
-- so changing the folder moves the copy and the Files tab knows it as
-- LeGaJ's. NULL until a folder is chosen and the copy made.
ALTER TABLE resume_files ADD COLUMN saved_path TEXT;
