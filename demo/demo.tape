# agore-eval 演示录制脚本：展示 TTY 交互与动效——
# inspect → eval TUI（进度条动画）→ report TUI（section 切换 + 滚动）→ models refresh（spinner）。
# 录制：./dx demo（依赖 DEEPSEEK_API_KEY、vhs + ffmpeg + ttyd，见 demo/README.md）
Output "demo/demo.gif"

Set FontSize 13
Set Width 1150
Set Height 680
# 注意：vhs 0.12 + ffmpeg 9 下按名主题（{"name": ...}）会触发 fillborders 空颜色 bug，
# 因此这里用内联调色板（Tokyo Night 风格，与 Charm 官方观感接近）。
Set Theme { "background": "#16161e", "foreground": "#c0caf5", "black": "#15161e", "red": "#f7768e", "green": "#9ece6a", "yellow": "#e0af68", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#a9b1d6", "brightBlack": "#414868", "brightRed": "#f7768e", "brightGreen": "#9ece6a", "brightYellow": "#e0af68", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#c0caf5" }
Set WindowBar Colorful
Set Padding 20
Set Shell bash
Set TypingSpeed 18ms

# ── 第 1 幕 · 校验 tinyMMLU：100 个 case，数据与 lock 匹配 ──
Type "agore-eval inspect eval.yaml" Enter
Sleep 5s

# ── 第 2 幕 · 统一 TUI：主区居中进度，结果实时流入 Explorer ──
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

# ── 第 3 幕 · models refresh：spinner 动效 ──
Type "agore-eval models refresh" Enter
Sleep 5s
Sleep 1200ms
