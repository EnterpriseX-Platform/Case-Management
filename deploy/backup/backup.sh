#!/bin/sh
# Writes one backup: the database, the files kept in a folder, and checksums.
#
#   BACKUP_URL=postgres://...   account that may read every row: a superuser or
#                               one with BYPASSRLS. The application's own
#                               account cannot make a whole backup, because the
#                               database shows it one organisation at a time.
#   BACKUP_DIR=/backups         where to write
#   CM_FILES_DIR=/data/files    only when files are kept in a folder
#   KEEP_DAYS=30                older backups are removed afterwards; 0 = never
#
# Files in an S3 bucket are not in here: turn on versioning and replication of
# the bucket. The keys (CALLBACK_SECRET, CM_DATA_KEY) are not in here either:
# keep them at another place, for without them the backup cannot be read.
set -eu
: "${BACKUP_URL:?}" "${BACKUP_DIR:?}"
umask 077
at=$(date -u +%Y%m%dT%H%M%SZ)
tmp="$BACKUP_DIR/.$at.part"
mkdir -p "$tmp"
trap 'rm -rf "$tmp"' EXIT
pg_dump --format=custom --no-owner --file="$tmp/database.dump" "$BACKUP_URL"
# files after the database: every file the database knows of is then there
# (1 from tar: something was added while it read; that belongs to the next backup)
[ -z "${CM_FILES_DIR:-}" ] || tar -C "$CM_FILES_DIR" -cf "$tmp/files.tar" . || [ $? -eq 1 ]
(cd "$tmp" && sha256sum ./*.dump ./*.tar 2>/dev/null >SHA256SUMS || [ -s SHA256SUMS ])
mv "$tmp" "$BACKUP_DIR/$at"
trap - EXIT
echo "$BACKUP_DIR/$at"
if [ "${KEEP_DAYS:-30}" -gt 0 ]; then
  find "$BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -name '20*Z' -mtime "+${KEEP_DAYS:-30}" -exec rm -rf {} +
fi
