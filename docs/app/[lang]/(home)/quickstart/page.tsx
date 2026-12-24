import Link from 'next/link';
import {
  ArrowUpRight,
  BookOpen,
  RotateCcw,
  Scale,
} from 'lucide-react';
import { AgoreCodeWindow } from '@/components/agore/agore-code-window';
import { SiteFooter } from '@/components/agore/agore-site-footer';
import { highlightCode } from '@/lib/highlight-code';
import { Walkthrough, type WalkthroughTab } from './walkthrough';
import type { Metadata } from 'next';

const INSTALL_HOMEBREW = `brew install --cask agore-dev/tap/agore-eval
agore-eval version`;

const INSTALL_ARCHIVE = `# 从 GitHub Releases 下载对应系统与架构的压缩包
# https://github.com/agore-dev/agore-eval/releases
# 解压后把 agore-eval 放进 PATH，然后验证：
agore-eval version`;

const GATE_YAML = `# .agore/gate.yaml
version: 1
check:
  name: agore-eval / gate
rules:
  - metric: errors
    op: "=="
    value: 0
    level: error
  - metric: pass_rate
    op: ">="
    value: 0.9
    level: error`;

const EVAL_YML = `# .github/workflows/eval.yml
name: agore-eval

on: pull_request

permissions:
  contents: read

jobs:
  eval:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - id: eval
        uses: agore-dev/agore-eval@main
        with:
          version: v0.1.0
          evaluation: eval.yaml
          out: eval-out
        env:
          OPENAI_API_KEY: \${{ secrets.OPENAI_API_KEY }}

      - uses: actions/upload-artifact@v4
        if: always()
        with:
          name: agore-eval-report
          path: eval-out/
          retention-days: 7`;

const EVAL_REPORT_YML = `# .github/workflows/eval-report.yml
name: agore-eval report

on:
  workflow_run:
    workflows:
      - agore-eval
    types:
      - completed

permissions:
  contents: read
  checks: write
  pull-requests: write

jobs:
  report:
    if: github.event.workflow_run.event == 'pull_request'
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          ref: \${{ github.event.repository.default_branch }}

      - uses: actions/download-artifact@v4
        with:
          name: agore-eval-report
          run-id: \${{ github.event.workflow_run.id }}
          github-token: \${{ secrets.GITHUB_TOKEN }}
          path: eval-out

      - name: Gate
        uses: agore-dev/agore-eval@main
        with:
          version: v0.1.0
          command: ci-gate
          out: eval-out
          policy: .agore/gate.yaml
          github-token: \${{ secrets.GITHUB_TOKEN }}

      - name: Comment
        if: always()
        uses: agore-dev/agore-eval@main
        with:
          version: v0.1.0
          command: ci-comment
          out: eval-out
          github-token: \${{ secrets.GITHUB_TOKEN }}`;

export async function generateMetadata(props: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await props.params;
  return {
    title: 'Quickstart',
    description:
      lang === 'zh'
        ? '一分钟离线拿到首份报告，三步接进 PR 防回归。'
        : 'Get your first offline report in a minute, then guard PRs in three steps.',
    alternates: {
      canonical: `/${lang}/quickstart`,
      languages: { en: '/en/quickstart', zh: '/zh/quickstart', 'x-default': '/en/quickstart' },
    },
  };
}

