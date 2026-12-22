-- 0010: where a letter's PDF is (R55, R81). file_root names the folder
-- file_path is relative to: 'data', the data folder (V2's letters, and any
-- approved before a save folder was chosen), or 'save', the save folder.
-- located marks a file the user found with Locate…, which LeGaJ never
-- deletes; file_sha256 is the PDF as LeGaJ wrote it, so a purge sends a
-- letter to the Recycle Bin only if nobody changed it.
ALTER TABLE documents ADD COLUMN file_root TEXT NOT NULL DEFAULT 'data' CHECK (file_root IN ('data', 'save'));
ALTER TABLE documents ADD COLUMN located INTEGER NOT NULL DEFAULT 0 CHECK (located IN (0, 1));
ALTER TABLE documents ADD COLUMN file_sha256 TEXT;
