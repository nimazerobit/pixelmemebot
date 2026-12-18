package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/nimazerobit/pixelmemebot/internal/search"
)

func Open(dbPath string) (*sql.DB, error) {
	if dbPath != ":memory:" && dbPath != "" {
		dir := filepath.Dir(dbPath)
		if dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	if dbPath == ":memory:" || dbPath == "" {
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(8)
		db.SetMaxIdleConns(8)
	}

	if err := initSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func initSchema(db *sql.DB) error {
	stmts := []string{
		`PRAGMA busy_timeout = 10000;`,
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA synchronous = NORMAL;`,
		`PRAGMA temp_store = MEMORY;`,
		`PRAGMA cache_size = -16384;`,
		`PRAGMA mmap_size = 67108864;`,
		`CREATE TABLE IF NOT EXISTS users (
			user_id INTEGER PRIMARY KEY,
			full_name TEXT,
			created_at INTEGER DEFAULT (strftime('%s', 'now')),
			banned INTEGER DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS memes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT UNIQUE NOT NULL,
			title TEXT NOT NULL,
			file_id TEXT NOT NULL,
			type TEXT NOT NULL,
			publisher_user_id INTEGER NOT NULL,
			is_verified INTEGER DEFAULT 0,
			is_banned INTEGER DEFAULT 0,
			review_message_id INTEGER,
			review_chat_id INTEGER,
			created_at INTEGER DEFAULT (strftime('%s','now')),
			usage_count INTEGER NOT NULL DEFAULT 0,
			search_text TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS meme_tags (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			meme_uuid TEXT NOT NULL,
			tag TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS meme_votes (
			meme_uuid TEXT NOT NULL,
			user_id INTEGER NOT NULL,
			vote INTEGER NOT NULL,
			PRIMARY KEY (meme_uuid, user_id)
		);`,
		`CREATE TABLE IF NOT EXISTS meme_usage (
			id INTEGER PRIMARY KEY,
			meme_uuid TEXT NOT NULL,
			user_id INTEGER NOT NULL,
			query_text TEXT,
			created_at INTEGER DEFAULT (strftime('%s', 'now'))
		);`,
		`DROP INDEX IF EXISTS idx_usage_uuid;`,
		`CREATE INDEX IF NOT EXISTS idx_users_created ON users(created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_users_banned ON users(banned) WHERE banned = 1;`,
		`CREATE INDEX IF NOT EXISTS idx_memes_file_id ON memes(file_id);`,
		`CREATE INDEX IF NOT EXISTS idx_memes_status_created ON memes(is_verified, is_banned, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_memes_status_publisher ON memes(is_verified, is_banned, publisher_user_id, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_memes_publisher ON memes(publisher_user_id, is_verified, is_banned, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_memes_created ON memes(created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_memes_title ON memes(title COLLATE NOCASE);`,
		`CREATE INDEX IF NOT EXISTS idx_tags_meme_uuid ON meme_tags(meme_uuid, tag);`,
		`CREATE INDEX IF NOT EXISTS idx_tags_tag ON meme_tags(tag COLLATE NOCASE, meme_uuid);`,
		`CREATE INDEX IF NOT EXISTS idx_usage_user_meme ON meme_usage(user_id, meme_uuid, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_usage_user_created ON meme_usage(user_id, created_at);`,
		`CREATE INDEX IF NOT EXISTS idx_usage_meme ON meme_usage(meme_uuid);`,
		`CREATE INDEX IF NOT EXISTS idx_usage_created ON meme_usage(created_at);`,
	}

	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}

	if err := migrateMemesColumns(db); err != nil {
		return err
	}
	if err := ensureUniqueTags(db); err != nil {
		return err
	}
	if err := initFTS(db); err != nil {
		return err
	}
	return nil
}

func migrateMemesColumns(db *sql.DB) error {
	cols, err := tableColumns(db, "memes")
	if err != nil {
		return err
	}
	addedUsage := false
	if !cols["usage_count"] {
		if _, err := db.Exec(`ALTER TABLE memes ADD COLUMN usage_count INTEGER NOT NULL DEFAULT 0;`); err != nil {
			return err
		}
		addedUsage = true
	}
	if !cols["search_text"] {
		if _, err := db.Exec(`ALTER TABLE memes ADD COLUMN search_text TEXT NOT NULL DEFAULT '';`); err != nil {
			return err
		}
	}
	if addedUsage {
		if _, err := db.Exec(`
			UPDATE memes
			SET usage_count = (
				SELECT COUNT(*) FROM meme_usage mu WHERE mu.meme_uuid = memes.uuid
			)
		`); err != nil {
			return err
		}
	}
	return nil
}

func tableColumns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[strings.ToLower(name)] = true
	}
	return cols, rows.Err()
}

func ensureUniqueTags(db *sql.DB) error {
	// Remove duplicate (meme_uuid, tag) rows before creating the unique index.
	if _, err := db.Exec(`
		DELETE FROM meme_tags
		WHERE id NOT IN (
			SELECT MIN(id) FROM meme_tags GROUP BY meme_uuid, tag
		)
	`); err != nil {
		return err
	}
	_, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_tags_unique ON meme_tags(meme_uuid, tag);`)
	return err
}

func initFTS(db *sql.DB) error {
	ftsStmts := []string{
		`CREATE VIRTUAL TABLE IF NOT EXISTS memes_fts USING fts5(
			uuid UNINDEXED,
			title,
			tags,
			search_text,
			tokenize = 'unicode61 remove_diacritics 2'
		);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS memes_fts_trigram USING fts5(
			uuid UNINDEXED,
			search_text,
			tokenize = 'trigram'
		);`,
	}
	for _, s := range ftsStmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}

	// Backfill search_text and FTS tables if memes exist but FTS is empty.
	var memeCount, ftsCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM memes WHERE is_verified = 1 AND is_banned = 0`).Scan(&memeCount); err != nil {
		return err
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM memes_fts`).Scan(&ftsCount); err != nil {
		return err
	}
	if memeCount > 0 && ftsCount == 0 {
		return rebuildFTS(db)
	}
	return nil
}

func rebuildFTS(db *sql.DB) error {
	rows, err := db.Query(`
		SELECT m.uuid, m.title, COALESCE(GROUP_CONCAT(mt.tag, ' '), '')
		FROM memes m
		LEFT JOIN meme_tags mt ON mt.meme_uuid = m.uuid
		WHERE m.is_verified = 1 AND m.is_banned = 0
		GROUP BY m.uuid, m.title
	`)
	if err != nil {
		return err
	}
	type item struct {
		uuid, title, tags, searchText string
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.uuid, &it.title, &it.tags); err != nil {
			rows.Close()
			return err
		}
		it.searchText = search.NormalizeText(it.title + " " + it.tags)
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM memes_fts`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM memes_fts_trigram`); err != nil {
		return err
	}

	updStmt, err := tx.Prepare(`UPDATE memes SET search_text = ? WHERE uuid = ?`)
	if err != nil {
		return err
	}
	defer updStmt.Close()

	ftsStmt, err := tx.Prepare(`INSERT INTO memes_fts (uuid, title, tags, search_text) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer ftsStmt.Close()

	triStmt, err := tx.Prepare(`INSERT INTO memes_fts_trigram (uuid, search_text) VALUES (?, ?)`)
	if err != nil {
		return err
	}
	defer triStmt.Close()

	for _, it := range items {
		if _, err := updStmt.Exec(it.searchText, it.uuid); err != nil {
			return err
		}
		if _, err := ftsStmt.Exec(it.uuid, search.NormalizeText(it.title), search.NormalizeText(it.tags), it.searchText); err != nil {
			return err
		}
		if _, err := triStmt.Exec(it.uuid, it.searchText); err != nil {
			return err
		}
	}
	return tx.Commit()
}
