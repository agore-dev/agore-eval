#!/usr/bin/env bash
# Execute one agore-eval CLI command for the composite GitHub Action.
set -euo pipefail

log() { printf 'agore-eval-action: %s\n' "$*" >&2; }
die() { printf 'agore-eval-action: error: %s\n' "$*" >&2; exit 1; }

is_true() {
  case "$(printf '%s' "${1:-}" | tr '[:upper:]' '[:lower:]')" in
    1|true|yes|on) return 0 ;;
    *) return 1 ;;
  esac
}

bin="${AGORE_EVAL_BIN:-}"
[ -n "$bin" ] && [ -x "$bin" ] || die "agore-eval binary is missing or not executable"

command="${AGORE_EVAL_COMMAND:-eval}"
command="$(printf '%s' "$command" | tr '[:upper:]' '[:lower:]')"
evaluation="${AGORE_EVAL_EVALUATION:-eval.yaml}"
out="${AGORE_EVAL_OUT:-runs}"
run="${AGORE_EVAL_RUN:-latest}"
format="${AGORE_EVAL_FORMAT:-}"
output_path="${AGORE_EVAL_OUTPUT:-}"
policy="${AGORE_EVAL_POLICY:-.agore/gate.yaml}"
quiet="${AGORE_EVAL_QUIET:-true}"
summary="${AGORE_EVAL_SUMMARY:-true}"
github_token="${AGORE_EVAL_GITHUB_TOKEN:-}"
extra_string="${AGORE_EVAL_ARGS:-}"

if [ -n "$github_token" ]; then
  export GITHUB_TOKEN="$github_token"
fi

cmd=()
case "$command" in
  eval)
    cmd=("$bin" --no-color --out "$out" eval "$evaluation")
    if is_true "$quiet"; then
      cmd+=(--quiet)
    fi
    ;;
  inspect)
    cmd=("$bin" --no-color inspect "$evaluation")
    if [ -n "$format" ]; then cmd+=(--format "$format"); fi
    if [ -n "$output_path" ]; then cmd+=(--output "$output_path"); fi
    ;;
  report)
    cmd=("$bin" --no-color --out "$out" report "$run")
    if [ -n "$format" ]; then cmd+=(--format "$format"); fi
    if [ -n "$output_path" ]; then cmd+=(--output "$output_path"); fi
    ;;
  ci-gate|ci_gate|"ci gate")
    cmd=("$bin" --no-color ci gate --out "$out" --policy "$policy")
    if [ -n "$format" ]; then cmd+=(--format "$format"); fi
    ;;
  ci-comment|ci_comment|"ci comment")
    cmd=("$bin" --no-color ci comment --out "$out")
    if [ -n "$output_path" ]; then cmd+=(--output "$output_path"); fi
    ;;
  version)
    cmd=("$bin" --no-color version)
    ;;
  none|install)
    cmd=()
    ;;
  *)
    die "unsupported command '${command}' (use eval, inspect, report, ci-gate, ci-comment, version, or none)"
    ;;
esac

if [ -n "$extra_string" ] && [ "${#cmd[@]}" -gt 0 ]; then
  read -r -a extra_args <<< "$extra_string"
  cmd+=("${extra_args[@]}")
fi

status=0
if [ "${#cmd[@]}" -gt 0 ]; then
  log "running: ${cmd[*]}"
  if "${cmd[@]}"; then
    status=0
  else
    status=$?
  fi
fi

run_id=""
run_dir=""
if [ "$status" -eq 0 ]; then
  case "$command" in
    eval|report)
      ref="$run"
      if [ "$command" = "eval" ]; then ref="latest"; fi
      summary_file="$(mktemp)"
      if "$bin" --no-color --out "$out" report "$ref" --format json >"$summary_file" 2>/dev/null; then
        run_id="$(awk -F'"' '/^[[:space:]]*"id": "/ { print $4; exit }' "$summary_file")"
      fi
      rm -f "$summary_file"
      if [ -n "$run_id" ]; then
        if [ -d "${out}/${run_id}" ]; then
          run_dir="$(cd "${out}/${run_id}" && pwd)"
        else
          run_dir="${out}/${run_id}"
        fi
      fi
      ;;
  esac
fi

if is_true "$summary" && [ -n "$run_id" ] && [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  if "$bin" --no-color --out "$out" report "$run_id" --format md >> "$GITHUB_STEP_SUMMARY" 2>/dev/null; then
    log "appended report summary for ${run_id} to GITHUB_STEP_SUMMARY"
  fi
fi

if [ -n "${GITHUB_OUTPUT:-}" ]; then
  {
    printf 'run-id=%s\n' "$run_id"
    printf 'run-dir=%s\n' "$run_dir"
  } >> "$GITHUB_OUTPUT"
fi

exit "$status"
