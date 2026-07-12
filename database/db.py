import sqlite3
from pathlib import Path

class DatabaseManager:
    def __init__(self, db_path: str):
        self.path = db_path
        Path(db_path).parent.mkdir(parents=True, exist_ok=True)
        self._init_db()

    def _init_db(self):
        con = sqlite3.connect(self.path, check_same_thread=False, timeout=10)
        cur = con.cursor()

        cur.execute("PRAGMA journal_mode=WAL;")
        cur.execute("PRAGMA synchronous=NORMAL;")

        # users
        cur.execute("""
        CREATE TABLE IF NOT EXISTS users (
            user_id INTEGER PRIMARY KEY,
            full_name TEXT,
            created_at INTEGER DEFAULT (strftime('%s', 'now')),
            banned INTEGER DEFAULT 0
        );
        """)
        # memes
        cur.execute("""
        CREATE TABLE IF NOT EXISTS memes (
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
            created_at INTEGER DEFAULT (strftime('%s','now'))
        );
        """)
        # meme tags
        cur.execute("""
        CREATE TABLE IF NOT EXISTS meme_tags (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            meme_uuid TEXT NOT NULL,
            tag TEXT NOT NULL
        );
        """)
        # meme votes
        cur.execute("""
        CREATE TABLE IF NOT EXISTS meme_votes (
            meme_uuid TEXT NOT NULL,
            user_id INTEGER NOT NULL,
            vote INTEGER NOT NULL,
            PRIMARY KEY (meme_uuid, user_id)
        );
        """)
        # meme usage
        cur.execute("""
        CREATE TABLE IF NOT EXISTS meme_usage (
            id INTEGER PRIMARY KEY,
            meme_uuid TEXT NOT NULL,
            user_id INTEGER NOT NULL,
            query_text TEXT,
            created_at INTEGER DEFAULT (strftime('%s', 'now'))
        );
        """)

        # users: pagination (ORDER BY created_at DESC LIMIT/OFFSET)
        cur.execute("CREATE INDEX IF NOT EXISTS idx_users_created ON users(created_at DESC);")
        # users: banned counters / unban_all (partial index — tiny and cheap)
        cur.execute("CREATE INDEX IF NOT EXISTS idx_users_banned ON users(banned) WHERE banned = 1;")

        # memes: duplicate detection & lookup by file_id
        cur.execute("CREATE INDEX IF NOT EXISTS idx_memes_file_id ON memes(file_id);")
        # memes: main inline browse/search filter + default ordering
        cur.execute("CREATE INDEX IF NOT EXISTS idx_memes_status_created ON memes(is_verified, is_banned, created_at DESC);")
        # memes: leaderboard (covering: filter -> group by publisher -> count)
        cur.execute("CREATE INDEX IF NOT EXISTS idx_memes_status_publisher ON memes(is_verified, is_banned, publisher_user_id, created_at);")
        # memes: per-user stats (publisher's memes, today's memes)
        cur.execute("CREATE INDEX IF NOT EXISTS idx_memes_publisher ON memes(publisher_user_id, is_verified, is_banned, created_at);")
        # memes: "today" global counters
        cur.execute("CREATE INDEX IF NOT EXISTS idx_memes_created ON memes(created_at);")
        # memes: title search index kept for exact/prefix lookups
        cur.execute("CREATE INDEX IF NOT EXISTS idx_memes_title ON memes(title COLLATE NOCASE);")

        # meme_tags: get/update/delete tags of a meme + EXISTS() probe in search
        cur.execute("CREATE INDEX IF NOT EXISTS idx_tags_meme_uuid ON meme_tags(meme_uuid, tag);")

        # meme_usage: covering index for the search_inline correlated subquery
        # (user_id, meme_uuid) lookup + MAX(created_at) resolved from the index alone
        cur.execute("CREATE INDEX IF NOT EXISTS idx_usage_user_meme ON meme_usage(user_id, meme_uuid, created_at);")
        # meme_usage: cascade deletes / per-meme stats
        cur.execute("CREATE INDEX IF NOT EXISTS idx_usage_meme ON meme_usage(meme_uuid);")
        # meme_usage: "today" global counters
        cur.execute("CREATE INDEX IF NOT EXISTS idx_usage_created ON meme_usage(created_at);")

        con.commit()
        con.close()