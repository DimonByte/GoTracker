package core

// migrations are applied in order; index+1 is the schema version (PRAGMA user_version).
// Never edit an existing migration — append a new one.
var migrations = []string{
	// v1: initial schema
	`
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '');

CREATE TABLE users (
	id INTEGER PRIMARY KEY,
	username TEXT NOT NULL UNIQUE COLLATE NOCASE,
	password_hash TEXT NOT NULL,
	is_admin INTEGER NOT NULL DEFAULT 0,
	settings TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL
);

CREATE TABLE sessions (
	token_hash TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at TEXT NOT NULL,
	expires_at TEXT NOT NULL,
	user_agent TEXT NOT NULL DEFAULT ''
);

CREATE TABLE api_tokens (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	prefix TEXT NOT NULL,
	created_at TEXT NOT NULL,
	last_used TEXT NOT NULL DEFAULT ''
);

CREATE TABLE media (
	id INTEGER PRIMARY KEY,
	type TEXT NOT NULL,
	title TEXT NOT NULL,
	original_title TEXT NOT NULL DEFAULT '',
	alt_titles TEXT NOT NULL DEFAULT '[]',
	year INTEGER NOT NULL DEFAULT 0,
	release_date TEXT NOT NULL DEFAULT '',
	end_date TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	cover_url TEXT NOT NULL DEFAULT '',
	cover_local TEXT NOT NULL DEFAULT '',
	backdrop_url TEXT NOT NULL DEFAULT '',
	backdrop_local TEXT NOT NULL DEFAULT '',
	avg_rating REAL NOT NULL DEFAULT 0,
	rating_count INTEGER NOT NULL DEFAULT 0,
	ratings TEXT NOT NULL DEFAULT '{}',
	runtime INTEGER NOT NULL DEFAULT 0,
	total_units INTEGER NOT NULL DEFAULT 0,
	total_seasons INTEGER NOT NULL DEFAULT 0,
	volumes INTEGER NOT NULL DEFAULT 0,
	format TEXT NOT NULL DEFAULT '',
	air_status TEXT NOT NULL DEFAULT '',
	genres TEXT NOT NULL DEFAULT '[]',
	tags TEXT NOT NULL DEFAULT '[]',
	studios TEXT NOT NULL DEFAULT '[]',
	creators TEXT NOT NULL DEFAULT '[]',
	cast_json TEXT NOT NULL DEFAULT '[]',
	staff TEXT NOT NULL DEFAULT '[]',
	platforms TEXT NOT NULL DEFAULT '[]',
	country TEXT NOT NULL DEFAULT '',
	language TEXT NOT NULL DEFAULT '',
	is_adult INTEGER NOT NULL DEFAULT 0,
	next_air_at TEXT NOT NULL DEFAULT '',
	next_episode INTEGER NOT NULL DEFAULT 0,
	sources TEXT NOT NULL DEFAULT '{}',
	extra TEXT NOT NULL DEFAULT '{}',
	manual INTEGER NOT NULL DEFAULT 0,
	meta_updated_at TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX media_type_title ON media(type, title COLLATE NOCASE);

CREATE TABLE media_ids (
	media_id INTEGER NOT NULL REFERENCES media(id) ON DELETE CASCADE,
	provider TEXT NOT NULL,
	external_id TEXT NOT NULL,
	url TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (provider, external_id)
);
CREATE INDEX media_ids_media ON media_ids(media_id);

CREATE TABLE entries (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	media_id INTEGER NOT NULL REFERENCES media(id) ON DELETE CASCADE,
	status TEXT NOT NULL DEFAULT 'planned',
	score REAL,
	progress INTEGER NOT NULL DEFAULT 0,
	repeats INTEGER NOT NULL DEFAULT 0,
	owned INTEGER NOT NULL DEFAULT 0,
	owned_format TEXT NOT NULL DEFAULT '',
	favorite INTEGER NOT NULL DEFAULT 0,
	private INTEGER NOT NULL DEFAULT 0,
	start_date TEXT NOT NULL DEFAULT '',
	end_date TEXT NOT NULL DEFAULT '',
	playtime_minutes INTEGER NOT NULL DEFAULT 0,
	notes TEXT NOT NULL DEFAULT '',
	tags TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	UNIQUE (user_id, media_id)
);
CREATE INDEX entries_user_status ON entries(user_id, status);
CREATE INDEX entries_user_updated ON entries(user_id, updated_at);

CREATE TABLE activity (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER REFERENCES entries(id) ON DELETE CASCADE,
	media_id INTEGER,
	day TEXT NOT NULL,
	kind TEXT NOT NULL,
	amount INTEGER NOT NULL DEFAULT 0,
	minutes INTEGER NOT NULL DEFAULT 0,
	detail TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX activity_user_day ON activity(user_id, day);
CREATE INDEX activity_entry ON activity(entry_id);

CREATE TABLE lists (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE TABLE list_items (
	list_id INTEGER NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	added_at TEXT NOT NULL,
	PRIMARY KEY (list_id, entry_id)
);

CREATE TABLE sync_accounts (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	provider TEXT NOT NULL,
	username TEXT NOT NULL DEFAULT '',
	token TEXT NOT NULL DEFAULT '',
	push INTEGER NOT NULL DEFAULT 0,
	last_sync TEXT NOT NULL DEFAULT '',
	last_result TEXT NOT NULL DEFAULT '',
	UNIQUE (user_id, provider)
);

CREATE TABLE dup_ignore (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	a INTEGER NOT NULL,
	b INTEGER NOT NULL,
	PRIMARY KEY (user_id, a, b)
);
`,
	// v2: age ratings, local media files, audit history, per-user vault
	`
ALTER TABLE media ADD COLUMN age_rating TEXT NOT NULL DEFAULT '';
ALTER TABLE media ADD COLUMN age_min INTEGER NOT NULL DEFAULT -1;
ALTER TABLE entries ADD COLUMN local_path TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN vault TEXT NOT NULL DEFAULT '';
CREATE TABLE history (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	ts TEXT NOT NULL,
	action TEXT NOT NULL,
	source TEXT NOT NULL DEFAULT 'web',
	entry_id INTEGER,
	media_id INTEGER,
	title TEXT NOT NULL DEFAULT '',
	media_type TEXT NOT NULL DEFAULT '',
	field TEXT NOT NULL DEFAULT '',
	old_value TEXT NOT NULL DEFAULT '',
	new_value TEXT NOT NULL DEFAULT '',
	detail TEXT NOT NULL DEFAULT ''
);
CREATE INDEX history_user_ts ON history(user_id, ts);
CREATE INDEX media_age ON media(age_min);
`,
}
