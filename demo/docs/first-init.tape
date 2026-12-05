# 文档快照 · 教程 1 · agore-eval init（零 Key）
# 录制：./dx docs-snapshots（在 cmd_snapshots 准备的空目录中执行）
Output "first-init.gif"

Set FontSize 14
Set Width 760
Set Height 280
# 注意：vhs 0.12 + ffmpeg 9 下按名主题会触发 fillborders 空颜色 bug，用内联调色板（同 demo.tape）。
Set Theme { "background": "#16161e", "foreground": "#c0caf5", "black": "#15161e", "red": "#f7768e", "green": "#9ece6a", "yellow": "#e0af68", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#a9b1d6", "brightBlack": "#414868", "brightRed": "#f7768e", "brightGreen": "#9ece6a", "brightYellow": "#e0af68", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#c0caf5" }
Set WindowBar Colorful
Set Padding 20
Set Shell bash
Set TypingSpeed 18ms

Type "agore-eval init" Enter
Sleep 2500ms
