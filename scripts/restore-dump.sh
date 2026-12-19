#!/usr/bin/env bash
# Restaura un dump público de Bisontontos (dump.sql + figuras/) en una base
# SQLite nueva. Uso: ./scripts/restore-dump.sh <directorio-dump> [db-destino]
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Uso: $0 <directorio-dump> [db-destino]" >&2
  exit 1
fi

src="$1"
dest="${2:-./data/bisontontos.db}"
sql_file="$src/dump.sql"

if [ ! -f "$sql_file" ]; then
  echo "No se encontró $sql_file" >&2
  exit 1
fi
if ! command -v sqlite3 >/dev/null 2>&1; then
  echo "Se requiere el comando sqlite3" >&2
  exit 1
fi
if [ -e "$dest" ]; then
  echo "El destino $dest ya existe; usa una ruta nueva." >&2
  exit 1
fi

mkdir -p "$(dirname "$dest")"
sqlite3 "$dest" < "$sql_file"

if [ -d "$src/figuras" ]; then
  fig_dest="$(dirname "$dest")/figuras"
  mkdir -p "$fig_dest"
  cp -a "$src/figuras/." "$fig_dest/"
fi

echo "Dump restaurado en $dest"
