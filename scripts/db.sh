#!/usr/bin/env bash
# Checks and migrates the services' databases in one environment, by hand
# (make db-check, make migrate, and their -dev and -prod versions). Each
# service has its own database, named after it, on the environment's server:
#   local  DATABASE_URL           the docker-compose Postgres
#   dev    NEON_DEV_DATABASE_URL  the Neon dev project
#   prod   NEON_PROD_DATABASE_URL the Neon prod project
#
# Usage: db.sh check|migrate local|dev|prod SERVICE...
#
# migrate creates each database if it's missing, then applies each
# services/SERVICE/migrations/*.sql that isn't in schema_migrations yet, in
# name order, each in its own transaction. Needs psql.
set -euo pipefail
cd "$(dirname "$0")/.."

die() { echo "db: $*" >&2; exit 1; }

usage="usage: db.sh check|migrate local|dev|prod SERVICE..."
(($# >= 3)) || die "$usage"
cmd=$1 target=$2; shift 2
[[ $cmd == check || $cmd == migrate ]] || die "$usage"
for service; do
  [[ $service =~ ^[a-z][a-z0-9_]*$ && -d services/$service/migrations ]] ||
    die "no services/$service/migrations folder"
done
command -v psql >/dev/null || die "psql isn't installed (apt install postgresql-client)"

case $target in
  local) var=DATABASE_URL hint="is the local Postgres running? (make db-up)" suffix="" ;;
  dev) var=NEON_DEV_DATABASE_URL hint="check NEON_DEV_DATABASE_URL in .env" suffix=-dev ;;
  prod) var=NEON_PROD_DATABASE_URL hint="check NEON_PROD_DATABASE_URL in .env" suffix=-prod ;;
  *) die "$usage" ;;
esac
# The docker-compose Postgres needs no .env.
[[ $target != local ]] || : "${DATABASE_URL:=postgres://app:app@localhost:5432/consultancy?sslmode=disable}"
url=${!var:-}
url=${url%"${url##*[![:space:]]}"} # make keeps the space before a trailing comment
[[ -n $url ]] || die "$var is not set (see .env.example)"
# Never print the URL: it holds the password.
[[ $url =~ ^(postgres(ql)?://[^/?]+)/([^/?]+)(\?.*)?$ ]] ||
  die "$var must look like postgres://USER:PASSWORD@HOST/DATABASE?sslmode=..."
server=${BASH_REMATCH[1]} admin_db=${BASH_REMATCH[3]} params=${BASH_REMATCH[4]}
host=${server##*@}
if [[ $target == local ]]; then
  [[ $host =~ ^(localhost|127\.0\.0\.1)(:[0-9]+)?$ ]] ||
    die "DATABASE_URL points at $host, not this machine. Put a Neon URL in NEON_DEV_DATABASE_URL and use the -dev targets"
else
  if [[ $target == prod && $url == "${NEON_DEV_DATABASE_URL:-}" ]]; then
    die "NEON_PROD_DATABASE_URL and NEON_DEV_DATABASE_URL are the same database"
  fi
  server=${server/-pooler./.} # migrate over a direct connection, not the pooler
fi

# Neon wakes from idle in a few seconds.
export PGCONNECT_TIMEOUT=30
sql() { # sql DATABASE [psql args...]
  local db=$1; shift
  psql "$server/$db$params" -X -q -At -v ON_ERROR_STOP=1 "$@"
}

if [[ $target == prod && $cmd == migrate ]]; then
  read -rp "Migrate the PROD databases ($*) on ${host%%:*}? Type prod to go on: " answer || true
  [[ ${answer:-} == prod ]] || die "cancelled, nothing changed"
fi

version=$(sql "$admin_db" -c "SHOW server_version") || die "can't connect to $target Postgres: $hint"
echo "$target: connected to ${host%%:*}, Postgres $version"

behind=0
for service; do
  found=$(sql "$admin_db" -c "SELECT count(*) FROM pg_database WHERE datname = '$service'")
  if [[ $found == 0 && $cmd == check ]]; then
    echo "$target: $service: database doesn't exist yet"
    behind=1
    continue
  fi
  if [[ $cmd == migrate ]]; then
    if [[ $found == 0 ]]; then
      sql "$admin_db" -c "CREATE DATABASE \"$service\""
      echo "$target: $service: created database"
    fi
    sql "$service" -c "SET client_min_messages = warning; CREATE TABLE IF NOT EXISTS schema_migrations (
      name text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())"
  fi

  has_table=$(sql "$service" -c "SELECT to_regclass('schema_migrations') IS NOT NULL")
  applied=""
  [[ $has_table == f ]] || applied=$(sql "$service" -c "SELECT name FROM schema_migrations")
  for file in services/"$service"/migrations/*.sql; do
    name=$(basename "$file" .sql)
    [[ $name =~ ^[0-9]{4}_[a-z0-9_]+$ ]] || die "$file: name it NNNN_what_it_does.sql"
    if grep -qxF "$name" <<<"$applied"; then
      echo "$target: $service: applied  $name"
    elif [[ $cmd == check ]]; then
      echo "$target: $service: pending  $name"
      behind=1
    else
      # One transaction, so a failed migration leaves nothing behind.
      sql "$service" --single-transaction -f "$file" \
        -c "INSERT INTO schema_migrations (name) VALUES ('$name')" ||
        die "$service: $name failed; nothing from it was kept"
      echo "$target: $service: migrated $name"
    fi
  done
done
[[ $behind == 0 ]] || die "$target is behind: run make migrate$suffix"
