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
        ? '一分钟离线跑通，三步接入 PR。'
        : 'Offline report in one minute. PR gate in three.',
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
  const datasetCode = 'agore-eval benchmark sync ./\nagore-eval eval eval.yaml --limit 3\nagore-eval eval eval.yaml';

  const walkthroughTabs: WalkthroughTab[] = [
    {
      id: 'local',
      label: isZh ? '零密钥试跑' : 'Offline demo',
      windowTitle: 'zsh',
      ariaLabel: isZh ? '零密钥本地试跑命令' : 'Zero-key local run commands',
      steps: [
        {
          title: 'agore-eval init',
          body: isZh ? '生成内置 mock 模型的最小配置。' : 'Scaffold a minimal mock evaluation.',
        },
        {
          title: 'agore-eval inspect eval.yaml',
          body: isZh ? '只读校验配置与组合数。' : 'Validate config and matrix cells.',
        },
        {
          title: 'agore-eval eval eval.yaml',
          body: isZh ? '运行离线评测并实时打印进度。' : 'Run offline and stream progress.',
        },
        {
          title: 'agore-eval report latest',
          body: isZh ? '导出 Markdown 或 HTML 报告。' : 'Print Markdown or export HTML.',
        },
      ],
      windows: [{ id: 'local', label: 'zsh', code: localCode, body: await highlightCode(localCode, 'bash') }],
    },
    {
      id: 'dataset',
      label: isZh ? '真题冒烟' : 'Real dataset',
      windowTitle: 'zsh',
      ariaLabel: isZh ? 'tinyMMLU 冒烟与全量命令' : 'tinyMMLU smoke and full-run commands',
      steps: [
        {
          title: 'agore-eval benchmark sync',
          body: isZh ? '拉取 tinyMMLU 并锁定版本。' : 'Fetch and lock tinyMMLU.',
        },
        {
          title: 'agore-eval eval --limit 3',
          body: isZh ? '先跑 3 题低成本冒烟验证。' : 'Smoke-test 3 cases first.',
        },
        {
          title: 'agore-eval eval eval.yaml',
          body: isZh ? '确认无误后跑完完整数据集。' : 'Run the full benchmark.',
        },
      ],
      windows: [{ id: 'dataset', label: 'zsh', code: datasetCode, body: await highlightCode(datasetCode, 'bash') }],
    },
    {
      id: 'ci',
      label: isZh ? '接入 CI 门禁' : 'CI PR gate',
      windowTitle: isZh ? '门禁策略与工作流' : 'Gate policy and workflows',
      ariaLabel: isZh ? 'GitHub Actions 门禁策略与工作流' : 'GitHub Actions gate policy and workflows',
      steps: [
        {
          title: isZh ? '写入门禁策略（.agore/gate.yaml）' : 'Define gate rules (.agore/gate.yaml)',
          body: isZh ? '声明通过率与报错阈值，区分 error 与 warning。' : 'Set pass-rate and error thresholds.',
        },
        {
          title: isZh ? '配置评测工作流（eval.yml）' : 'Add eval workflow (eval.yml)',
          body: isZh ? 'PR 仅授只读权限跑评测并上传产物。' : 'Run eval read-only on PRs and upload artifacts.',
        },
        {
          title: isZh ? '配置安全上报（eval-report.yml）' : 'Add report workflow (eval-report.yml)',
          body: isZh ? '读取主干策略判定门禁并更新 PR 评论。' : 'Check main-branch policy and update PR comments.',
        },
        {
          title: isZh ? '本地预演门禁（ci gate）' : 'Dry-run locally (ci gate)',
          body: isZh ? '推送前在本地验证阈值与退出码。' : 'Verify thresholds and exit codes locally.',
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
            {isZh ? '快速开始' : 'QUICKSTART'}
          </div>
          <h1 className="mt-6 text-4xl md:text-6xl">
            {isZh ? '一分钟离线跑通，三步接入 PR。' : 'Offline report in one minute. PR gate in three.'}
          </h1>
          <p className="mt-6 max-w-2xl text-[18px] leading-[1.75] text-muted-foreground">
            {isZh
              ? '单二进制零依赖，先离线跑通示例，再按需接入真实模型与 CI。'
              : 'Single binary, zero runtime setup. Start offline, then scale to real datasets and CI.'}
          </p>
        </div>
      </section>

      {/* 01 · Install */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-3xl px-6 py-20">
          <div className="mb-10">
            <p className="eyebrow">{isZh ? '01 · 安装' : '01 · INSTALL'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '安装二进制' : 'Install the binary'}
            </h2>
          </div>
          <AgoreCodeWindow
            ariaLabel={isZh ? '安装 agore-eval' : 'Install agore-eval'}
            tabs={installTabs}
          />
          <p className="mt-4 text-[15px] leading-7 text-muted-foreground">
            {isZh
              ? '运行 agore-eval version 打印版本号即安装完成。'
              : 'Run agore-eval version to verify the binary.'}
          </p>
        </div>
      </section>

      {/* 02 · Workflow */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '02 · 跑通闭环' : '02 · WORKFLOW'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '离线试跑、真题冒烟、PR 门禁' : 'Offline run, dataset smoke test, PR gate'}
            </h2>
            <p className="lede mt-3">
              {isZh ? '按阶段切换，右侧代码均可直接复制。' : 'Pick a stage—every snippet is ready to run.'}
            </p>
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
              {isZh ? '继续探索' : 'Next steps'}
            </h2>
          </div>
          <div className="brand-card flex flex-col items-start justify-between gap-6 p-6 sm:flex-row sm:items-center sm:p-8">
            <div className="max-w-2xl">
              <h3 className="text-xl font-semibold">
                {isZh ? '也在维护 Agent Skills？' : 'Also maintaining Agent Skills?'}
              </h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh
                  ? '使用 Agore Skill 管理上下文预算、静态检查与独立 Git Tag 发布。'
                  : 'Manage context budgets, linting, and Git tag releases with Agore Skill.'}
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
                title: isZh ? '评估' : 'Evaluate',
                body: isZh ? '配置分离、四维矩阵与评分体系。' : 'Decoupled config, matrix, and scoring.',
                href: href('/evaluate'),
              },
              {
                icon: RotateCcw,
                title: isZh ? '流量录制' : 'Recording',
                body: isZh ? '黑盒过程录制与 --replay 重评。' : 'Boundary capture and --replay.',
                href: href('/recording'),
              },
              {
                icon: BookOpen,
                title: isZh ? '参考文档' : 'Reference',
                body: isZh ? 'CLI、配置字段与指标口径。' : 'CLI, schemas, and metric formulas.',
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
