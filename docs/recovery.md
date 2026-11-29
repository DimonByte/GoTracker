[← Back to the README](../README.md)

# Recovering data without GoTracker

If GoTracker won't start, your data is still readable: the library is a normal SQLite file, and two small standalone Python scripts undo the encryption. Neither script ever changes the original file.

## An encrypted database (`gotracker.db.enc`)

If the whole database is encrypted (`gotracker.db.enc`) and GoTracker won't start, [`tools/decrypt_db.py`](../tools/decrypt_db.py) turns it (or any `*.db.enc` backup) back into a normal SQLite file with the passphrase. It never changes the original.

```powershell
pip install cryptography
python tools\decrypt_db.py "%AppData%\GoTracker\gotracker.db.enc" --out gotracker.db
```

Format: `"GTDBENC1"` | salt (16 bytes) | nonce (12) | AES-256-GCM ciphertext + tag, key = `scrypt(passphrase, salt, N=32768, r=8, p=1, 32)`, with the 8-byte header as additional authenticated data.

## An encrypted vault (notes, tags, account tokens)

If GoTracker has a serious problem and won't start, you can still get your encrypted notes, tags and account tokens back. You need the database file and the user's password. [`tools/recover_vault.py`](../tools/recover_vault.py) is a small standalone script and needs nothing from GoTracker.

```powershell
pip install cryptography
python tools\recover_vault.py "%AppData%\GoTracker\gotracker.db" YourUsername --out recovered.db --csv my-library.csv
```

- It asks for the password. With a wrong password it stops, and nothing is written.
- **The original database is never changed.** The script writes `recovered.db`, a full copy with that user's data decrypted and their vault switched off. GoTracker can open it like any other database: rename it to `gotracker.db` in a data folder, or restore it from Admin → Database.
- `--csv` also writes your library (titles, statuses, scores, dates and decrypted notes and tags) to a spreadsheet-friendly file.
- It works on backups too (`backups\*.db`), so you can recover from an older copy.

## Vault format, if you'd rather write your own tool

| Part | Details |
|---|---|
| Key | `scrypt(password, salt, N=32768, r=8, p=1, length=32)` |
| Salt | `users.vault` column, JSON `{"salt": …}`. Base64, standard alphabet, no padding |
| Password check | `users.vault` JSON `{"check": …}` decrypts to the text `gotracker-vault` |
| Encrypted value | `"enc:v1:"` + base64(12-byte nonce ‖ AES-256-GCM ciphertext ‖ 16-byte tag) |
| Encrypted columns | `entries.notes`, `entries.tags` (a JSON array once decrypted), `entries.review`, `sync_accounts.token`, `inventory.location`, `inventory.store`, `inventory.notes` |

Every other column (titles, statuses, scores, progress, dates, history) is stored unencrypted, so any SQLite tool can read it, e.g. [DB Browser for SQLite](https://sqlitebrowser.org/).

## Without any encryption

An unencrypted `gotracker.db` (or any `backups/*.db`) opens directly in any SQLite tool, such as [DB Browser for SQLite](https://sqlitebrowser.org/). Everything except vault-encrypted columns is readable.
