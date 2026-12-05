# Demo

`demo/demo.gif` 是 README 顶部的终端演示，由 [vhs](https://github.com/charmbracelet/vhs) 按本目录的 `demo.tape` 录制。

演示使用 tinyMMLU 默认示例：`validate` 展开 100 个 case → `eval --limit 3` 在交互式 TUI 中跑前 3 题（进度条随结果动画推进）→ `report` 打开交互式查看器（方向键切换 section、滚动）→ `models refresh` 展示 spinner。完整 100 题约 1 分钟、$0.03 off-peak；GIF 为了时长只录 3 题，成本约 $0.001。

录制在临时目录中进行，`dx demo` 注入 `PATH`、把 tinyMMLU 示例复制到临时目录，并把结果复制回仓库；画面只包含用户命令。

## 重新录制

```bash
read -rs "DEEPSEEK_API_KEY?DeepSeek API key: "; export DEEPSEEK_API_KEY
./dx demo
```

录制会真实调用 DeepSeek，需要网络和可用余额；3 题 smoke 的成本低于一美分。录制后会自动同步一份到 `website/public/demo.gif`（文档站首页引用）；两处图片随本次提交一同进入 git。

## 依赖

- **vhs**：已在 `mise.toml` 声明（`vhs = "0.12"`），`./dx demo` 缺失时经 mise 自动安装。
- **ffmpeg 与 ttyd**：vhs 的运行时依赖，需自行安装：
  - `brew install ffmpeg ttyd`，或
  - 在 `mise.toml [tools]` 追加 `ffmpeg` 与 `ttyd`（两者均已在 mise 注册表注册）。

## 已知的 vhs 0.12 + ffmpeg 9 适配

- `Set WindowBar` 的合法值为 `Colorful / ColorfulRight / Rings / RingsRight`（旧版的 `Rounded` 已失效）。
- 按名主题（`Set Theme { "name": ... }`）会触发 ffmpeg 9 的 `fillborders` 空颜色错误，tape 使用内联调色板绕过。
- `Output` 与含 `"` 的 Type 字符串需注意引号规则：路径用引号包裹；命令内避免双引号（用 `$RUN` 而非 `"$RUN"`）。
- 不再在 tape 中执行 `export`/`cd` 等准备命令：`dx demo` 在临时目录里启动 vhs，因此画面只保留用户命令。
