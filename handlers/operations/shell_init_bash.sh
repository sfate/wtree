
function wtree() {
  case "$1" in
    --complete|--shell-init|-h|--help|--list|--delete|--clean|--clear|--clean-stale|--version|-v)
      command wtree "$@"
      ;;
    *)
      local output exit_code dir shell_code
      output=$(command wtree "$@")
      exit_code=$?
      dir=$(printf '%s' "$output" | head -1)
      shell_code=$(printf '%s' "$output" | tail -n +2)
      if [[ -n "$dir" ]]; then
        cd "$dir"
        [[ -n "$shell_code" ]] && eval "$shell_code"
      fi
      return $exit_code
      ;;
  esac
}

_wtree_complete() {
  local current candidate
  COMPREPLY=()
  [[ $COMP_CWORD -eq 1 ]] || return 0
  current=${COMP_WORDS[COMP_CWORD]}
  if [[ "$current" == -* ]]; then
    while IFS= read -r candidate; do
      [[ "$candidate" == "$current"* ]] && COMPREPLY+=("$candidate")
    done <<'WTREE_OPTIONS'
--help
--list
--delete
--clean
--clean-stale
--root
--version
--shell-init
WTREE_OPTIONS
  else
    while IFS= read -r candidate; do
      [[ -n "$candidate" && "$candidate" == "$current"* ]] && COMPREPLY+=("$candidate")
    done < <(command wtree --complete 2>/dev/null)
  fi
  return 0
}
complete -F _wtree_complete wtree
