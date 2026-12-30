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
	// v3: inventory, uploaded images, priority, custom statuses, seasons, episode ratings, profiles
	`
ALTER TABLE entries ADD COLUMN priority INTEGER NOT NULL DEFAULT 0;
ALTER TABLE entries ADD COLUMN custom_status TEXT NOT NULL DEFAULT '';
ALTER TABLE entries ADD COLUMN custom_cover TEXT NOT NULL DEFAULT '';
ALTER TABLE entries ADD COLUMN custom_backdrop TEXT NOT NULL DEFAULT '';
ALTER TABLE media ADD COLUMN seasons TEXT NOT NULL DEFAULT '[]';
ALTER TABLE users ADD COLUMN profile TEXT NOT NULL DEFAULT '{}';
CREATE TABLE inventory (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	format TEXT NOT NULL DEFAULT '',
	edition TEXT NOT NULL DEFAULT '',
	location TEXT NOT NULL DEFAULT '',
	price REAL,
	currency TEXT NOT NULL DEFAULT '',
	purchased_at TEXT NOT NULL DEFAULT '',
	store TEXT NOT NULL DEFAULT '',
	condition TEXT NOT NULL DEFAULT '',
	quantity INTEGER NOT NULL DEFAULT 1,
	notes TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE INDEX inventory_entry ON inventory(entry_id);
CREATE INDEX inventory_user ON inventory(user_id);
CREATE TABLE attachments (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER REFERENCES entries(id) ON DELETE CASCADE,
	inventory_id INTEGER REFERENCES inventory(id) ON DELETE CASCADE,
	file TEXT NOT NULL,
	caption TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT 'photo',
	created_at TEXT NOT NULL
);
CREATE INDEX attachments_entry ON attachments(entry_id);
CREATE TABLE episode_ratings (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	episode INTEGER NOT NULL,
	score REAL,
	note TEXT NOT NULL DEFAULT '',
	rated_at TEXT NOT NULL,
	PRIMARY KEY (entry_id, episode)
);
`,
	// v4: reviews, favourite people, episode lists, extra indexes
	`
ALTER TABLE entries ADD COLUMN review TEXT NOT NULL DEFAULT '';
CREATE TABLE favorite_people (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	pkey TEXT NOT NULL,
	name TEXT NOT NULL,
	native TEXT NOT NULL DEFAULT '',
	role TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL DEFAULT '',
	image TEXT NOT NULL DEFAULT '',
	url TEXT NOT NULL DEFAULT '',
	media_id INTEGER REFERENCES media(id) ON DELETE SET NULL,
	created_at TEXT NOT NULL,
	UNIQUE(user_id, pkey)
);
CREATE TABLE media_episodes (
	media_id INTEGER NOT NULL REFERENCES media(id) ON DELETE CASCADE,
	abs INTEGER NOT NULL,
	season INTEGER NOT NULL DEFAULT 0,
	number INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL DEFAULT '',
	synopsis TEXT NOT NULL DEFAULT '',
	thumb TEXT NOT NULL DEFAULT '',
	aired TEXT NOT NULL DEFAULT '',
	runtime INTEGER NOT NULL DEFAULT 0,
	source TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (media_id, abs)
);
CREATE INDEX IF NOT EXISTS activity_entry_day ON activity(entry_id, day);
CREATE INDEX IF NOT EXISTS activity_user_day ON activity(user_id, day);
CREATE INDEX IF NOT EXISTS entries_user_status ON entries(user_id, status);
`,
	// v5: two-factor login
	`
ALTER TABLE users ADD COLUMN totp TEXT NOT NULL DEFAULT '';
`,
	// v6: advanced scoring
	`
ALTER TABLE entries ADD COLUMN subscores TEXT NOT NULL DEFAULT '';
`,
	// v7: a second thumbnail per episode (used when the first can't be loaded)
	`
ALTER TABLE media_episodes ADD COLUMN thumb_alt TEXT NOT NULL DEFAULT '';
`,
	// v8: notifications (errors, finished syncs and imports, upcoming releases)
	`
CREATE TABLE notifications (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	ts TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	link TEXT NOT NULL DEFAULT '',
	dedupe TEXT NOT NULL DEFAULT '',
	seen INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX notifications_user ON notifications(user_id, id);
CREATE UNIQUE INDEX notifications_dedupe ON notifications(user_id, dedupe) WHERE dedupe <> '';
`,
	// v9: reminders ("Watch this", "Rate this") that ring in the bell
	`
CREATE TABLE reminders (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER REFERENCES entries(id) ON DELETE CASCADE,
	text TEXT NOT NULL DEFAULT '',
	due TEXT NOT NULL,
	done INTEGER NOT NULL DEFAULT 0,
	announced INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX reminders_user ON reminders(user_id, done, due);
`,
	// v10: which file to use when an episode has more than one (episode types)
	`
CREATE TABLE file_prefs (
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	rel TEXT NOT NULL,
	hidden INTEGER NOT NULL DEFAULT 0,
	label TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (entry_id, rel)
);
`,
	// v11: hide or blur single entries; video markers and screenshots
	`
ALTER TABLE entries ADD COLUMN visibility TEXT NOT NULL DEFAULT '';
CREATE TABLE shots (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER REFERENCES entries(id) ON DELETE SET NULL,
	file TEXT NOT NULL DEFAULT '',
	at REAL NOT NULL DEFAULT -1,
	marker INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	image TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX shots_user ON shots(user_id, entry_id, id);
`,
	// v12: every play with its time, rewatch cycles, season ratings,
	// comments, lists other users can see
	`
CREATE TABLE plays (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	played_at TEXT NOT NULL,
	unit INTEGER NOT NULL DEFAULT 0,
	cycle INTEGER NOT NULL DEFAULT 1,
	source TEXT NOT NULL DEFAULT ''
);
CREATE INDEX plays_entry ON plays(entry_id, played_at);
CREATE INDEX plays_user ON plays(user_id, played_at);
CREATE TABLE rewatches (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	cycle INTEGER NOT NULL,
	started TEXT NOT NULL DEFAULT '',
	finished TEXT NOT NULL DEFAULT '',
	score REAL,
	note TEXT NOT NULL DEFAULT ''
);
CREATE INDEX rewatches_entry ON rewatches(entry_id, cycle);
CREATE TABLE season_ratings (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	season INTEGER NOT NULL,
	score REAL,
	note TEXT NOT NULL DEFAULT '',
	rated_at TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (entry_id, season)
);
CREATE TABLE comments (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	media_id INTEGER NOT NULL,
	season INTEGER NOT NULL DEFAULT -1,
	episode INTEGER NOT NULL DEFAULT -1,
	body TEXT NOT NULL,
	spoiler INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX comments_media ON comments(media_id, season, episode, id);
ALTER TABLE lists ADD COLUMN public INTEGER NOT NULL DEFAULT 0;
`,
	// 2.2.0: where you stopped (for every device), smart lists, goals, followed
	// studios and people with what was found for them, and intro / credits times
	`
CREATE TABLE play_positions (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	file TEXT NOT NULL,
	file_index INTEGER NOT NULL DEFAULT 0,
	episode INTEGER NOT NULL DEFAULT 0,
	pos REAL NOT NULL,
	dur REAL NOT NULL DEFAULT 0,
	device TEXT NOT NULL DEFAULT '',
	device_id TEXT NOT NULL DEFAULT '',
	updated TEXT NOT NULL,
	PRIMARY KEY (user_id, entry_id, file)
);
CREATE INDEX play_positions_recent ON play_positions(user_id, updated);
CREATE TABLE smart_lists (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	url TEXT NOT NULL,
	pinned INTEGER NOT NULL DEFAULT 1,
	created TEXT NOT NULL
);
CREATE TABLE goals (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	kind TEXT NOT NULL,
	type TEXT NOT NULL DEFAULT '',
	target INTEGER NOT NULL,
	year INTEGER NOT NULL DEFAULT 0,
	title TEXT NOT NULL DEFAULT '',
	created TEXT NOT NULL
);
CREATE TABLE follows (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	kind TEXT NOT NULL,
	name TEXT NOT NULL,
	created TEXT NOT NULL,
	checked TEXT NOT NULL DEFAULT '',
	UNIQUE (user_id, kind, name)
);
CREATE TABLE follow_hits (
	id INTEGER PRIMARY KEY,
	follow_id INTEGER NOT NULL REFERENCES follows(id) ON DELETE CASCADE,
	provider TEXT NOT NULL,
	ext_id TEXT NOT NULL,
	title TEXT NOT NULL,
	type TEXT NOT NULL DEFAULT '',
	cover TEXT NOT NULL DEFAULT '',
	release TEXT NOT NULL DEFAULT '',
	url TEXT NOT NULL DEFAULT '',
	found TEXT NOT NULL,
	seen INTEGER NOT NULL DEFAULT 0,
	UNIQUE (follow_id, provider, ext_id)
);
CREATE TABLE intro_marks (
	path TEXT PRIMARY KEY,
	size INTEGER NOT NULL DEFAULT 0,
	intro_start REAL NOT NULL DEFAULT -1,
	intro_end REAL NOT NULL DEFAULT -1,
	credits REAL NOT NULL DEFAULT -1,
	analysed TEXT NOT NULL
);
`,
	// watch orders (a franchise in your own order), tier list ranks, backlog keeps
	`
CREATE TABLE watch_orders (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL DEFAULT '',
	items TEXT NOT NULL DEFAULT '[]',
	created_at TEXT NOT NULL
);
CREATE INDEX watch_orders_user ON watch_orders(user_id);
CREATE TABLE tiers (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	tier TEXT NOT NULL,
	pos INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, entry_id)
);
CREATE TABLE backlog_keep (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	until TEXT NOT NULL,
	PRIMARY KEY (user_id, entry_id)
);
`,
	// signed-in devices: when each session was last used and from where; the sign-in history
	`
ALTER TABLE sessions ADD COLUMN last_seen TEXT NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN ip TEXT NOT NULL DEFAULT '';
CREATE TABLE sign_ins (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	at TEXT NOT NULL,
	ok INTEGER NOT NULL DEFAULT 1,
	ip TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT ''
);
CREATE INDEX sign_ins_user ON sign_ins(user_id, at);
`,
	// favourite characters and people in tiers (S…D)
	`
ALTER TABLE favorite_people ADD COLUMN tier TEXT NOT NULL DEFAULT '';
ALTER TABLE favorite_people ADD COLUMN tier_pos INTEGER NOT NULL DEFAULT 0;
`,
	// a link behind the Play button, corrections to the Franchise section, studio logos
	`
CREATE TABLE watch_links (
	entry_id INTEGER PRIMARY KEY REFERENCES entries(id) ON DELETE CASCADE,
	url TEXT NOT NULL,
	site TEXT NOT NULL DEFAULT ''
);
CREATE TABLE franchise_edits (
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	key TEXT NOT NULL,
	place TEXT NOT NULL,
	PRIMARY KEY (entry_id, key)
);
CREATE TABLE studio_logos (
	name TEXT PRIMARY KEY,
	url TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT '',
	checked_at TEXT NOT NULL DEFAULT ''
);
`,
	// the refresh token of a linked account (Trakt's sign-in lasts a short while)
	`
ALTER TABLE sync_accounts ADD COLUMN refresh TEXT NOT NULL DEFAULT '';
`,
	// what linked games take on disk, and the times to beat you typed
	`
CREATE TABLE disk_sizes (
	entry_id INTEGER PRIMARY KEY REFERENCES entries(id) ON DELETE CASCADE,
	path TEXT NOT NULL,
	bytes INTEGER NOT NULL DEFAULT 0,
	gone INTEGER NOT NULL DEFAULT 0,
	checked_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE beat_times (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	media_id INTEGER NOT NULL REFERENCES media(id) ON DELETE CASCADE,
	fast INTEGER NOT NULL DEFAULT 0,
	main INTEGER NOT NULL DEFAULT 0,
	full INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, media_id)
);
`,
	// replies to comments
	`
ALTER TABLE comments ADD COLUMN parent_id INTEGER REFERENCES comments(id) ON DELETE CASCADE;
CREATE INDEX comments_parent ON comments(parent_id);
`,
	// a comment can stay when its author's account is deleted (user_id NULL)
	`
CREATE TABLE comments_new (
	id INTEGER PRIMARY KEY,
	user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
	media_id INTEGER NOT NULL,
	season INTEGER NOT NULL DEFAULT -1,
	episode INTEGER NOT NULL DEFAULT -1,
	body TEXT NOT NULL,
	spoiler INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	parent_id INTEGER REFERENCES comments_new(id) ON DELETE CASCADE
);
INSERT INTO comments_new(id,user_id,media_id,season,episode,body,spoiler,created_at,parent_id)
	SELECT id,user_id,media_id,season,episode,body,spoiler,created_at,parent_id FROM comments ORDER BY id;
DROP TABLE comments;
ALTER TABLE comments_new RENAME TO comments;
CREATE INDEX comments_media ON comments(media_id, season, episode, id);
CREATE INDEX comments_parent ON comments(parent_id);
CREATE INDEX comments_user ON comments(user_id);
`,
	// Lookups that went through a whole table: who else tracks a title, the lists
	// and the history of an entry, and the rows that go when an entry or a title
	// is deleted (SQLite looks for them in every table that points at it).
	`
CREATE INDEX IF NOT EXISTS entries_media ON entries(media_id);
CREATE INDEX IF NOT EXISTS history_entry ON history(user_id, entry_id, ts);
CREATE INDEX IF NOT EXISTS list_items_entry ON list_items(entry_id);
CREATE INDEX IF NOT EXISTS shots_entry ON shots(entry_id);
CREATE INDEX IF NOT EXISTS reminders_entry ON reminders(entry_id);
CREATE INDEX IF NOT EXISTS play_positions_entry ON play_positions(entry_id);
CREATE INDEX IF NOT EXISTS tiers_entry ON tiers(entry_id);
CREATE INDEX IF NOT EXISTS backlog_keep_entry ON backlog_keep(entry_id);
CREATE INDEX IF NOT EXISTS attachments_inventory ON attachments(inventory_id);
CREATE INDEX IF NOT EXISTS favorite_people_media ON favorite_people(media_id);
`,
	// Voice actors in every language, apart from the title: only two pages read them.
	`
CREATE TABLE IF NOT EXISTS media_voices(
	media_id INTEGER PRIMARY KEY REFERENCES media(id) ON DELETE CASCADE,
	voices TEXT NOT NULL DEFAULT '[]'
);
`,
	// What sites answered about a title: its theme songs, its whole cast and staff.
	`
CREATE TABLE IF NOT EXISTS media_lookups(
	media_id INTEGER NOT NULL REFERENCES media(id) ON DELETE CASCADE,
	kind TEXT NOT NULL,
	data TEXT NOT NULL DEFAULT '',
	fetched TEXT NOT NULL DEFAULT '',
	PRIMARY KEY(media_id, kind)
);
`,
	// What an admin has limited for an account. Only an age limit is kept, no date of birth.
	`
CREATE TABLE IF NOT EXISTS user_limits(
	user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	max_age INTEGER NOT NULL DEFAULT -1,
	hide_unrated INTEGER NOT NULL DEFAULT 0,
	off TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	set_at TEXT NOT NULL DEFAULT '',
	seen_at TEXT NOT NULL DEFAULT ''
);
`,
	// Reading: where each book was left (doc is KOReader's own fingerprint of the
	// file, so e-readers and the browser share it), what was highlighted, and the
	// key an account's e-readers sign in with.
	`
CREATE TABLE IF NOT EXISTS book_positions(
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	doc TEXT NOT NULL,
	entry_id INTEGER REFERENCES entries(id) ON DELETE CASCADE,
	pct REAL NOT NULL DEFAULT 0,
	loc TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	device TEXT NOT NULL DEFAULT '',
	device_id TEXT NOT NULL DEFAULT '',
	updated INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY(user_id, doc)
);
CREATE INDEX IF NOT EXISTS book_positions_entry ON book_positions(entry_id);
CREATE TABLE IF NOT EXISTS book_marks(
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	doc TEXT NOT NULL,
	chapter INTEGER NOT NULL DEFAULT 0,
	loc TEXT NOT NULL DEFAULT '',
	loc_end TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	colour TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS book_marks_entry ON book_marks(entry_id);
CREATE INDEX IF NOT EXISTS book_marks_user ON book_marks(user_id, doc);
CREATE TABLE IF NOT EXISTS book_files(
	path TEXT PRIMARY KEY,
	stamp TEXT NOT NULL,
	doc TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS book_files_doc ON book_files(doc);
CREATE TABLE IF NOT EXISTS reader_keys(
	user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	hash TEXT NOT NULL,
	created_at TEXT NOT NULL,
	last_used TEXT NOT NULL DEFAULT '',
	device TEXT NOT NULL DEFAULT ''
);
`,
	// a copy that is with somebody: who, since when, and when it is due back
	`
ALTER TABLE inventory ADD COLUMN lent_to TEXT NOT NULL DEFAULT '';
ALTER TABLE inventory ADD COLUMN lent_at TEXT NOT NULL DEFAULT '';
ALTER TABLE inventory ADD COLUMN due_at TEXT NOT NULL DEFAULT '';
`,
	// what scans added for an account, and what they should leave alone
	`
CREATE TABLE IF NOT EXISTS scan_items(
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	key TEXT NOT NULL,
	path TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	type TEXT NOT NULL DEFAULT '',
	entry_id INTEGER REFERENCES entries(id) ON DELETE SET NULL,
	ignored INTEGER NOT NULL DEFAULT 0,
	at TEXT NOT NULL,
	UNIQUE(user_id, key)
);
CREATE INDEX IF NOT EXISTS scan_items_entry ON scan_items(entry_id);
`,
	// pictures of characters and people, looked up by name
	`
CREATE TABLE IF NOT EXISTS person_pictures(
	key TEXT PRIMARY KEY,
	url TEXT NOT NULL,
	source TEXT NOT NULL DEFAULT '',
	checked_at TEXT NOT NULL
);
`,
	// more folders, files and installed games of an entry: scanned titles linked to it
	`
CREATE TABLE IF NOT EXISTS entry_links(
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	entry_id INTEGER NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
	key TEXT NOT NULL,
	path TEXT NOT NULL DEFAULT '',
	label TEXT NOT NULL DEFAULT '',
	at TEXT NOT NULL,
	UNIQUE(user_id, key)
);
CREATE INDEX IF NOT EXISTS entry_links_entry ON entry_links(entry_id);
`,
	// services somebody pays for (see subscriptions.go)
	`
CREATE TABLE IF NOT EXISTS subscriptions(
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	plan TEXT NOT NULL DEFAULT '',
	url TEXT NOT NULL DEFAULT '',
	provides TEXT NOT NULL DEFAULT '',
	price REAL,
	currency TEXT NOT NULL DEFAULT '',
	every INTEGER NOT NULL DEFAULT 1,
	unit TEXT NOT NULL DEFAULT 'month',
	renews TEXT NOT NULL DEFAULT '',
	ends INTEGER NOT NULL DEFAULT 0,
	remind INTEGER NOT NULL DEFAULT 3,
	notes TEXT NOT NULL DEFAULT '',
	rang TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS subscriptions_user ON subscriptions(user_id);
`,
}
