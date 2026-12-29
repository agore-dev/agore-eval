import Link from 'next/link';
import { ArrowRight } from 'lucide-react';
import { BoundaryAnimation } from '@/components/landing/boundary-animation';
import { AgoreCodeWindow } from '@/components/agore/agore-code-window';
import { SiteFooter } from '@/components/agore/agore-site-footer';
import { highlightCode } from '@/lib/highlight-code';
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

/* Real aggregate shape produced by `agore-eval report latest` (tiny-mmlu). */
const REPORT_MD = `| Cell | RESULTS | pass_rate | mean_score | cost_usd | latency_ms |
| --- | --- | --- | --- | --- |
| agent=solver model=deepseek-flash | 100 | 93.0% | 93.0 | $0.0324 | 3040 ms |
| TOTAL | 100 | 93.0% | 93.0 | $0.0324 | 3040 ms |`;

/* Real summary.json contract (docs/dev/architecture.md). */
const REPORT_JSON = `{
  "run": { "id": "run_20261124T09332857fc06f7", "evaluation": "tiny-mmlu", "trials": 1 },
  "schema": "agore-eval.summary/v1",
  "generated_at": "2026-11-24T09:35:00Z",
  "metrics": ["pass_rate", "mean_score", "cost_usd", "latency_ms"],
  "total": {
    "results": 100, "passed": 93, "failed": 7, "errors": 0, "skipped": 0,
    "pass_rate": 0.93, "pass_at_k": 0.93, "pass_hat_k": 0.93,
    "error_rate": 0, "mean_score": 0.93, "cost_usd": 0.0324, "latency_ms": 610
  },
  "cells": [
    {
      "cell": { "agent": "solver", "model": "deepseek-flash", "skill": "none", "mcp": "none" },
      "label": "agent=solver model=deepseek-flash",
      "totals": { "results": 100, "passed": 93, "failed": 7, "pass_rate": 0.93, "mean_score": 0.93 }
    }
  ]
}`;

/* Real JUnit export shape (internal/report JUnit, xml.Header + MarshalIndent). */
const REPORT_JUNIT = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites name="tiny-mmlu" tests="100" failures="7" errors="0" skipped="0">
  <testsuite name="agent=solver model=deepseek-flash" tests="100" failures="7" errors="0" skipped="0">
    <testcase name="tiny-mmlu-001[trial 1]" classname="agore-eval" time="2.980"></testcase>
    <testcase name="tiny-mmlu-002[trial 1]" classname="agore-eval" time="3.104">
      <failure message="answer mismatch">exact: expected "B", got "C"</failure>
    </testcase>
  </testsuite>
