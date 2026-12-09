-- Inode counts per file system. Nullable: rows written before this migration, and file systems without an
-- inode count, stay NULL.
ALTER TABLE raw_fs ADD COLUMN inodes_used INTEGER;
ALTER TABLE raw_fs ADD COLUMN inodes_total INTEGER;
ALTER TABLE minute_fs ADD COLUMN inodes_used_avg REAL;
ALTER TABLE minute_fs ADD COLUMN inodes_used_max INTEGER;
ALTER TABLE minute_fs ADD COLUMN inodes_total INTEGER;
ALTER TABLE hour_fs ADD COLUMN inodes_used_avg REAL;
ALTER TABLE hour_fs ADD COLUMN inodes_used_max INTEGER;
ALTER TABLE hour_fs ADD COLUMN inodes_total INTEGER;
