#!/usr/bin/env python3
"""Decrypt a GoTracker encrypted database (gotracker.db.enc) without GoTracker.

Use this if GoTracker can't run but you still have gotracker.db.enc (or an
encrypted backup, *.db.enc) and the database passphrase.

It NEVER changes the original file. It writes a normal SQLite database that any
SQLite tool (or GoTracker, after renaming it to gotracker.db) can open. If users
also had their personal vault turned on, run recover_vault.py on the result.

Requirements: Python 3.8+ and the "cryptography" package:
    pip install cryptography

Usage:
    python decrypt_db.py gotracker.db.enc --out gotracker.db

File format (for writing your own tool):
    "GTDBENC1" (8 bytes) | salt (16) | nonce (12) | AES-256-GCM ciphertext + tag (16)
    key = scrypt(passphrase, salt, N=32768, r=8, p=1, length=32)
    the 8-byte "GTDBENC1" header is the GCM additional authenticated data
"""
import argparse
import getpass
import hashlib
import os
import sys

try:
    from cryptography.hazmat.primitives.ciphers.aead import AESGCM
    from cryptography.exceptions import InvalidTag
except ImportError:
    sys.exit("Missing dependency: run  pip install cryptography")

MAGIC = b"GTDBENC1"


def main():
    ap = argparse.ArgumentParser(description="Decrypt a GoTracker encrypted database.")
    ap.add_argument("encrypted", help="gotracker.db.enc or an encrypted backup (*.db.enc)")
    ap.add_argument("--out", default="gotracker-decrypted.db", help="where to write the decrypted database")
    a = ap.parse_args()

    with open(a.encrypted, "rb") as f:
        data = f.read()
    if len(data) < 8 + 16 + 12 + 16 or data[:8] != MAGIC:
        sys.exit("This is not a GoTracker encrypted database.")
    if os.path.exists(a.out):
        sys.exit(f"{a.out} already exists — pick another --out")

    pw = getpass.getpass("Database passphrase: ")
    salt, nonce, body = data[8:24], data[24:36], data[36:]
    key = hashlib.scrypt(pw.encode("utf-8"), salt=salt, n=1 << 15, r=8, p=1, dklen=32, maxmem=128 * 1024 * 1024)
    try:
        plain = AESGCM(key).decrypt(nonce, body, MAGIC)
    except InvalidTag:
        sys.exit("Wrong passphrase (or the file is damaged). Nothing was written.")
    with open(a.out, "wb") as f:
        f.write(plain)
    print(f"Decrypted database written to {a.out} ({len(plain):,} bytes)")


if __name__ == "__main__":
    main()
