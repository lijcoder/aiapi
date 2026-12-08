-- v3 → v4：files 表增加原始文件名，供 Anthropic Files API 回显。
-- 非破坏性；历史记录 filename 为空串。
ALTER TABLE files ADD COLUMN filename TEXT NOT NULL DEFAULT '';
