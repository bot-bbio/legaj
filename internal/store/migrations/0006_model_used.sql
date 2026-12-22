-- 0006: the model that wrote each AI draft (R68): a letter draft, and the
-- approved letter made from it; an answer's generated options; a round's
-- questions to ask. '' for rows written before, or by hand.
ALTER TABLE documents ADD COLUMN model TEXT NOT NULL DEFAULT '';
ALTER TABLE answers ADD COLUMN model TEXT NOT NULL DEFAULT '';
ALTER TABLE rounds ADD COLUMN questions_model TEXT NOT NULL DEFAULT '';
