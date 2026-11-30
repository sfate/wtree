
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
  local -a candidates
  [[ $CURRENT -eq 2 ]] || return 0
  if [[ "${words[CURRENT]}" == -* ]]; then
    candidates=(--help --list --delete --clean --clean-stale --root --version --shell-init)
  else
    candidates=("${(@f)$(command wtree --complete 2>/dev/null)}")
  fi
  (( ${#candidates} )) && compadd -- "${candidates[@]}"
  return 0
}
if (( $+functions[compdef] )); then
  compdef _wtree_complete wtree
fi
