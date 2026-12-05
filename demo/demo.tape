# agore-eval demo recording script: shows TTY interaction and animation -
# inspect -> eval TUI (progress animation) -> report TUI (section switching + scrolling) -> models refresh (spinner).
# Record with: ./dx demo (needs DEEPSEEK_API_KEY, vhs + ffmpeg + ttyd; see demo/README.md)
Output "demo/demo.gif"

Set FontSize 13
Set Width 1150
Set Height 680
# Note: with vhs 0.12 + ffmpeg 9, named themes ({"name": ...}) trigger the fillborders empty-color bug,
# so this file uses an inline palette (Tokyo Night style, close to the official Charm look).
Set Theme { "background": "#16161e", "foreground": "#c0caf5", "black": "#15161e", "red": "#f7768e", "green": "#9ece6a", "yellow": "#e0af68", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#a9b1d6", "brightBlack": "#414868", "brightRed": "#f7768e", "brightGreen": "#9ece6a", "brightYellow": "#e0af68", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#c0caf5" }
Set WindowBar Colorful
Set Padding 20
Set Shell bash
Set TypingSpeed 18ms

# -- Scene 1 - validate tinyMMLU: 100 cases, data matches the lock --
Type "agore-eval inspect eval.yaml" Enter
Sleep 5s

# -- Scene 2 - unified TUI: centered progress, results streaming into Explorer --
Type "agore-eval eval eval.yaml --limit 3 --out runs" Enter
Sleep 12s
Type "2"
Sleep 1500ms
Type "/"
Sleep 2s
Escape
Sleep 800ms
Type "j"
Type "j"
Sleep 1s
Enter
Sleep 2500ms
Escape
Sleep 1s
Screenshot "website/public/docs/tui-explorer.png"
Type "1"
Sleep 1500ms
Type "q"
Sleep 2s

# -- Scene 3 - models refresh: spinner animation --
Type "agore-eval models refresh" Enter
Sleep 5s
Sleep 1200ms
