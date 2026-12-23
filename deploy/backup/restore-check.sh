#!/bin/sh
# Practises the restore: the newest backup goes into a new, empty database,
# the application checks it with its own keys, and the result is kept in the
# real system (Admin > Evidence). The practice database is dropped afterwards.
#
#   BACKUP_DIR=/backups         where backup.sh writes
#   PRACTICE_URL=postgres://... administrator of a PostgreSQL server that is not
#                               the real one, connected to its database "postgres"
#   RECORD_URL=postgres://...   the real database (optional; the usual account)
#   CALLBACK_SECRET, CM_DATA_KEY  as in the real system
#   CM=/cm                      the program of the application
#   TMPDIR=/tmp                 room for the files of the backup, when they are
#                               kept in a folder; removed again at the end
set -eu
umask 077
: "${BACKUP_DIR:?}" "${PRACTICE_URL:?}" "${CALLBACK_SECRET:?}"
last=$(find "$BACKUP_DIR" -mindepth 1 -maxdepth 1 -type d -name '20*Z' | sort | tail -1)
[ -n "$last" ] || { echo "no backup in $BACKUP_DIR" >&2; exit 1; }
echo "backup: $last" >&2
(cd "$last" && sha256sum -c SHA256SUMS >&2)
db="cm_practice_$(date -u +%Y%m%d%H%M%S)"
base=${PRACTICE_URL%%\?*}; query=${PRACTICE_URL#"$base"}
url="${base%/*}/$db$query"
psql "$PRACTICE_URL" -qv ON_ERROR_STOP=1 -c "CREATE DATABASE $db"
files=
trap 'psql "$PRACTICE_URL" -qc "DROP DATABASE IF EXISTS $db WITH (FORCE)"; [ -z "$files" ] || rm -rf "$files"' EXIT
# the role the application works as belongs to the server, not to the database
psql "$PRACTICE_URL" -qv ON_ERROR_STOP=1 -c "DO \$\$ BEGIN IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='cm_app') THEN CREATE ROLE cm_app NOLOGIN; END IF; END \$\$"
pg_restore --no-owner --exit-on-error --dbname="$url" "$last/database.dump"
if [ -f "$last/files.tar" ]; then
  files=$(mktemp -d)
  tar -C "$files" -xf "$last/files.tar"
  export CM_FILES_DIR="$files"
fi
DATABASE_URL="$url" "${CM:-/cm}" check-restore
