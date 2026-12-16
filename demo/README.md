# Demo

`demo/demo.gif` 是 README 顶部的终端演示，由 [vhs](https://github.com/charmbracelet/vhs) 按本目录的 `demo.tape` 录制。

演示使用 `init` 生成的离线 mock 示例，全程零 API Key、零网络，展示新的端到端闭环：

1. `agore-eval init` 生成单文件 `eval.yaml`
2. `agore-eval inspect eval.yaml` 输出 Charm v2 属性面板、Matrix 树与校验表
3. `agore-eval eval eval.yaml --trials 3` 以行内 Charm v2 进度跑 3 次试验
4. `agore-eval report latest --format html -o report.html` 导出自包含离线 HTML 报告

tape 的 `Hide` 区段会自行清空并创建 `/tmp/agore-eval-demo` 工作区，并把 `HOME` / `XDG_CACHE_HOME` 指到该临时目录、设置 `PS1='$ '` 后清屏，因此画面只出现用户命令，也不会泄漏本机 `/home/...` 路径。

## 重新录制

```bash
./dx demo
```

录制不需要 `DEEPSEEK_API_KEY`，也不会真实调用模型。录制后会自动同步一份到 `docs/public/demo.gif`（文档站首页引用）；两处图片随本次提交一同进入 git。

## 依赖

- **vhs**：已在 `mise.toml` 声明（`vhs = "0.12"`）；`./dx demo` 优先使用 PATH 上可用的 `vhs` / `ttyd`，否则经 `mise x ttyd github:charmbracelet/vhs@0.12.1 -- ...` 运行。
- **ffmpeg**：vhs 的运行时依赖；缺失时 `./dx demo` 会提示安装（`brew install ffmpeg` 或加入 `mise.toml [tools]`）。
- **Chrome**：`vhs` 通过 `CHROME_PATH` 查找浏览器；未设置时 `./dx demo` 自动探测 `google-chrome-stable` / `google-chrome` / `chromium`。

## 已知的 vhs 0.12 + ffmpeg 9 适配

- `Set WindowBar` 的合法值为 `Colorful / ColorfulRight / Rings / RingsRight`（旧版的 `Rounded` 已失效）。
- 按名主题（`Set Theme { "name": ... }`）会触发 ffmpeg 9 的 `fillborders` 空颜色错误，tape 使用内联调色板绕过。
- `Output` 与含 `"` 的 Type 字符串需注意引号规则：带 `$` 或双引号的 shell 命令用反引号包裹（例如 ``Type `export PS1='$ '` ``）；命令内避免多余双引号（用 `$RUN` 而非 `"$RUN"`）。
- tape 必须显式设置 `Env COLORTERM "truecolor"`、`Env TERM "xterm-256color"`、`Env NO_COLOR ""`，否则 Charm v2 组件会降级为单色。