</testsuites>`;

const TIMELINE = [
  { time: '00.00s', source: 'LLM Proxy', action: 'POST /v1/chat/completions', meta: '412 in / 68 out · 380ms' },
  { time: '00.41s', source: 'MCP Gateway', action: 'tools/call mcp:memory/set_value {"value":"kept"}', meta: 'ok · 12ms' },
  { time: '00.45s', source: 'LLM Proxy', action: 'POST /v1/chat/completions', meta: '520 in / 44 out · 310ms' },
  { time: '00.78s', source: 'MCP Gateway', action: 'tools/call mcp:memory/get_value {}', meta: '"kept" · 9ms' },
  { time: '00.81s', source: 'Workspace', action: 'diff: +1 file (output.md) · exit 0', meta: 'total $0.004' },
];

export async function generateMetadata(props: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await props.params;
  return {
    title: lang === 'zh' ? '流量录制' : 'Recording',
    description:
      lang === 'zh'
        ? '过程全录制，评分零成本重跑。'
        : 'Record every run. Re-score for free.',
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

  const formatTabs = await Promise.all(
    [
      { id: 'format-md', label: 'Markdown', code: REPORT_MD, lang: 'markdown' as const },
      { id: 'format-json', label: 'JSON', code: REPORT_JSON, lang: 'json' as const },
      { id: 'format-junit', label: 'JUnit XML', code: REPORT_JUNIT, lang: 'xml' as const },
    ].map(async (tab) => ({ ...tab, body: await highlightCode(tab.code, tab.lang) })),
  );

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
            {isZh ? '过程全录制，评分零成本重跑。' : 'Record every run. Re-score for free.'}
          </h1>
          <p className="mt-6 max-w-2xl text-[18px] leading-[1.75] text-muted-foreground">
            {isZh
              ? '外部网关自动留痕每次模型与工具调用，随时复盘并离线重算评分。'
              : 'Capture model calls, MCP traffic, and workspace files at the boundary—replay scoring offline.'}
          </p>
          <div className="mt-10 flex flex-col items-center gap-3 sm:flex-row">
            <a href="#replay" className={btnPrimary}>
              {isZh ? '查看重评示例' : 'See replay example'}
              <ArrowRight className="ml-2 size-4" />
            </a>
            <Link href={href('/docs/reference/cli')} className={btnOutline}>
              {isZh ? 'CLI 参考' : 'CLI Reference'}
            </Link>
          </div>
        </div>
      </section>

      {/* 01 · Session capture */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '录制画面' : 'SESSION CAPTURE'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '不动代码，看清全过程' : 'Full trace, zero instrumentation'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '请求经由本地 LLM Proxy 与 MCP Gateway 自动落盘。'
                : 'Traffic passes through local LLM Proxy and MCP Gateway automatically.'}
            </p>
          </div>
          <div className="flex flex-col gap-6">
            <div className="brand-card p-4 sm:p-6">
              <BoundaryAnimation lang={isZh ? 'zh' : 'en'} />
            </div>
            <figure className="brand-card overflow-hidden" aria-label={isZh ? '示例录制时间线' : 'Sample session trace'}>
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-5 py-3">
                <p className="font-mono text-[13px] text-muted-foreground">session trace · case: remember-value</p>
                <span className="inline-flex items-center gap-1.5 border border-brand-periwinkle/30 bg-brand-periwinkle-soft/60 px-2.5 py-1 font-mono text-[13px] text-brand-periwinkle-ink dark:bg-brand-periwinkle/10 dark:text-brand-periwinkle">
                  {isZh ? '示例录制' : 'Sample trace'}
                </span>
              </div>
              <div className="divide-y divide-border">
                {TIMELINE.map((row) => (
                  <div key={row.time + row.action} className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-5 py-3.5">
                    <span className="shrink-0 font-mono text-[13px] font-medium text-muted-foreground tabular-nums">{row.time}</span>
                    <span className="shrink-0 border border-border px-1.5 py-0.5 font-mono text-[13px] text-foreground">{row.source}</span>
                    <span className="min-w-0 flex-1 break-all font-mono text-[13px] text-foreground">{row.action}</span>
                    <span className="shrink-0 font-mono text-[13px] text-muted-foreground tabular-nums">{row.meta}</span>
                  </div>
                ))}
              </div>
              <figcaption className="flex flex-wrap gap-x-5 gap-y-1 border-t border-border bg-muted/40 px-5 py-3 font-mono text-[13px] text-muted-foreground">
                {(isZh
                  ? ['模型对话与花费', 'MCP 传参与报错', '工作区文件直接判分']
                  : ['Model turns & cost', 'MCP args & errors', 'Score workspace files directly']
                ).map((chip) => (
                  <span key={chip} className="inline-flex items-center gap-1.5">
                    <span className="size-1 rounded-full bg-brand-periwinkle" aria-hidden="true" />
                    {chip}
                  </span>
                ))}
              </figcaption>
            </figure>
          </div>
        </div>
      </section>

      {/* 02 · Zero-cost replay */}
      <section id="replay" className="scroll-mt-16 border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '离线重评' : 'ZERO-COST REPLAY'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '改完评分，秒级重算' : 'Tune scorers, re-score in seconds'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '基于本地录制目录运行 --replay，不发任何外部模型请求。'
                : 'Run --replay against recorded traces—zero model calls, instant diff.'}
            </p>
          </div>
          <div className="grid gap-3 md:grid-cols-3">
            {[
              { step: '01', title: isZh ? '首次运行自动落盘' : 'Auto-recorded on first run' },
              { step: '02', title: isZh ? '修改 benchmark.yaml 评分器' : 'Update scorers in benchmark.yaml' },
              { step: '03', title: isZh ? '--replay 零成本重算' : 'Re-score offline with --replay' },
            ].map((item) => (
              <div key={item.step} className="brand-card flex items-center gap-4 px-5 py-4">
                <span className="font-mono text-[13px] font-semibold text-brand-periwinkle-ink dark:text-brand-periwinkle">{item.step}</span>
                <span className="text-[15px] font-medium text-foreground">{item.title}</span>
              </div>
            ))}
          </div>
          <div className="mt-6">
            <AgoreCodeWindow
              ariaLabel={isZh ? '回放与重评命令' : 'Replay and re-scoring commands'}
              title="zsh"
              tabs={[{ id: 'replay', label: isZh ? '回放命令' : 'Replay', code: REPLAY_COMMANDS, body: await highlightCode(REPLAY_COMMANDS, 'bash') }]}
            />
          </div>
        </div>
      </section>

      {/* 03 · Report outputs */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '报告形态' : 'REPORT OUTPUTS'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '一份录制，四种导出形态' : 'One capture, four output formats'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '按场景导出终端摘要、网页报告或 CI 文件。'
                : 'Export for terminals, browsers, scripts, or CI checks.'}
            </p>
          </div>
          <AgoreCodeWindow
            ariaLabel={isZh ? '报告导出形态预览' : 'Report output previews'}
            tabs={[
              formatTabs[0],
              {
                id: 'format-html',
                label: 'HTML',
                code: '',
                body: <HtmlReportPreview />,
              },
              formatTabs[1],
              formatTabs[2],
            ]}
          />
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
                {isZh ? '一分钟离线跑通，三步接入 PR。' : 'Run offline in one minute, gate PRs in three steps.'}
              </p>
            </div>
            <ArrowRight className="mt-1 size-5 shrink-0 text-brand-periwinkle-ink transition-transform duration-200 group-hover:translate-x-1 dark:text-brand-periwinkle" />
          </Link>
          <Link href={href('/docs/reference/cli')} className="brand-card group flex items-start justify-between gap-4 p-6">
            <div>
              <p className="font-mono text-[13px] tracking-[0.08em] text-muted-foreground uppercase">
                {isZh ? '深入参考' : 'REFERENCE'}
              </p>
              <h3 className="mt-2 text-xl font-semibold">{isZh ? 'CLI 参考' : 'CLI Reference'}</h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh ? '完整命令参数、退出码与运行目录说明。' : 'Full flags, exit codes, and run directory layout.'}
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

/** Light preview of the self-contained interactive report.html structure. */
function HtmlReportPreview() {
  return (
    <div className="bg-[#f7f7f2] px-5 py-4 text-left font-mono text-[13px] leading-6 text-[#111318]">
      <div className="flex flex-wrap gap-2">
        {[
          ['pass_rate', '93.0%'],
          ['mean_score', '93.0'],
          ['cost_usd', '$0.0324'],
          ['latency_ms', '610'],
        ].map(([name, value]) => (
          <span key={name} className="border border-[#e2e1d8] bg-white px-2.5 py-1.5">
            <span className="text-[#464c57]">{name} </span>
            <span className="font-semibold tabular-nums">{value}</span>
          </span>
        ))}
      </div>
      <div className="mt-3 divide-y divide-[#e2e1d8] border border-[#e2e1d8] bg-white">
        <details className="px-3 py-2">
          <summary className="cursor-pointer list-none">
            <span className="text-[#0a6b4a]">✓</span> tiny-mmlu-001 <span className="text-[#464c57]">· exact PASS · 2980 ms</span>
          </summary>
          <p className="mt-2 text-[#464c57]">turn 1 · choice → D · 1 tool call</p>
        </details>
        <details className="px-3 py-2">
          <summary className="cursor-pointer list-none">
            <span className="text-[#c43d4b]">✗</span> tiny-mmlu-002 <span className="text-[#464c57]">· exact FAIL · 3104 ms</span>
          </summary>
          <p className="mt-2 text-[#464c57]">expected &quot;B&quot;, got &quot;C&quot; · turns 1 · scores: exact=0.0</p>
        </details>
      </div>
      <p className="mt-3 text-[#464c57]">report.html · single file · offline interactive</p>
    </div>
  );
}
