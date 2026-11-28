#!/usr/bin/env python3
"""Recover a GoTracker user's encrypted vault data without GoTracker.

Use this if GoTracker itself can't run but you still have the database file
(gotracker.db) and the user's password.

It NEVER changes the original file. It writes:
  * a decrypted copy of the database, which GoTracker can open normally
    (that user's vault is switched off in the copy), and
  * optionally a CSV of the user's library with the decrypted notes and tags.

Requirements: Python 3.8+ and the "cryptography" package:
    pip install cryptography

Usage:
    python recover_vault.py gotracker.db USERNAME
    python recover_vault.py gotracker.db USERNAME --out recovered.db --csv library.csv

Vault format (for writing your own tool):
    key        = scrypt(password, salt, N=32768, r=8, p=1, length=32)
    salt       = base64 (standard alphabet, no padding) in users.vault JSON {"salt": ...}
    check      = users.vault JSON {"check": ...} decrypts to "gotracker-vault"
    value      = "enc:v1:" + base64(nonce[12] || AES-256-GCM ciphertext || tag[16])
    encrypted  = entries.notes, entries.tags (a JSON array), entries.review (1.2+), sync_accounts.token,
                 inventory.location / .store / .notes (GoTracker 1.2+)
"""
import argparse
import base64
import csv
import getpass
import hashlib
import json
import sqlite3
import sys

try:
    from cryptography.hazmat.primitives.ciphers.aead import AESGCM
except ImportError:
    sys.exit("Missing dependency: run  pip install cryptography")

PREFIX = "enc:v1:"


def b64(s):
    return base64.b64decode(s + "=" * (-len(s) % 4))


def derive_key(password, salt):
    return hashlib.scrypt(password.encode("utf-8"), salt=salt, n=1 << 15, r=8, p=1, dklen=32, maxmem=128 * 1024 * 1024)


def decrypt(key, value):
    if not isinstance(value, str) or not value.startswith(PREFIX):
        return value
    raw = b64(value[len(PREFIX):])
    return AESGCM(key).decrypt(raw[:12], raw[12:], None).decode("utf-8")


def main():
    ap = argparse.ArgumentParser(description="Decrypt a GoTracker user's vault into a copy of the database.")
    ap.add_argument("database", help="path to gotracker.db (or a backup .db)")
    ap.add_argument("username", help="the GoTracker user whose vault to decrypt")
    ap.add_argument("--out", default="gotracker-recovered.db", help="decrypted copy to write (default: gotracker-recovered.db)")
    ap.add_argument("--csv", help="also write the user's library (with decrypted notes) to this CSV file")
    ap.add_argument("--password", help="password (prompted for if omitted, which is safer)")
    a = ap.parse_args()

    src = sqlite3.connect(f"file:{a.database}?mode=ro", uri=True)
    row = src.execute("SELECT id, vault FROM users WHERE username = ? COLLATE NOCASE", (a.username,)).fetchone()
    if not row:
        sys.exit(f"No user named {a.username!r} in {a.database}")
    user_id, vault_json = row
    if not vault_json:
        sys.exit(f"{a.username} has no encrypted vault - nothing to decrypt.")
    vault = json.loads(vault_json)

    password = a.password or getpass.getpass(f"Password for {a.username}: ")
    key = derive_key(password, b64(vault["salt"]))
    try:
        if decrypt(key, vault["check"]) != "gotracker-vault":
            raise ValueError
    except Exception:
        sys.exit("Wrong password (the vault check did not decrypt).")

    # Copy the whole database first; only the copy is modified.
    dst = sqlite3.connect(a.out)
    src.backup(dst)
    src.close()

    n_entries = n_tokens = 0
    cols = [r[1] for r in dst.execute("PRAGMA table_info(entries)")]
    has_review = "review" in cols
    q = "SELECT id, notes, tags, " + ("review" if has_review else "''") + " FROM entries WHERE user_id = ?"
    for entry_id, notes, tags, review in dst.execute(q, (user_id,)).fetchall():
        new_notes, new_tags, new_review = decrypt(key, notes), decrypt(key, tags), decrypt(key, review)
        if (new_notes, new_tags, new_review) != (notes, tags, review):
            if has_review:
                dst.execute("UPDATE entries SET notes = ?, tags = ?, review = ? WHERE id = ?", (new_notes, new_tags, new_review, entry_id))
            else:
                dst.execute("UPDATE entries SET notes = ?, tags = ? WHERE id = ?", (new_notes, new_tags, entry_id))
            n_entries += 1
    for acc_id, token in dst.execute("SELECT id, token FROM sync_accounts WHERE user_id = ?", (user_id,)).fetchall():
        new = decrypt(key, token)
        if new != token:
            dst.execute("UPDATE sync_accounts SET token = ? WHERE id = ?", (new, acc_id))
            n_tokens += 1
    n_inv = 0
    has_inv = dst.execute("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'inventory'").fetchone()
    if has_inv:
        for inv_id, loc, store, notes in dst.execute(
                "SELECT id, location, store, notes FROM inventory WHERE user_id = ?", (user_id,)).fetchall():
            new = (decrypt(key, loc), decrypt(key, store), decrypt(key, notes))
            if new != (loc, store, notes):
                dst.execute("UPDATE inventory SET location = ?, store = ?, notes = ? WHERE id = ?", (*new, inv_id))
                n_inv += 1
    dst.execute("UPDATE users SET vault = '' WHERE id = ?", (user_id,))
    dst.commit()
    print(f"Decrypted {n_entries} entries, {n_inv} inventory items and {n_tokens} account tokens -> {a.out}")

    if a.csv:
        rows = dst.execute(
            """SELECT m.type, m.title, m.year, e.status, e.score, e.progress, m.total_units, e.start_date, e.end_date,
                      e.owned, e.favorite, e.notes, e.tags
               FROM entries e JOIN media m ON m.id = e.media_id WHERE e.user_id = ? ORDER BY m.type, m.title""",
            (user_id,),
        ).fetchall()
        with open(a.csv, "w", newline="", encoding="utf-8") as f:
            w = csv.writer(f)
            w.writerow(["type", "title", "year", "status", "score_0_100", "progress", "total", "start_date", "end_date",
                        "owned", "favorite", "notes", "tags"])
            for r in rows:
                r = list(r)
                try:
                    r[-1] = ", ".join(json.loads(r[-1] or "[]"))
                except ValueError:
                    pass
                w.writerow(r)
        print(f"Wrote {len(rows)} entries -> {a.csv}")
    dst.close()


if __name__ == "__main__":
    main()
