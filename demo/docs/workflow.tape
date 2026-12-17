# demo/docs/workflow.tape — the full zero-key workflow end to end:
# init → inspect → eval → report (mock model, no API key).
#
# This is the MASTER tape. demo/docs/split.py cuts it into one recording per
# command (workflow-init, workflow-inspect, …) at the `# @segment <name>`
# markers; each generated tape re-runs the previous commands hidden, so every
# clip starts at a clean `$ ` prompt with the workspace in the right state.
# The first-eval tutorial embeds the per-command clips. The tape is
# self-contained: the hidden section builds a deterministic /tmp workspace,
# so it renders from the repository root with no external directory
# preparation (unlike the tiny-*/smoke-* tapes, which need the tinyMMLU
# example copied in by ./dx docs-snapshots).
#
# Render all segments from the repository root:
#
#   ./dx build   # produces bin/agore-eval
#   python3 demo/docs/split.py demo/docs/workflow.tape \
#       --out docs/public/docs/terminal/workflow --render
#
# (./dx docs-snapshots does exactly this, plus the tiny-*/smoke-* tapes.)
# Rendering the master by hand (vhs demo/docs/workflow.tape) produces
# workflow-full.gif — the whole flow in one take.
#
# Note: with vhs 0.12 + ffmpeg 9, named themes trigger the fillborders
# empty-color bug; this uses an inline palette (same as demo.tape).

Output "docs/public/docs/terminal/workflow-full.gif"

Set FontSize 14
Set Width 860
Set Height 940
Set Theme { "background": "#16161e", "foreground": "#c0caf5", "black": "#15161e", "red": "#f7768e", "green": "#9ece6a", "yellow": "#e0af68", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#a9b1d6", "brightBlack": "#414868", "brightRed": "#f7768e", "brightGreen": "#9ece6a", "brightYellow": "#e0af68", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#c0caf5" }
Set WindowBar Colorful
Set Padding 20
Set Shell bash
Set TypingSpeed 18ms
Env COLORTERM "truecolor"
Env TERM "xterm-256color"
Env NO_COLOR ""
# Bubble Tea v2 sends DECRQM probes for modes 2026/2027 unless it recognizes the
# terminal; VHS/xterm.js replies late and leaks `2026;0$y2027;0$y` into bash after
# inline progress exits. TERM_PROGRAM=Apple_Terminal suppresses that probe while
# COLORTERM=truecolor keeps full Charm v2 color.
Env TERM_PROGRAM "Apple_Terminal"

# --- Hidden setup -----------------------------------------------------------
# Deterministic temp workspace, wiped first so re-renders start clean.
# `init` is a visible segment here, so setup stops at an empty directory.
# HOME is redirected into the temp workspace so inspect never prints a
# `/home/<user>` cache path in the recording.

Hide
Type `export PATH="$PWD/bin:$PATH"`
Enter
Type "rm -rf /tmp/agore-eval-vhs-workflow && mkdir -p /tmp/agore-eval-vhs-workflow/home"
Enter
Type "cd /tmp/agore-eval-vhs-workflow"
Enter
Type `export HOME=/tmp/agore-eval-vhs-workflow/home`
Enter
Type `export XDG_CACHE_HOME="$HOME/.cache"`
Enter
Type `export PS1='$ '`
Enter
Type "clear"
Enter
Show

# --- The workflow -------------------------------------------------------------
# One `# @segment <name>` marker per command; split.py cuts here. Segments pin
# their own `# @height` so each clip's window fits its actual output instead of
# the master's full-flow frame.

# @segment init
# @height 300
Type "agore-eval init" Enter
Sleep 2s

# @segment inspect
# @height 810
Type "agore-eval inspect eval.yaml" Enter
Sleep 3s

# @segment eval
# @height 340
Type "agore-eval eval eval.yaml" Enter
# Inline Charm v2 progress finishes on its own and prints the static summary.
Sleep 3s

# @segment report
# @height 640
Type "agore-eval report latest" Enter
Sleep 2s
Type "clear" Enter
Sleep 300ms
Type "agore-eval report latest --format html -o report.html" Enter
Sleep 1500ms
