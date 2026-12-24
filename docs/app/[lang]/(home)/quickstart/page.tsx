import Link from 'next/link';
import {
  ArrowUpRight,
  BookOpen,
  RotateCcw,
  Scale,
} from 'lucide-react';
import { AgoreCodeWindow } from '@/components/agore/agore-code-window';
import { SiteFooter } from '@/components/agore/agore-site-footer';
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

export async function generateMetadata(props: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await props.params;
  return {
    title: 'Quickstart',
    description:
      lang === 'zh'
        ? '一分钟离线跑通第一份报告，再接进真实模型与 CI。'
        : 'Run your first offline report in a minute, then wire up real models and CI.',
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

  const walkthroughTabs: WalkthroughTab[] = [
    {
      id: 'offline',
      label: isZh ? '零密钥本地试跑' : 'Zero-key local run',
      windowTitle: 'zsh',
      ariaLabel: isZh ? '零密钥本地试跑命令' : 'Zero-key local run commands',
      steps: [
        {
          command: 'agore-eval init',
          body: isZh
            ? '在空目录生成一套可直接执行的最小配置（eval.yaml），内置 mock 模型，不需要任何 API Key。'
            : 'Scaffold a runnable minimal eval.yaml in an empty directory with a built-in mock model—no API key required.',
        },
        {
          command: 'agore-eval inspect eval.yaml',
          body: isZh
            ? '只读校验配置与模型解析，确认用例与组合数符合预期，不真正启动 Agent。'
            : 'Validate the config and model resolution read-only; no agent starts.',
        },
        {
          command: 'agore-eval eval eval.yaml',
          body: isZh
            ? '跑通离线评测，进度与汇总直接打印在终端。'
            : 'Run the offline evaluation; progress and summary print in the terminal.',
        },
        {
          command: 'agore-eval report latest',
          body: isZh
            ? '拿到第一份 Markdown 对比报告，也可以导出 HTML 在浏览器打开。'
            : 'Print the first Markdown report, or export HTML for the browser.',
        },
      ],
      code: 'mkdir first-eval && cd first-eval\nagore-eval init\nagore-eval inspect eval.yaml\nagore-eval eval eval.yaml\nagore-eval report latest',
    },
    {
      id: 'tinymmlu',
      label: isZh ? '跑真实数据集' : 'Real dataset',
      windowTitle: 'zsh',
      ariaLabel: isZh ? 'tinyMMLU 冒烟与全量命令' : 'tinyMMLU smoke and full-run commands',
      steps: [
        {
          command: 'examples/tiny-mmlu',
          body: isZh
            ? '从仓库获取 tinyMMLU 示例：eval.yaml、benchmark.yaml、Agent 与 Model 定义，附 Benchmark 锁文件。'
            : 'Copy the tinyMMLU example from the repo: eval.yaml, benchmark.yaml, agent and model definitions, plus the benchmark lockfile.',
        },
        {
          command: 'agore-eval inspect eval.yaml',
          body: isZh
            ? '拉取数据集并核对锁文件哈希，这一步不调用模型。'
            : 'Fetch the dataset and verify lockfile hashes without calling the model.',
        },
        {
          command: 'agore-eval eval eval.yaml --limit 3 --concurrency 1',
          body: isZh
            ? '先花几分钱冒烟 3 题，验证模型连接、数据映射与判分口径；只看一条标准：0 个 error。'
            : 'Smoke-test 3 cases for cents to verify connectivity, data mapping, and grading; the bar is zero errors.',
        },
        {
          command: 'agore-eval eval eval.yaml',
          body: isZh
            ? '确认无误后去掉限制，跑完整 100 题并导出报告。'
            : 'Drop the limit and run the full 100-question set, then export the report.',
        },
      ],
      code: 'agore-eval inspect eval.yaml\nagore-eval eval eval.yaml --limit 3 --concurrency 1\nagore-eval report latest\nagore-eval eval eval.yaml',
    },
    {
      id: 'ci',
      label: isZh ? '接入 CI 门禁' : 'CI gate',
      windowTitle: '.agore/gate.yaml',
      ariaLabel: isZh ? 'GitHub Actions 门禁策略示例' : 'GitHub Actions gate policy example',
      steps: [
        {
          command: '.agore/gate.yaml',
          body: isZh
            ? '在仓库根目录写入门禁策略：level: error 阻塞合并，level: warning 只作提醒。'
            : 'Add the gate policy at the repo root: level: error blocks merges, level: warning only nags.',
        },
        {
          command: 'command: eval',
          body: isZh
            ? '评测工作流只监听 pull_request，权限收紧到 contents: read，产物上传为 artifact。'
            : 'The eval workflow only listens to pull_request with contents: read, uploading the run directory as an artifact.',
        },
        {
          command: 'command: ci-gate / ci-comment',
          body: isZh
            ? '上报工作流由 workflow_run 触发，读取默认分支上的策略，防止 fork PR 篡改阈值。'
            : 'The report workflow triggers on workflow_run and reads the default-branch policy, so fork PRs cannot tamper with thresholds.',
        },
        {
          command: 'agore-eval ci gate / ci comment',
          body: isZh
            ? '本地可先验证：ci gate 按策略返回退出码，ci comment 生成 PR 汇总评论。'
            : 'Verify locally first: ci gate returns an exit code from the policy, ci comment drafts the PR summary.',
        },
      ],
      code: GATE_YAML,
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
            {isZh
              ? '一分钟离线跑通第一份报告，再接进真实模型与 CI。'
              : 'Run your first offline report in a minute, then wire up real models and CI.'}
          </h1>
          <p className="mt-6 max-w-2xl text-[18px] leading-[1.75] text-muted-foreground">
            {isZh
              ? '先不需要准备任何 API Key，在空目录里走完初始化、检查、运行与出报告的完整闭环；确认手感顺手后，再换上真实数据集和 GitHub Actions 门禁。'
              : 'No API keys needed to start. Walk through init, inspect, eval, and report locally first, then plug in real benchmarks and GitHub Actions gates.'}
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
            tabs={[
              {
                id: 'homebrew',
                label: isZh ? 'Homebrew（推荐）' : 'Homebrew (recommended)',
                code: INSTALL_HOMEBREW,
              },
              {
                id: 'archive',
                label: isZh ? '预编译归档' : 'Prebuilt archive',
                code: INSTALL_ARCHIVE,
              },
            ]}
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
                <span className="flex size-10 items-center justify-center border border-brand-periwinkle/30 bg-brand-periwinkle-soft text-brand-periwinkle-ink transition-transform duration-200 group-hover:-translate-y-0.5">
                  <item.icon className="size-4.5" />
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
