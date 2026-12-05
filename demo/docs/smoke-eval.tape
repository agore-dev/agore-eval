# 文档快照 · 冒烟 · 3 题快速验证（真实 DeepSeek；需要 DEEPSEEK_API_KEY，成本约 $0.001）
Output "smoke-eval.gif"

Set FontSize 14
Set Width 860
Set Height 620
# 注意：vhs 0.12 + ffmpeg 9 下按名主题会触发 fillborders 空颜色 bug，用内联调色板（同 demo.tape）。
Set Theme { "background": "#16161e", "foreground": "#c0caf5", "black": "#15161e", "red": "#f7768e", "green": "#9ece6a", "yellow": "#e0af68", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#a9b1d6", "brightBlack": "#414868", "brightRed": "#f7768e", "brightGreen": "#9ece6a", "brightYellow": "#e0af68", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#c0caf5" }
Set WindowBar Colorful
Set Padding 20
Set Shell bash
Set TypingSpeed 18ms

Type "agore-eval eval eval.yaml --limit 3 --concurrency 1 --out runs" Enter
Sleep 25s
