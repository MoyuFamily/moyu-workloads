set -eu
unset APP_SECRET TWO_FACTOR_ENCRYPTION_KEY
: "${UMAMI_DB_PASSWORD:?}"
if [ ! -s "$PGDATA/PG_VERSION" ]; then
  cp /moyu/artifact/init-db.sh /docker-entrypoint-initdb.d/10-umami.sh
  chmod 0644 /docker-entrypoint-initdb.d/10-umami.sh
  POSTGRES_PASSWORD=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
  export POSTGRES_PASSWORD
fi
exec docker-entrypoint.sh "$@"