export default async function QuickstartPage({ params }: PageProps<'/[lang]'>) {
  const { lang } = await params;
  const isZh = lang === 'zh';
  const href = (path: string) => `/${lang}${path}`;

  const installTabs = await Promise.all(
    [
      { id: 'install-homebrew', label: isZh ? 'Homebrew（推荐）' : 'Homebrew (recommended)', code: INSTALL_HOMEBREW, lang: 'bash' as const },
      { id: 'install-archive', label: isZh ? '预编译归档' : 'Prebuilt archive', code: INSTALL_ARCHIVE, lang: 'bash' as const },
    ].map(async (tab) => ({ ...tab, body: await highlightCode(tab.code, tab.lang) })),
  );

  const localCode = 'mkdir first-eval && cd first-eval\nagore-eval init\nagore-eval inspect eval.yaml\nagore-eval eval eval.yaml\nagore-eval report latest';
  const datasetCode = 'agore-eval inspect eval.yaml\nagore-eval eval eval.yaml --limit 3 --concurrency 1\nagore-eval report latest\nagore-eval eval eval.yaml';

  const walkthroughTabs: WalkthroughTab[] = [
    {
      id: 'local',
      label: isZh ? '零密钥本地试跑' : 'Zero-key local run',
      windowTitle: 'zsh',
      ariaLabel: isZh ? '零密钥本地试跑命令' : 'Zero-key local run commands',
      steps: [
        {
          title: isZh ? '初始化配置' : 'Scaffold the config',
          command: 'agore-eval init',
          body: isZh
            ? '在空目录生成一套可直接执行的最小配置（eval.yaml），内置 mock 模型，不需要任何 API Key。'
            : 'Scaffold a runnable minimal eval.yaml in an empty directory with a built-in mock model—no API key required.',
        },
        {
          title: isZh ? '只读校验' : 'Validate read-only',
          command: 'agore-eval inspect eval.yaml',
          body: isZh
            ? '只读校验配置与模型解析，确认用例与组合数符合预期，不真正启动 Agent。'
            : 'Validate the config and model resolution read-only; no agent starts.',
        },
        {
          title: isZh ? '运行评测' : 'Run the evaluation',
          command: 'agore-eval eval eval.yaml',
          body: isZh
            ? '跑通离线评测，进度与汇总直接打印在终端。'
            : 'Run the offline evaluation; progress and summary print in the terminal.',
        },
        {
          title: isZh ? '回看报告' : 'Read the report',
          command: 'agore-eval report latest',
          body: isZh
            ? '拿到第一份 Markdown 对比报告，也可以导出 HTML 在浏览器打开。'
            : 'Print the first Markdown report, or export HTML for the browser.',
        },
      ],
      windows: [{ id: 'local', label: 'zsh', code: localCode, body: await highlightCode(localCode, 'bash') }],
    },
    {
      id: 'dataset',
      label: isZh ? '跑真实数据集' : 'Real dataset',
      windowTitle: 'zsh',
      ariaLabel: isZh ? 'tinyMMLU 冒烟与全量命令' : 'tinyMMLU smoke and full-run commands',
      steps: [
        {
          title: isZh ? '准备 tinyMMLU 示例' : 'Fetch the tinyMMLU example',
          body: isZh
            ? '从仓库 examples/tiny-mmlu 获取 eval.yaml、benchmark.yaml、Agent 与 Model 定义，附 Benchmark 锁文件。'
            : 'Copy the tinyMMLU example from the repo: eval.yaml, benchmark.yaml, agent and model definitions, plus the benchmark lockfile.',
        },
        {
          title: isZh ? '校验数据与锁文件' : 'Verify data and lockfile',
          command: 'agore-eval inspect eval.yaml',
          body: isZh
            ? '拉取数据集并核对锁文件哈希，这一步不调用模型。'
            : 'Fetch the dataset and verify lockfile hashes without calling the model.',
        },
        {
          title: isZh ? '3 道题低成本冒烟' : 'Three-case smoke run',
          command: 'agore-eval eval eval.yaml --limit 3 --concurrency 1',
          body: isZh
            ? '先花几分钱冒烟 3 题，验证模型连接、数据映射与判分口径；只看一条标准：0 个 error。'
            : 'Smoke-test 3 cases for cents to verify connectivity, data mapping, and grading; the bar is zero errors.',
        },
        {
          title: isZh ? '全量 100 题' : 'Full 100-question run',
          command: 'agore-eval eval eval.yaml',
          body: isZh
            ? '确认无误后去掉限制，跑完整 100 题并导出报告。'
            : 'Drop the limit and run the full 100-question set, then export the report.',
        },
      ],
      windows: [{ id: 'dataset', label: 'zsh', code: datasetCode, body: await highlightCode(datasetCode, 'bash') }],
    },
    {
      id: 'ci',
      label: isZh ? '接入 CI 门禁' : 'CI gate',
      windowTitle: isZh ? '门禁策略与工作流' : 'Gate policy and workflows',
      ariaLabel: isZh ? 'GitHub Actions 门禁策略与工作流' : 'GitHub Actions gate policy and workflows',
      steps: [
        {
          title: isZh ? '写好门禁策略（.agore/gate.yaml）' : 'Write the gate policy (.agore/gate.yaml)',
          body: isZh
            ? '在仓库根目录声明通过率、报错数等阈值：error 阻塞合并，warning 仅作提示。'
            : 'Declare pass-rate and error-count thresholds at the repo root: error blocks merges, warning only nags.',
        },
        {
          title: isZh ? '添加评测工作流（eval.yml）' : 'Add the eval workflow (eval.yml)',
          body: isZh
            ? '在 PR 触发时只赋予 contents: read 权限跑评测，并将运行产物上传为 Artifact。'
            : 'On pull_request, run the evaluation with contents: read only and upload the run directory as an artifact.',
        },
        {
          title: isZh ? '添加安全门禁与评论工作流（eval-report.yml）' : 'Add the gate & comment workflow (eval-report.yml)',
          body: isZh
            ? '通过 workflow_run 读取主干上的 .agore/gate.yaml，防止 fork PR 篡改阈值，自动判定门禁并更新 PR 汇总评论。'
            : 'Trigger on workflow_run, read .agore/gate.yaml from the default branch so fork PRs cannot tamper with thresholds, evaluate the gate, and update the aggregated PR comment.',
        },
        {
          title: isZh ? '本地先跑一遍门禁验证' : 'Rehearse the gate locally',
          body: isZh
            ? '推送前可用 agore-eval ci gate 本地预演阈值规则，确认退出码符合预期。'
            : 'Before pushing, rehearse the thresholds locally with agore-eval ci gate and confirm the exit code.',
        },
      ],
      windows: await Promise.all(
        [
          { id: 'gate', label: '.agore/gate.yaml', code: GATE_YAML, lang: 'yaml' as const },
          { id: 'eval-yml', label: '.github/workflows/eval.yml', code: EVAL_YML, lang: 'yaml' as const },
          { id: 'eval-report-yml', label: '.github/workflows/eval-report.yml', code: EVAL_REPORT_YML, lang: 'yaml' as const },
        ].map(async (tab) => ({ ...tab, body: await highlightCode(tab.code, tab.lang) })),
      ),
    },
  ];

  return (
    <main className="flex flex-1 flex-col">
      {/* Hero */}
      <section className="relative overflow-hidden border-b border-border">
        <div className="surface-grid pointer-events-none absolute inset-0 opacity-45 [mask-image:linear-gradient(to_bottom,black,transparent_92%)]" aria-hidden="true" />
        <div className="relative z-10 mx-auto flex w-full max-w-4xl flex-col items-center px-6 pt-20 pb-16 text-center md:pt-24">
          <div className="inline-flex items-center gap-2 rounded-full border border-brand-periwinkle/25 bg-brand-periwinkle-soft/60 px-4 py-1.5 text-[14px] font-medium text-brand-periwinkle-ink">
            <span className="size-1.5 shrink-0 rounded-full bg-brand-periwinkle" aria-hidden="true" />
            QUICKSTART
          </div>
          <h1 className="mt-6 text-4xl md:text-6xl">
            {isZh ? (
              <>
                一分钟离线拿到首份报告，
                <br />
                三步接进 PR 防回归。
              </>
            ) : (
              <>
                Get your first offline report in a minute,
                <br />
                then guard PRs in three steps.
              </>
            )}
          </h1>
          <p className="mt-6 max-w-2xl text-[18px] leading-[1.75] text-muted-foreground">
            {isZh
              ? '不用先配 API Key，也不用折腾 Python 环境。先在空目录离线跑通完整闭环，再用 3 道题低成本冒烟真实模型，最后把门禁接进 GitHub Actions。'
              : 'No API keys and no Python runtime needed. Run a complete offline loop in an empty folder, smoke-test a real model on three cases, then gate regressions in GitHub Actions.'}
          </p>
        </div>
      </section>

      {/* 01 · Install */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-3xl px-6 py-20">
          <div className="mb-10">
            <p className="eyebrow">{isZh ? '第 1 步 · 安装' : 'STEP 1 · INSTALL'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '单二进制交付，不折腾 Python 环境。' : 'One binary—no Python runtime to wrangle.'}
            </h2>
          </div>
          <AgoreCodeWindow
            ariaLabel={isZh ? '安装 agore-eval' : 'Install agore-eval'}
            tabs={installTabs}
          />
          <p className="mt-4 text-[15px] leading-7 text-muted-foreground">
            {isZh
              ? 'agore-eval version 会打印版本号、commit 与构建日期，说明二进制已就绪。'
              : 'agore-eval version prints the version, commit, and build date—proof the binary is ready.'}
          </p>
        </div>
      </section>

      {/* 02 · Walkthrough */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '第 2 步 · 跑通闭环' : 'STEP 2 · WALKTHROUGH'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '按你的节奏，从离线试跑到接入 CI。' : 'Go from offline smoke test to CI gates at your own pace.'}
            </h2>
          </div>
          <Walkthrough
            tabs={walkthroughTabs}
            ariaLabel={isZh ? '三段递进上手' : 'Three-stage walkthrough'}
          />
        </div>
      </section>

      {/* 03 · Next steps */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '继续探索' : 'NEXT STEPS'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '跑通第一份报告后，往哪一步走？' : 'Where to go after your first report?'}
            </h2>
          </div>
          <div className="brand-card flex flex-col items-start justify-between gap-6 p-6 sm:flex-row sm:items-center sm:p-8">
            <div className="max-w-2xl">
              <h3 className="text-xl font-semibold">
                {isZh ? '正在开发与发布 Agent Skills？看看 Agore Skill' : 'Building and shipping Agent Skills? Meet Agore Skill'}
              </h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh
                  ? '用同系列的 Agore Skill 管理 SKILL.md 的上下文预算、静态检查与独立 Git Tag 发版。'
                  : 'Manage SKILL.md context budgets, static checks, and independent Git Tag releases with Agore Skill.'}
              </p>
            </div>
            <a
              href={`https://skill.agore.dev/${lang}`}
              target="_blank"
              rel="noreferrer"
              className="inline-flex h-11 shrink-0 items-center rounded-none border border-primary bg-primary px-6 text-[15px] font-semibold whitespace-nowrap text-primary-foreground shadow-[0_1px_2px_rgba(17,19,24,0.08)] transition-[transform,box-shadow,background-color] hover:-translate-y-0.5 hover:bg-primary/90 hover:shadow-[0_12px_28px_-16px_rgba(76,70,182,0.6)] active:translate-y-0"
            >
              {isZh ? '前往 Agore Skill' : 'Visit Agore Skill'}
              <ArrowUpRight className="ml-2 size-4" />
            </a>
          </div>
          <div className="mt-4 grid gap-4 md:grid-cols-3">
            {[
              {
                icon: Scale,
                title: isZh ? '了解评估与矩阵设计' : 'Evaluation & matrix design',
                body: isZh
                  ? '双配置解耦、四个维度与评分器设计。'
                  : 'Two-file design, four axes, and scorer design.',
                href: href('/evaluate'),
              },
              {
                icon: RotateCcw,
                title: isZh ? '了解流量录制与零成本回放' : 'Recording & zero-cost replay',
                body: isZh
                  ? '黑盒观测边界与 --replay 重评。'
                  : 'Black-box observation and --replay re-scoring.',
                href: href('/recording'),
              },
              {
                icon: BookOpen,
                title: isZh ? '查阅完整技术参考' : 'Full technical reference',
                body: isZh
                  ? 'CLI、配置字段、环境变量与指标口径。'
                  : 'CLI, config fields, environment variables, and metrics.',
                href: href('/docs'),
              },
            ].map((item) => (
              <Link key={item.href} href={item.href} className="brand-card group p-6">
                <span className="block w-fit text-brand-periwinkle-ink dark:text-brand-periwinkle [&_svg]:size-5">
                  <item.icon />
                </span>
                <h3 className="mt-4 flex items-center gap-1.5 text-lg font-semibold">
                  {item.title}
                  <ArrowUpRight className="size-4 text-muted-foreground transition-transform duration-200 group-hover:translate-x-0.5 group-hover:-translate-y-0.5" />
                </h3>
                <p className="mt-2 text-[15px] leading-7 text-muted-foreground">{item.body}</p>
              </Link>
            ))}
          </div>
        </div>
      </section>

      <SiteFooter lang={lang} />
    </main>
  );
}
