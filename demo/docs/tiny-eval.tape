# Docs snapshot - tutorial 2 - run 100 cases (real DeepSeek; needs DEEPSEEK_API_KEY, about $0.03-0.06)
# Low frame rate keeps the GIF small: the inline progress is mostly static, only the progress bar and result rows move.
Output "tiny-eval.gif"

Set FontSize 14
Set Width 860
Set Height 620
Set Framerate 2
# Note: with vhs 0.12 + ffmpeg 9, named themes trigger the fillborders empty-color bug; this uses an inline palette (same as demo.tape).
Set Theme { "background": "#16161e", "foreground": "#c0caf5", "black": "#15161e", "red": "#f7768e", "green": "#9ece6a", "yellow": "#e0af68", "blue": "#7aa2f7", "magenta": "#bb9af7", "cyan": "#7dcfff", "white": "#a9b1d6", "brightBlack": "#414868", "brightRed": "#f7768e", "brightGreen": "#9ece6a", "brightYellow": "#e0af68", "brightBlue": "#7aa2f7", "brightMagenta": "#bb9af7", "brightCyan": "#7dcfff", "brightWhite": "#c0caf5" }
Set WindowBar Colorful
Set Padding 20
Set Shell bash
Set TypingSpeed 18ms
Env COLORTERM "truecolor"
Env TERM "xterm-256color"
Env NO_COLOR ""
Env TERM_PROGRAM "Apple_Terminal"

Type "agore-eval eval eval.yaml" Enter
Sleep 300s
