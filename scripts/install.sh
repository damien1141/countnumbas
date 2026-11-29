#!/usr/bin/env bash
# Install Countnumbas as a systemd user service.
#
#   ./scripts/install.sh              build, install, enable, start
#   ./scripts/install.sh --no-build   install an already-built ./countnumbas
#   ./scripts/install.sh --uninstall  stop and remove the unit (keeps your data)
#
# The data directory (~/.countnumbas) is never touched by this script — an
# upgrade or reinstall always leaves your books exactly where they were.

set -euo pipefail

BIN_NAME="countnumbas"
INSTALL_BIN="/usr/local/bin/${BIN_NAME}"
UNIT_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"
UNIT_PATH="${UNIT_DIR}/${BIN_NAME}.service"
DATA_DIR="${HOME}/.countnumbas"
BUILD=1
UNINSTALL=0

for arg in "$@"; do
  case "$arg" in
    --no-build) BUILD=0 ;;
    --uninstall) UNINSTALL=1 ;;
    -h|--help)
      sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "unknown option: $arg" >&2
      exit 2
      ;;
  esac
done

say() { printf '\033[1;36m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m warn\033[0m %s\n' "$*" >&2; }
die() { printf '\033[1;31merror\033[0m %s\n' "$*" >&2; exit 1; }

command -v systemctl >/dev/null 2>&1 || die "systemd is required (systemctl not found)"

# --- uninstall --------------------------------------------------------------
if [[ $UNINSTALL -eq 1 ]]; then
  say "stopping and disabling ${BIN_NAME}"
  systemctl --user disable --now "${BIN_NAME}" 2>/dev/null || true
  rm -f "$UNIT_PATH"
  systemctl --user daemon-reload
  if [[ -w "$(dirname "$INSTALL_BIN")" ]]; then
    rm -f "$INSTALL_BIN"
  else
    sudo rm -f "$INSTALL_BIN"
  fi
  say "removed. Your data is untouched at ${DATA_DIR}"
  exit 0
fi

# --- build ------------------------------------------------------------------
cd "$(dirname "$0")/.."

if [[ $BUILD -eq 1 ]]; then
  command -v bun >/dev/null 2>&1 || command -v npm >/dev/null 2>&1 \
    || die "need bun or npm to build the web UI"

  say "building the web UI"
  if command -v bun >/dev/null 2>&1; then
    (cd web && bun install --frozen-lockfile 2>/dev/null || bun install)
    (cd web && bun run build)
  else
    (cd web && npm install)
    (cd web && npm run build)
  fi

  say "embedding and compiling"
  rm -rf dist && mkdir -p dist && cp -r web/dist/* dist/
  go build -trimpath -ldflags "-s -w -X main.version=$(date +%Y.%m.%d)" -o "${BIN_NAME}" .

  say "tidying the source tree"
  rm -rf dist
  [[ -f "${BIN_NAME}" ]] || die "build produced no binary"
fi

[[ -f "./${BIN_NAME}" ]] || die "no ./${BIN_NAME} to install — run without --no-build"

# --- install binary ---------------------------------------------------------
say "installing to ${INSTALL_BIN}"
if [[ -w "$(dirname "$INSTALL_BIN")" ]]; then
  install -m 0755 "./${BIN_NAME}" "$INSTALL_BIN"
else
  sudo install -m 0755 "./${BIN_NAME}" "$INSTALL_BIN"
fi

# --- data dir ---------------------------------------------------------------
mkdir -p "$DATA_DIR"
say "data directory: ${DATA_DIR}"

# --- unit -------------------------------------------------------------------
say "writing ${UNIT_PATH}"
mkdir -p "$UNIT_DIR"
sed "s|%h|${HOME}|g" scripts/countnumbas.service \
  | sed "s|/usr/local/bin/${BIN_NAME}|${INSTALL_BIN}|" \
  > "$UNIT_PATH"

systemctl --user daemon-reload
systemctl --user enable --now "${BIN_NAME}"

# A user service started before login needs lingering enabled to survive a
# logout. This is the difference between "works until I log out" and "always on".
if command -v loginctl >/dev/null 2>&1; then
  if ! loginctl show-user "$(id -un)" -p Linger 2>/dev/null | grep -q 'Linger=yes'; then
    warn "enabling linger so the service survives logout (may prompt for sudo)"
    sudo loginctl enable-linger "$(id -un)" || warn "could not enable linger — the service will stop when you log out"
  fi
fi

sleep 1
if systemctl --user is-active --quiet "${BIN_NAME}"; then
  say "running → http://127.0.0.1:9002"
  say "logs    → journalctl --user -u ${BIN_NAME} -f"
else
  warn "service did not report active; check: journalctl --user -u ${BIN_NAME} -n 40"
fi

if [[ ! -f "${DATA_DIR}/auth/credentials.json" ]]; then
  echo
  say "First run: open http://127.0.0.1:9002 and set your password."
fi
