#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_FILE="${1:-$ROOT/.env}"
EXAMPLE_FILE="$ROOT/.env.example"

if [[ ! -f "$ENV_FILE" ]]; then
  cp "$EXAMPLE_FILE" "$ENV_FILE"
  echo "Creado $ENV_FILE a partir de .env.example"
fi

if ! command -v openssl >/dev/null 2>&1; then
  echo "Se requiere openssl para generar los secretos." >&2
  exit 1
fi

get_value() {
  local key="$1"
  local line
  line="$(grep -E "^${key}=" "$ENV_FILE" | head -n 1 || true)"
  printf '%s' "${line#*=}"
}

set_value() {
  local key="$1"
  local value="$2"
  if grep -qE "^${key}=" "$ENV_FILE"; then
    sed -i "s|^${key}=.*|${key}=${value}|" "$ENV_FILE"
  else
    printf '%s=%s\n' "$key" "$value" >> "$ENV_FILE"
  fi
}

generate_base32_secret() {
  if command -v base32 >/dev/null 2>&1; then
    openssl rand 20 | base32 | tr -d '=\n'
  elif command -v python3 >/dev/null 2>&1; then
    python3 -c 'import base64, os; print(base64.b32encode(os.urandom(20)).decode().rstrip("="))'
  else
    echo "Se requiere base32 o python3 para generar el secreto TOTP." >&2
    exit 1
  fi
}

changed=0
if [[ -z "$(get_value ADMIN_PASSWORD)" ]]; then
  set_value ADMIN_PASSWORD "$(openssl rand -hex 24)"
  changed=1
fi
if [[ -z "$(get_value SESSION_SECRET)" ]]; then
  set_value SESSION_SECRET "$(openssl rand -hex 32)"
  changed=1
fi
if [[ -z "$(get_value ADMIN_TOTP_SECRET)" ]]; then
  set_value ADMIN_TOTP_SECRET "$(generate_base32_secret)"
  changed=1
fi

chmod 600 "$ENV_FILE" 2>/dev/null || true

issuer="$(get_value ADMIN_TOTP_ISSUER)"
account="$(get_value ADMIN_TOTP_ACCOUNT)"
issuer="${issuer:-Bisontontos}"
account="${account:-admin}"

secret="$(get_value ADMIN_TOTP_SECRET | tr -d '[:space:]-=' | tr '[:lower:]' '[:upper:]')"
if [[ ${#secret} -lt 32 ]]; then
  echo "ADMIN_TOTP_SECRET no parece base32 de al menos 160 bits." >&2
  exit 1
fi

echo "Archivo de entorno: $ENV_FILE"
if [[ "$changed" -eq 0 ]]; then
  echo "Los secretos ya estaban definidos; no se modificaron."
else
  echo "Secretos generados en $ENV_FILE."
fi
echo "Configura esta URI en tu aplicación TOTP:"
echo "otpauth://totp/${issuer}:${account}?secret=${secret}&issuer=${issuer}&algorithm=SHA1&digits=6&period=30"
