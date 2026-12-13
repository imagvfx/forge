#!/usr/bin/env bash
# Prunes forge-YYYYMMDD-HHMMSS.db backups in BACKUP_DIR by age.
# Keeps every backup from the last 7 days, the first per day from the first
# of last month, the first per month from Jan 1 of last year, and the first
# per year before that.
# The newest backup is never deleted.
# With -n, prints what would be deleted without deleting it.
set -euo pipefail
dry=
if [ "${1:-}" = -n ]; then
	dry=1
fi
dir=${BACKUP_DIR:?BACKUP_DIR is not set}
week=$(date -d '7 days ago' +%Y%m%d-%H%M%S)
month=$(date -d "$(date +%Y-%m-01) -1 month" +%Y%m%d)
year=$(($(date +%Y) - 1))0101
shopt -s nullglob
files=("$dir"/forge-*.db)
if [ ${#files[@]} -eq 0 ]; then
	exit 0
fi
newest=${files[-1]}
declare -A seen
# Globs sort by name, so files come oldest first.
for f in "${files[@]}"; do
	stamp=$(basename "$f" .db)
	stamp=${stamp#forge-}
	if [[ ! $stamp =~ ^[0-9]{8}-[0-9]{6}$ ]]; then
		continue
	fi
	if [[ ! $stamp < $week ]]; then
		continue
	fi
	if [ "$f" = "$newest" ]; then
		continue
	fi
	# Keys differ in length, so periods never collide.
	day=${stamp:0:8}
	key=$day
	if [[ $day < $month ]]; then
		key=${day:0:6}
	fi
	if [[ $day < $year ]]; then
		key=${day:0:4}
	fi
	if [ -z "${seen[$key]:-}" ]; then
		seen[$key]=1
		continue
	fi
	echo "$f"
	if [ -z "$dry" ]; then
		rm -- "$f"
	fi
done
