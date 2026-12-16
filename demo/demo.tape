# agore-eval flagship README demo: the zero-key end-to-end loop
# init -> inspect -> eval --trials 3 -> report latest --format html.
# Uses the scripted mock model; no API key or network access required.
# Record with: ./dx demo (vhs + ffmpeg + ttyd; see demo/README.md)
Output "demo/demo.gif"

Set FontSize 13
Set Width 1150
Set Height 860
# Note: with vhs 0.12 + ffmpeg 9, named themes ({"name": ...}) trigger the fillborders empty-color bug,
# so this file uses an inline palette (Tokyo Night style, close to the official Charm look).
Set Theme { "background": "#16161e", "foreground": "#c0caf5", "black": "#15161e", "red": "#f7768e", "green": "#9ece6a", "yellow": "#e0af68", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#a9b1d6", "brightBlack": "#414868", "brightRed": "#f7768e", "brightGreen": "#9ece6a", "brightYellow": "#e0af68", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#c0caf5" }
Set WindowBar Colorful
Set Padding 20
Set Shell bash
Set TypingSpeed 18ms
Env COLORTERM "truecolor"
Env TERM "xterm-256color"
Env NO_COLOR ""
# Suppress Bubble Tea v2's DECRQM startup probe (VHS/xterm.js leaks the late
# reply `2026;0$y2027;0$y` into bash) while keeping truecolor output.
Env TERM_PROGRAM "Apple_Terminal"

# Hidden setup: clean workspace under /tmp, with HOME redirected there too so
# the recorded inspect output never leaks a /home/<user> cache path.
Hide
Type `export PATH="$PWD/bin:$PATH"`
Enter
Type "rm -rf /tmp/agore-eval-demo && mkdir -p /tmp/agore-eval-demo/home"
Enter
Type "cd /tmp/agore-eval-demo"
Enter
Type `export HOME=/tmp/agore-eval-demo/home`
Enter
Type `export XDG_CACHE_HOME="$HOME/.cache"`
Enter
Type `export PS1='$ '`
Enter
Type "clear"
Enter
Show

# -- Scene 1 - scaffold a single-file starter evaluation --
Type "agore-eval init" Enter
Sleep 2500ms

# -- Scene 2 - validate schemas, matrix, and model resolution --
Type "agore-eval inspect eval.yaml" Enter
Sleep 3500ms

# -- Scene 3 - run 3 trials of the mock agent with inline Charm v2 progress --
Type "agore-eval eval eval.yaml --trials 3" Enter
Sleep 5s

# -- Scene 4 - export the self-contained offline HTML report --
Type "agore-eval report latest --format html -o report.html && du -h report.html" Enter
Sleep 2500ms
