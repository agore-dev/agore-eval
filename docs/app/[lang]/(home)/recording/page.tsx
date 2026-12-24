import Link from 'next/link';
import {
  AppWindow,
  ArrowRight,
  Braces,
  Cable,
  FileText,
  Gauge,
  ListChecks,
  ShieldCheck,
} from 'lucide-react';
import { BoundaryAnimation } from '@/components/landing/boundary-animation';
import { AgoreCodeWindow } from '@/components/agore/agore-code-window';
import { SiteFooter } from '@/components/agore/agore-site-footer';
import type { Metadata } from 'next';

const btnPrimary =
  'inline-flex h-11 items-center rounded-none border border-primary bg-primary px-6 text-[15px] font-semibold whitespace-nowrap text-primary-foreground shadow-[0_1px_2px_rgba(17,19,24,0.08)] transition-[transform,box-shadow,background-color] hover:-translate-y-0.5 hover:bg-primary/90 hover:shadow-[0_12px_28px_-16px_rgba(76,70,182,0.6)] active:translate-y-0 active:shadow-[0_1px_2px_rgba(17,19,24,0.08)]';

const btnOutline =
  'inline-flex h-11 items-center rounded-none border border-foreground/20 bg-card px-6 text-[15px] font-medium whitespace-nowrap text-foreground transition-[border-color,background-color] hover:border-brand-periwinkle hover:bg-brand-periwinkle-soft/40';

const REPLAY_COMMANDS = `# 控制运行：并发、重复与子集过滤
agore-eval eval eval.yaml --concurrency 4 --trials 3 --filter smoke

# 修改 benchmark.yaml 的评分器后，复用录制零成本重评
agore-eval eval eval.yaml --replay latest

# 回放结束后查看新报告
agore-eval report latest`;

export async function generateMetadata(props: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await props.params;
  return {
    title: lang === 'zh' ? '流量录制' : 'Recording',
    description:
      lang === 'zh'
        ? '不改一行代码，也能看清 Agent 的每一步。'
        : 'Inspect every step an agent took—without instrumenting it.',
    alternates: {
      canonical: `/${lang}/recording`,
      languages: { en: '/en/recording', zh: '/zh/recording', 'x-default': '/en/recording' },
    },
  };
}

