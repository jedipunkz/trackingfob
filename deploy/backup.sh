#!/bin/sh
# Daily PostgreSQL backup loop for the compose "backup" service (docs/design.md 7.3.3).
# Runs pg_dump -Fc every day at BACKUP_TIME (TZ, default 03:30 Asia/Tokyo),
# writes to /backups and keeps the newest BACKUP_KEEP files (default 14).
set -eu

: "${PGHOST:=postgres}"
: "${PGUSER:=trackingfob}"
: "${PGDATABASE:=trackingfob}"
: "${BACKUP_TIME:=03:30}"
: "${BACKUP_KEEP:=14}"
: "${PGPASSFILE_SOURCE:=/run/secrets/db_password}"

export PGHOST PGUSER PGDATABASE
PGPASSWORD="$(cat "$PGPASSFILE_SOURCE")"
export PGPASSWORD

backup_once() {
	ts="$(date +%Y%m%d-%H%M%S)"
	tmp="/backups/.trackingfob-${ts}.dump.tmp"
	out="/backups/trackingfob-${ts}.dump"
	echo "backup: start ${out}"
	if pg_dump -Fc -f "$tmp"; then
		mv "$tmp" "$out"
		echo "backup: done ${out} ($(wc -c < "$out") bytes)"
	else
		rm -f "$tmp"
		echo "backup: pg_dump failed" >&2
		return 1
	fi
	# Keep the newest BACKUP_KEEP dumps.
	ls -1t /backups/trackingfob-*.dump 2>/dev/null | tail -n +"$((BACKUP_KEEP + 1))" | while read -r old; do
		echo "backup: remove ${old}"
		rm -f "$old"
	done
}

seconds_until_next_run() {
	now="$(date +%s)"
	target="$(date -d "today ${BACKUP_TIME}" +%s)"
	if [ "$target" -le "$now" ]; then
		target="$(date -d "tomorrow ${BACKUP_TIME}" +%s)"
	fi
	echo $((target - now))
}

if [ "${1:-}" = "--once" ]; then
	backup_once
	exit $?
fi

while true; do
	wait_s="$(seconds_until_next_run)"
	echo "backup: next run in ${wait_s}s"
	sleep "$wait_s"
	backup_once || true
done
