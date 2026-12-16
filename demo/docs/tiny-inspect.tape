# Docs snapshot - tutorial 2 - validate tinyMMLU (real HF data + lock verification, no API key)
Output "tiny-inspect.gif"

Set FontSize 13
Set Width 920
Set Height 720
# Note: with vhs 0.12 + ffmpeg 9, named themes trigger the fillborders empty-color bug; this uses an inline palette (same as demo.tape).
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

Hide
Type "rm -rf /tmp/agore-eval-vhs-tiny && mkdir -p /tmp/agore-eval-vhs-tiny/home"
Enter
Type `export HOME=/tmp/agore-eval-vhs-tiny/home`
Enter
Type `export XDG_CACHE_HOME="$HOME/.cache"`
Enter
Type `export PS1='$ '`
Enter
Type "clear"
Enter
Show

Type "agore-eval inspect eval.yaml" Enter
Sleep 5s