export default async function RecordingPage({ params }: PageProps<'/[lang]'>) {
  const { lang } = await params;
  const isZh = lang === 'zh';
  const href = (path: string) => `/${lang}${path}`;

  return (
    <main className="flex flex-1 flex-col">
      {/* Hero */}
      <section className="relative overflow-hidden border-b border-border">
        <div className="surface-grid pointer-events-none absolute inset-0 opacity-45 [mask-image:linear-gradient(to_bottom,black,transparent_92%)]" aria-hidden="true" />
        <div className="relative z-10 mx-auto flex w-full max-w-4xl flex-col items-center px-6 pt-20 pb-16 text-center md:pt-24">
          <div className="inline-flex items-center gap-2 rounded-full border border-brand-periwinkle/25 bg-brand-periwinkle-soft/60 px-4 py-1.5 text-[14px] font-medium text-brand-periwinkle-ink">
            <span className="size-1.5 shrink-0 rounded-full bg-brand-periwinkle" aria-hidden="true" />
            {isZh ? '流量录制' : 'RECORDING'}
          </div>
          <h1 className="mt-6 text-4xl md:text-6xl">
            {isZh
              ? '不改一行代码，也能看清 Agent 的每一步。'
              : 'Inspect every step an agent took—without instrumenting it.'}
          </h1>
          <p className="mt-6 max-w-2xl text-[18px] leading-[1.75] text-muted-foreground">
            {isZh
              ? '黑盒评测最怕“只给一个分数，错了却不知道卡在哪”。Agore Eval 每次运行都会自动录下对话、模型请求、MCP 工具调用与工作区产物，随时回放复核，改完评分器还能零成本重算。'
              : 'A pass rate alone never tells you why an agent failed. Every run automatically records model traffic, MCP tool calls, and workspace artifacts—so you can audit every failure and re-score with zero API spend.'}
          </p>
          <div className="mt-10 flex flex-col items-center gap-3 sm:flex-row">
            <a href="#replay" className={btnPrimary}>
              {isZh ? '看如何零成本重评' : 'See zero-cost replay'}
              <ArrowRight className="ml-2 size-4" />
            </a>
            <Link href={href('/docs/reference/cli')} className={btnOutline}>
              {isZh ? '查看报告导出参考' : 'Report export reference'}
            </Link>
          </div>
        </div>
      </section>

      {/* 01 · Observation boundary */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '黑盒边界' : 'OBSERVATION BOUNDARY'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '通过外围网关记录真实流量，内部实现完全不动。' : 'Capture real traffic at the boundary—zero changes inside the agent.'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '评测框架只站在 Agent 外部观察它的真实输入与输出：请求经过 LLM Proxy 与 MCP Gateway 时自动留痕，工作区里的产物直接作为证据落盘。'
                : 'The harness observes strictly from the outside: LLM Proxy and MCP Gateway record every call in flight while workspace files are captured as verifiable evidence.'}
            </p>
          </div>
          <div className="grid gap-6 lg:grid-cols-2 lg:items-center">
            <div className="brand-card p-4 sm:p-6">
              <BoundaryAnimation lang={isZh ? 'zh' : 'en'} />
            </div>
            <div className="flex flex-col gap-4">
              {[
                {
                  icon: Gauge,
                  title: isZh ? '每轮模型流量完整留痕' : 'Full model traffic per turn',
                  body: isZh
                    ? '记录发给模型的完整请求、返回内容、Token 用量与响应耗时，成本自动统计。'
                    : 'Every request, response, token count, and latency is recorded, with cost tallied automatically.',
                },
                {
                  icon: Cable,
                  title: isZh ? 'MCP 工具调用一目了然' : 'MCP tool calls at a glance',
                  body: isZh
                    ? 'Agent 调了哪个工具、传了什么参数、返回了什么错误，全都能按时间线回看。'
                    : 'Which tool the agent called, with which arguments, and which errors came back—all on a timeline.',
                },
                {
                  icon: ShieldCheck,
                  title: isZh ? '工作区产物直接作证' : 'Workspace artifacts as evidence',
                  body: isZh
                    ? 'Agent 在目录里生成或修改的文件直接留作判分依据，不必自己写正则解析日志。'
                    : 'Files the agent creates or modifies stay in the workspace as grading evidence—no log parsing.',
                },
              ].map((item) => (
                <div key={item.title} className="brand-card p-6">
                  <div className="flex items-start gap-4">
                    <span className="flex size-10 shrink-0 items-center justify-center border border-brand-periwinkle/30 bg-brand-periwinkle-soft text-brand-periwinkle-ink">
                      <item.icon className="size-4.5" />
                    </span>
                    <div>
                      <h3 className="text-lg font-semibold">{item.title}</h3>
                      <p className="mt-1.5 text-[15px] leading-7 text-muted-foreground">{item.body}</p>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      </section>

      {/* 02 · Zero-cost replay */}
      <section id="replay" className="scroll-mt-16 border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '零成本重评' : 'ZERO-COST REPLAY'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '不必重跑昂贵的模型调用，秒级验证新评分器。' : 'Tune your scorers in seconds without paying for model calls again.'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '调优评分标准或补写正则时，最耗钱耗时的就是一遍遍重跑 Agent。加上 --replay，直接复用上次落盘的完整录制结果重新判分，几秒钟就能看到新结论。'
                : 'Iterating on a scorer shouldn\'t mean re-running expensive agent sessions. Pass --replay to re-grade saved recordings locally in seconds.'}
            </p>
          </div>
          <div className="grid gap-4 md:grid-cols-3">
            {[
              {
                step: '01',
                title: isZh ? '跑一次评测自动录制' : 'Run once, record automatically',
                body: isZh
                  ? '无需额外开关，agore-eval eval 默认把每次会话、工具流量与产物写入运行目录。'
                  : 'No extra flags: agore-eval eval writes every session, tool call, and artifact to the run directory by default.',
              },
              {
                step: '02',
                title: isZh ? '放心迭代评分规则' : 'Iterate on scoring rules',
                body: isZh
                  ? '修改 benchmark.yaml 里的答案抽取或评分器，甚至新增辅助指标列。'
                  : 'Edit answer extraction or scorers in benchmark.yaml, or add new metric columns.',
              },
              {
                step: '03',
                title: isZh ? '--replay 零 API 成本重算' : '--replay re-scores for zero API cost',
                body: isZh
                  ? '直接复用本地录制重新打分并对比新旧结果，不发一次外部模型请求。'
                  : 'Re-grade from local recordings and compare old vs. new results without a single external model call.',
              },
            ].map((item) => (
              <div key={item.step} className="brand-card p-6">
                <p className="font-mono text-[13px] font-medium tracking-[0.08em] text-brand-periwinkle-ink uppercase dark:text-brand-periwinkle">
                  {item.step}
                </p>
                <h3 className="mt-2 text-lg font-semibold">{item.title}</h3>
                <p className="mt-2 text-[15px] leading-7 text-muted-foreground">{item.body}</p>
              </div>
            ))}
          </div>
          <div className="mt-6">
            <AgoreCodeWindow
              ariaLabel={isZh ? '回放与重评命令' : 'Replay and re-scoring commands'}
              title="zsh"
              tabs={[{ id: 'replay', label: isZh ? '回放命令' : 'Replay', code: REPLAY_COMMANDS }]}
            />
          </div>
        </div>
      </section>

      {/* 03 · Reports & audit */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '审计与报告' : 'REPORTS & AUDIT'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '本地看终端，发给团队看网页，接进流水线看机器格式。' : 'Read summaries in the terminal, share HTML with your team, feed JSON to CI.'}
            </h2>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {[
              {
                icon: FileText,
                title: isZh ? 'Markdown 摘要' : 'Markdown summary',
                body: isZh
                  ? '直接在终端打印清晰对比表，或贴进 PR 评论与周报。'
                  : 'Print a clean comparison table in the terminal, or paste it into PR comments and reports.',
              },
              {
                icon: AppWindow,
                title: isZh ? '交互式 HTML 报告' : 'Interactive HTML report',
                body: isZh
                  ? '单文件自包含，点开即可逐条回看模型对话、工具调用和失败现场。'
                  : 'One self-contained file: reopen every model conversation, tool call, and failure in the browser.',
              },
              {
                icon: Braces,
                title: isZh ? '结构化 JSON' : 'Structured JSON',
                body: isZh
                  ? '保留每条用例的完整指标、耗时与成本，方便二次分析。'
                  : 'Full per-case metrics, latency, and cost for downstream analysis.',
              },
              {
                icon: ListChecks,
                title: 'JUnit XML',
                body: isZh
                  ? '直接接入 GitHub Actions 或现有测试平台展示通过率趋势。'
                  : 'Plug into GitHub Actions or any test platform to track pass-rate trends.',
              },
            ].map((item) => (
              <div key={item.title} className="brand-card group p-6">
                <span className="flex size-10 items-center justify-center border border-brand-periwinkle/30 bg-brand-periwinkle-soft text-brand-periwinkle-ink transition-transform duration-200 group-hover:-translate-y-0.5">
                  <item.icon className="size-4.5" />
                </span>
                <h3 className="mt-4 text-lg font-semibold">{item.title}</h3>
                <p className="mt-2 text-[15px] leading-7 text-muted-foreground">{item.body}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* Bottom navigation */}
      <section className="border-t border-border">
        <div className="mx-auto grid w-full max-w-6xl gap-4 px-6 py-16 md:grid-cols-2">
          <Link href={href('/quickstart')} className="brand-card group flex items-start justify-between gap-4 p-6">
            <div>
              <p className="font-mono text-[13px] tracking-[0.08em] text-muted-foreground uppercase">
                {isZh ? '下一步' : 'NEXT'}
              </p>
              <h3 className="mt-2 text-xl font-semibold">{isZh ? '快速开始' : 'Quickstart'}</h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh
                  ? '一分钟跑通零密钥示例，再接入真实数据集与 CI。'
                  : 'Run a zero-key example in one minute, then wire up real datasets and CI.'}
              </p>
            </div>
            <ArrowRight className="mt-1 size-5 shrink-0 text-brand-periwinkle-ink transition-transform duration-200 group-hover:translate-x-1 dark:text-brand-periwinkle" />
          </Link>
          <Link href={href('/docs/reference/cli')} className="brand-card group flex items-start justify-between gap-4 p-6">
            <div>
              <p className="font-mono text-[13px] tracking-[0.08em] text-muted-foreground uppercase">
                {isZh ? '深入参考' : 'REFERENCE'}
              </p>
              <h3 className="mt-2 text-xl font-semibold">{isZh ? '环境变量与 CLI 参考' : 'Environment & CLI reference'}</h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh
                  ? '查看完整命令选项、模板变量与退出码。'
                  : 'Full command options, template variables, and exit codes.'}
              </p>
            </div>
            <ArrowRight className="mt-1 size-5 shrink-0 text-brand-periwinkle-ink transition-transform duration-200 group-hover:translate-x-1 dark:text-brand-periwinkle" />
          </Link>
        </div>
      </section>

      <SiteFooter lang={lang} />
    </main>
  );
}
