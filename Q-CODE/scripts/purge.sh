#!/usr/bin/env bash
set -Eeuo pipefail

# Q-CODE cleanup helper. It never stops Ollama or touches unrelated Ollama data.
REMOVE_MODELS=0
REMOVE_CONFIG=0
REMOVE_CACHE=0
DRY_RUN=0
SELECTED=0

usage() {
  cat <<'EOF'
Usage: ./scripts/purge.sh [options]

Options:
  --models    Remove every model currently listed by Ollama.
  --config    Remove Q-CODE configuration (~/.config/qcode).
  --cache     Remove Q-CODE cache directories, if present.
  --all       Select all of the above (requires typing PURGE).
  --dry-run   Show what would be removed without deleting anything.
  -h, --help  Show this help.

With no options, an interactive menu is displayed.
Ollama itself is never stopped, and its daemon/cache directories are not deleted.
EOF
}

while (($#)); do
  case "$1" in
    --models) REMOVE_MODELS=1; SELECTED=1 ;;
    --config) REMOVE_CONFIG=1; SELECTED=1 ;;
    --cache) REMOVE_CACHE=1; SELECTED=1 ;;
    --all) REMOVE_MODELS=1; REMOVE_CONFIG=1; REMOVE_CACHE=1; SELECTED=1 ;;
    --dry-run) DRY_RUN=1 ;;
    -h|--help) usage; exit 0 ;;
    *) printf 'Unknown option: %s\n' "$1" >&2; usage >&2; exit 2 ;;
  esac
  shift
done

if (( ! SELECTED )); then
  printf '\nQ-CODE cleanup\n'
  printf '  1) Remove all Ollama models\n'
  printf '  2) Remove Q-CODE configuration\n'
  printf '  3) Remove Q-CODE cache\n'
  printf '  4) Remove all of the above\n'
  printf '  0) Cancel\n'
  read -r -p 'Choose an option [0-4]: ' choice
  case "$choice" in
    1) REMOVE_MODELS=1 ;;
    2) REMOVE_CONFIG=1 ;;
    3) REMOVE_CACHE=1 ;;
    4) REMOVE_MODELS=1; REMOVE_CONFIG=1; REMOVE_CACHE=1 ;;
    *) printf 'Nothing changed.\n'; exit 0 ;;
  esac
fi

if (( REMOVE_MODELS )); then
  if ! command -v ollama >/dev/null 2>&1; then
    printf 'Ollama CLI not found; model removal will be skipped.\n' >&2
    REMOVE_MODELS=0
  fi
fi

if (( REMOVE_MODELS )); then
  mapfile_compat() {
    if command -v mapfile >/dev/null 2>&1; then
      mapfile -t MODELS < <(ollama list 2>/dev/null | awk 'NR > 1 && NF { print $1 }')
    else
      MODELS=()
      while IFS= read -r model; do MODELS+=("$model"); done < <(ollama list 2>/dev/null | awk 'NR > 1 && NF { print $1 }')
    fi
  }
  MODELS=()
  mapfile_compat
  printf '\nOllama models found: %s\n' "${#MODELS[@]}"
  for model in "${MODELS[@]}"; do printf '  - %s\n' "$model"; done
fi

CONFIG_DIR="${HOME}/.config/qcode"
CACHE_DIRS=("${HOME}/.cache/qcode" "${HOME}/Library/Caches/qcode")

printf '\nSelected cleanup:\n'
(( REMOVE_MODELS )) && printf '  - All installed Ollama models\n'
(( REMOVE_CONFIG )) && printf '  - %s\n' "$CONFIG_DIR"
if (( REMOVE_CACHE )); then
  for path in "${CACHE_DIRS[@]}"; do printf '  - %s\n' "$path"; done
fi
printf '\nThis does not stop Ollama or delete its shared cache, other app data, workspaces, or logs.\n'

if (( DRY_RUN )); then
  printf 'Dry run: no files or models were removed.\n'
  exit 0
fi

if [[ ! -t 0 ]]; then
  printf 'Refusing to delete without an interactive confirmation. Run from a terminal.\n' >&2
  exit 1
fi

if (( REMOVE_MODELS && REMOVE_CONFIG && REMOVE_CACHE )); then
  read -r -p "Type PURGE to confirm complete Q-CODE cleanup: " confirmation
  [[ "$confirmation" == "PURGE" ]] || { printf 'Cancelled.\n'; exit 0; }
else
  read -r -p "Type yes to confirm this cleanup: " confirmation
  [[ "$confirmation" == "yes" ]] || { printf 'Cancelled.\n'; exit 0; }
fi

if (( REMOVE_MODELS )); then
  for model in "${MODELS[@]}"; do
    printf 'Removing Ollama model: %s\n' "$model"
    ollama rm "$model"
  done
fi

if (( REMOVE_CONFIG )); then
  if [[ -d "$CONFIG_DIR" ]]; then
    rm -rf -- "$CONFIG_DIR"
    printf 'Removed Q-CODE configuration.\n'
  else
    printf 'No Q-CODE configuration directory found.\n'
  fi
fi

if (( REMOVE_CACHE )); then
  for path in "${CACHE_DIRS[@]}"; do
    if [[ -d "$path" ]]; then
      rm -rf -- "$path"
      printf 'Removed cache: %s\n' "$path"
    fi
  done
fi

printf '\nCleanup completed.\n'
