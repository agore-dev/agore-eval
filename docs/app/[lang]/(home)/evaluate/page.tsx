import Link from 'next/link';
import {
  ArrowRight,
  Bot,
  Cable,
  CheckCheck,
  Cpu,
  FileText,
  Package,
  Repeat,
  Scale,
  Users,
} from 'lucide-react';
import { AgoreCodeWindow } from '@/components/agore/agore-code-window';
import { SiteFooter } from '@/components/agore/agore-site-footer';
import { highlightCode } from '@/lib/highlight-code';
import type { Metadata } from 'next';

const btnPrimary =
  'inline-flex h-11 items-center rounded-none border border-primary bg-primary px-6 text-[15px] font-semibold whitespace-nowrap text-primary-foreground shadow-[0_1px_2px_rgba(17,19,24,0.08)] transition-[transform,box-shadow,background-color] hover:-translate-y-0.5 hover:bg-primary/90 hover:shadow-[0_12px_28px_-16px_rgba(76,70,182,0.6)] active:translate-y-0 active:shadow-[0_1px_2px_rgba(17,19,24,0.08)]';

const btnOutline =
  'inline-flex h-11 items-center rounded-none border border-foreground/20 bg-card px-6 text-[15px] font-medium whitespace-nowrap text-foreground transition-[border-color,background-color] hover:border-brand-periwinkle hover:bg-brand-periwinkle-soft/40';

/* Verbatim from examples/tiny-mmlu/benchmark.yaml */
const BENCHMARK_YAML = `name: tiny-mmlu
version: "1.0.2"
description: tinyMMLU (100-question MMLU subset) for a cheap default demo
data:
  source: huggingface
  repo: tinyBenchmarks/tinyMMLU
  config: all
  split: test
answer:
  extract: choice
cases:
  - id: "tiny-mmlu-{{ .RowIndex }}"
    input: |
      {{ .Row.input_formatted }}
    expected:
      answer: "{{ letter .Row.answer }}"
scorers:
  - ref: exact
    args:
      value: "{{ .Case.Expected.answer }}"
metrics: [pass_rate, mean_score, cost_usd, latency_ms]`;

/* Verbatim from examples/tiny-mmlu/eval.yaml */
const EVAL_YAML = `name: tiny-mmlu
version: "1"
description: A cheap default demo on the 100-question tinyMMLU test set.
trials: 1

agents:
  solver: ./agent-solver.yaml

models:
  deepseek-flash: ./model-deepseek-flash.yaml

benchmark: ./benchmark.yaml

base:
  agent: solver
  model: deepseek-flash`;

/* Verbatim from examples/mcp/benchmark.yaml */
const MCP_BENCHMARK_YAML = `name: memory
description: Store a value in the first turn and read it back in the second.
cases:
  - id: remember-value
    workspace: ./workspace
    turns:
      - input: "Store the value kept in memory."
        trajectory:
          - tool: mcp:memory/set_value
            args:
              value: kept
      - input: "Read the value back."
        trajectory:
          - tool: mcp:memory/get_value
scorers:
  - ref: trajectory
    args:
      match: in_order
  - ref: contains
    args:
      text: kept
metrics: [pass_rate, mean_score, latency_ms, scorer.trajectory]`;

const MATRIX_YAML = `base:
  agent: solver
matrix:
  model: [mini, fast]
  skill: [none, pdf]`;

const REPORT_ROWS = [
  { cell: 'model=mini · skill=none', passRate: '68.0%', passAt: '82.0%', passHat: '51.2%', cost: '$0.12', latency: '1,420ms', lift: null },
  { cell: 'model=mini · skill=pdf', passRate: '91.0%', passAt: '96.0%', passHat: '84.5%', cost: '$0.14', latency: '1,580ms', lift: '+23.0%' },
  { cell: 'model=fast · skill=none', passRate: '74.0%', passAt: '86.0%', passHat: '58.1%', cost: '$0.29', latency: '2,110ms', lift: null },
  { cell: 'model=fast · skill=pdf', passRate: '93.0%', passAt: '98.0%', passHat: '88.4%', cost: '$0.32', latency: '2,290ms', lift: '+19.0%' },
];

export async function generateMetadata(props: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await props.params;
  return {
    title: lang === 'zh' ? '评估' : 'Evaluate',
    description:
      lang === 'zh'
        ? '一套基准，对照多维组合。'
        : 'One benchmark, compared across dimensions.',
    alternates: {
      canonical: `/${lang}/evaluate`,
      languages: { en: '/en/evaluate', zh: '/zh/evaluate', 'x-default': '/en/evaluate' },
    },
  };
}

export default async function EvaluatePage({ params }: PageProps<'/[lang]'>) {
  const { lang } = await params;
  const isZh = lang === 'zh';
  const href = (path: string) => `/${lang}${path}`;

  const configTabs = await Promise.all(
    [
      { id: 'benchmark', label: 'benchmark.yaml', code: BENCHMARK_YAML, lang: 'yaml' as const },
      { id: 'eval', label: 'eval.yaml', code: EVAL_YAML, lang: 'yaml' as const },
      { id: 'mcp-case', label: 'mcp/benchmark.yaml', code: MCP_BENCHMARK_YAML, lang: 'yaml' as const },
    ].map(async (tab) => ({ ...tab, body: await highlightCode(tab.code, tab.lang) })),
  );

  return (
    <main className="flex flex-1 flex-col">
      {/* Hero with the sample report table as the first-screen visual */}
      <section className="relative overflow-hidden border-b border-border">
        <div className="surface-grid pointer-events-none absolute inset-0 opacity-45 [mask-image:linear-gradient(to_bottom,black,transparent_92%)]" aria-hidden="true" />
        <div className="relative z-10 mx-auto flex w-full max-w-4xl flex-col items-center px-6 pt-20 pb-16 text-center md:pt-24">
          <div className="inline-flex items-center gap-2 rounded-full border border-brand-periwinkle/25 bg-brand-periwinkle-soft/60 px-4 py-1.5 text-[14px] font-medium text-brand-periwinkle-ink">
            <span className="size-1.5 shrink-0 rounded-full bg-brand-periwinkle" aria-hidden="true" />
            {isZh ? '评估' : 'EVALUATE'}
          </div>
          <h1 className="mt-6 text-4xl md:text-6xl">
            {isZh ? '一套基准，对照多维组合。' : 'One benchmark, compared across dimensions.'}
          </h1>
          <p className="mt-6 max-w-2xl text-[18px] leading-[1.75] text-muted-foreground">
            {isZh
              ? '不改被测代码、不接 SDK，在同一口径下并行对比模型、Agent、Skill 与 MCP。'
              : 'Compare models, agents, Skills, and MCP servers side by side—no SDK or code changes.'}
          </p>
          <div className="mt-10 flex flex-col items-center gap-3 sm:flex-row">
            <Link href={href('/quickstart')} className={btnPrimary}>
              {isZh ? '五分钟上手' : '5-min Quickstart'}
              <ArrowRight className="ml-2 size-4" />
            </Link>
            <Link href={href('/docs/reference/evaluation-config')} className={btnOutline}>
              {isZh ? '配置参考' : 'Config Reference'}
            </Link>
          </div>

          <figure className="brand-card mt-12 w-full overflow-hidden text-left" aria-label={isZh ? '示例评测对照表' : 'Sample evaluation comparison'}>
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-5 py-3">
              <p className="font-mono text-[13px] text-muted-foreground">
                agore-eval report · tiny-mmlu · 100 cases · trials=3
              </p>
              <span className="inline-flex items-center gap-1.5 border border-brand-periwinkle/30 bg-brand-periwinkle-soft/60 px-2.5 py-1 font-mono text-[13px] text-brand-periwinkle-ink dark:bg-brand-periwinkle/10 dark:text-brand-periwinkle">
                {isZh ? '示例报告' : 'Sample report'}
              </span>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[760px] border-collapse font-mono text-[14px] tabular-nums">
                <thead>
                  <tr className="border-b border-border text-left text-muted-foreground">
                    <th className="px-5 py-3 font-medium">Cell</th>
                    <th className="px-5 py-3 text-right font-medium">pass_rate</th>
                    <th className="px-5 py-3 text-right font-medium">pass@3</th>
                    <th className="px-5 py-3 text-right font-medium">pass^3</th>
                    <th className="px-5 py-3 text-right font-medium">cost_usd</th>
                    <th className="px-5 py-3 text-right font-medium">latency_ms</th>
                  </tr>
                </thead>
                <tbody>
                  {REPORT_ROWS.map((row) => (
                    <tr
                      key={row.cell}
                      className={row.lift
                        ? 'bg-brand-periwinkle-soft/70 dark:bg-brand-periwinkle/10'
                        : 'border-b border-border last:border-0'}
                    >
                      <td className="px-5 py-3.5 text-foreground">{row.cell}</td>
                      <td className="px-5 py-3.5 text-right text-foreground">
                        {row.passRate}
                        {row.lift ? (
                          <span className="ml-2 inline-block border border-brand-periwinkle/50 bg-brand-periwinkle-soft px-1.5 py-0.5 text-[13px] font-medium text-brand-periwinkle-ink dark:bg-brand-periwinkle/20 dark:text-brand-periwinkle">
                            {row.lift}
                          </span>
                        ) : null}
                      </td>
                      <td className="px-5 py-3.5 text-right text-foreground">{row.passAt}</td>
                      <td className="px-5 py-3.5 text-right text-foreground">{row.passHat}</td>
                      <td className="px-5 py-3.5 text-right text-foreground">{row.cost}</td>
                      <td className="px-5 py-3.5 text-right text-foreground">{row.latency}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </figure>
        </div>
      </section>

      {/* 01 · Decoupled config */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '配置分离' : 'DECOUPLED CONFIG'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '考题与对象分开写' : 'Separate tasks from targets'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? 'benchmark.yaml 锁住考题与判分，eval.yaml 声明待测组合。'
                : 'Lock cases and scorers in benchmark.yaml; declare targets in eval.yaml.'}
            </p>
          </div>
          <div className="flex flex-wrap items-stretch gap-3">
            <div className="brand-card min-w-[260px] flex-1 px-5 py-4">
              <p className="font-mono text-[15px] font-semibold text-foreground">benchmark.yaml</p>
              <p className="mt-1 text-[14px] text-muted-foreground">
                {isZh ? '考什么 · benchmark sync 锁版本' : 'What to test · locked via benchmark sync'}
              </p>
            </div>
            <span className="flex items-center font-mono text-xl text-brand-periwinkle-ink dark:text-brand-periwinkle" aria-hidden="true">+</span>
            <div className="brand-card min-w-[260px] flex-1 px-5 py-4">
              <p className="font-mono text-[15px] font-semibold text-foreground">eval.yaml</p>
              <p className="mt-1 text-[14px] text-muted-foreground">
                {isZh ? '考谁 · base + matrix 展开组合' : 'Who to test · expanded via base + matrix'}
              </p>
            </div>
          </div>
          <div className="mt-6">
            <AgoreCodeWindow
              ariaLabel={isZh ? '真实 benchmark.yaml 与 eval.yaml 示例' : 'Real benchmark.yaml and eval.yaml examples'}
              tabs={configTabs}
            />
          </div>
        </div>
      </section>

      {/* 02 · Matrix */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '四维矩阵' : 'MATRIX'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '四个维度，展开对照' : 'Four dimensions, one matrix'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '用 base 固定公共条件，用 matrix 列出变量并加入 none 基线。'
                : 'Fix shared settings in base, expand variables in matrix, and include none as baseline.'}
            </p>
          </div>
          <div className="grid gap-6 lg:grid-cols-2 lg:items-start">
            <div className="min-w-0">
              <AgoreCodeWindow
                ariaLabel={isZh ? 'base 与 matrix 配置片段' : 'base and matrix snippet'}
                title="eval.yaml"
                tabs={[{ id: 'matrix', label: 'eval.yaml', code: MATRIX_YAML, body: await highlightCode(MATRIX_YAML, 'yaml') }]}
              />
            </div>
            <div className="brand-card min-w-0 p-5 sm:p-6">
              <p className="font-mono text-[13px] text-muted-foreground">
                base: agent=solver <span className="mx-1.5 text-brand-periwinkle" aria-hidden="true">·</span> 2 × 2 = 4 cells
              </p>
              <div className="mt-4 grid grid-cols-[5.5rem_1fr_1fr] gap-2">
                <span aria-hidden className="block" />
                {['skill=none', 'skill=pdf'].map((col) => (
                  <span key={col} className="pb-1 text-center font-mono text-[13px] font-medium text-brand-periwinkle-ink dark:text-brand-periwinkle">
                    {col}
                    {col === 'skill=none' ? (
                      <span className="ml-1.5 border border-border px-1 py-0.5 text-[13px] font-normal text-muted-foreground">
                        {isZh ? '基线' : 'baseline'}
                      </span>
                    ) : null}
                  </span>
                ))}
                {[
                  {
                    row: 'model=mini',
                    cells: [
                      ['mini / none', 'pass_rate · cost · latency', false],
                      ['mini / pdf', isZh ? 'vs none 增量对比' : 'delta vs none', true],
                    ] as [string, string, boolean][],
                  },
                  {
                    row: 'model=fast',
                    cells: [
                      ['fast / none', 'pass_rate · cost · latency', false],
                      ['fast / pdf', isZh ? 'vs none 增量对比' : 'delta vs none', true],
                    ] as [string, string, boolean][],
                  },
                ].map((line) => (
                  <MatrixRow key={line.row} row={line.row} cells={line.cells} />
                ))}
              </div>
            </div>
          </div>
          <div className="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {[
              {
                icon: Bot,
                title: 'Agent',
                body: isZh ? '内置循环或外部 CLI，被测保持黑盒。' : 'Built-in loop or external CLI, kept black-box.',
              },
              {
                icon: Cpu,
                title: 'Model',
                body: isZh ? '横向对比多模型，支持裸模型基线。' : 'Compare models directly or behind an agent.',
              },
              {
                icon: Package,
                title: 'Skill',
                body: isZh ? '配合 none 基线，验证新旧 Skill 增益。' : 'Measure Skill lift against a none baseline.',
              },
              {
                icon: Cable,
                title: 'MCP',
                body: isZh ? '对比不同 MCP Server 的调用表现与耗时。' : 'Compare MCP tool accuracy and latency.',
              },
            ].map((item) => (
              <div key={item.title} className="brand-card group p-5">
                <span className="block w-fit text-brand-periwinkle-ink dark:text-brand-periwinkle [&_svg]:size-4.5">
                  <item.icon />
                </span>
                <h3 className="mt-3 text-[15px] font-semibold">{item.title}</h3>
                <p className="mt-1 text-[14px] leading-6 text-muted-foreground">{item.body}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      {/* 03 · Scoring */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 flex flex-wrap items-end justify-between gap-6">
            <div className="max-w-2xl">
              <p className="eyebrow">{isZh ? '评分与稳健度' : 'SCORING'}</p>
              <h2 className="mt-3 text-3xl tracking-tight">
                {isZh ? '确定性优先，按需模型评审' : 'Deterministic first, LLM judge when needed'}
              </h2>
              <p className="lede mt-3">
                {isZh
                  ? '结构化输出零成本秒判，开放任务按 rubric 评分并多次采样。'
                  : 'Zero-cost deterministic checks by default; rubric-based llm_judge and trials when needed.'}
              </p>
            </div>
            <Link
              href={href('/docs/reference/drivers-and-scorers')}
              className="inline-flex items-center gap-1.5 border-b border-brand-periwinkle/50 pb-1 text-[15px] font-medium text-brand-periwinkle-ink transition-colors hover:border-brand-periwinkle hover:text-foreground dark:text-brand-periwinkle"
            >
              {isZh ? '评分器与指标参考' : 'Scorers & metrics reference'}
              <ArrowRight className="size-4" />
            </Link>
          </div>

          <div className="brand-card overflow-hidden">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-5 py-3">
              <p className="font-mono text-[13px] text-muted-foreground">
                case: remember-value <span className="mx-1.5 text-border" aria-hidden="true">|</span> trials=3
              </p>
              <span className="inline-flex items-center gap-2">
                <span className="font-mono text-[13px] text-muted-foreground">{isZh ? '示例判分' : 'Sample trace'}</span>
                <span className="border border-brand-periwinkle/40 bg-brand-periwinkle-soft px-2 py-0.5 font-mono text-[13px] font-semibold text-brand-periwinkle-ink dark:bg-brand-periwinkle/15 dark:text-brand-periwinkle">
                  PASSED
                </span>
              </span>
            </div>
            <div className="divide-y divide-border">
              <div className="grid items-center gap-x-6 gap-y-2 px-5 py-4 md:grid-cols-[13rem_minmax(0,1fr)_auto]">
                <p className="flex flex-wrap items-center gap-1.5 font-mono text-[14px] font-semibold whitespace-nowrap text-foreground">
                  trajectory
                  <span className="ml-1 whitespace-nowrap border border-border px-1.5 py-0.5 text-[13px] font-normal text-muted-foreground">in_order</span>
                </p>
                <p className="min-w-0 break-all font-mono text-[14px] text-muted-foreground">
                  mcp:memory/set_value → mcp:memory/get_value
                </p>
                <p className="font-mono text-[14px] font-medium whitespace-nowrap text-brand-periwinkle-ink dark:text-brand-periwinkle">PASS · $0</p>
              </div>
              <div className="grid items-center gap-x-6 gap-y-2 px-5 py-4 md:grid-cols-[13rem_minmax(0,1fr)_auto]">
                <p className="flex flex-wrap items-center gap-1.5 font-mono text-[14px] font-semibold whitespace-nowrap text-foreground">
                  file<span className="mx-1 text-muted-foreground">+</span>contains
                </p>
                <p className="min-w-0 break-all font-mono text-[14px] text-muted-foreground">
                  .agore-eval/skills/pdf/SKILL.md · &quot;kept&quot;
                </p>
                <p className="font-mono text-[14px] font-medium whitespace-nowrap text-brand-periwinkle-ink dark:text-brand-periwinkle">PASS · $0</p>
              </div>
              <div className="grid items-center gap-x-6 gap-y-2 px-5 py-4 md:grid-cols-[13rem_minmax(0,1fr)_auto]">
                <p className="flex flex-wrap items-center gap-1.5 font-mono text-[14px] font-semibold whitespace-nowrap text-foreground">
                  llm_judge
                  <span className="ml-1 whitespace-nowrap border border-border px-1.5 py-0.5 text-[13px] font-normal text-muted-foreground">samples=3</span>
                </p>
                <div className="min-w-0">
                  <p className="font-mono text-[14px] text-muted-foreground">rubric: answer-completeness</p>
                  <div className="mt-2 h-1 w-full max-w-md overflow-hidden bg-muted" aria-hidden="true">
                    <div className="h-full bg-brand-periwinkle" style={{ width: '92%' }} />
                  </div>
                </div>
                <p className="font-mono text-[14px] font-medium whitespace-nowrap text-foreground">0.92 / 1.0</p>
              </div>
            </div>
            <div className="flex flex-wrap gap-x-6 gap-y-1 border-t border-border bg-muted/40 px-5 py-3 font-mono text-[13px] text-muted-foreground tabular-nums">
              <span>trials=3</span>
              <span>pass@3 100.0%</span>
              <span>pass^3 66.7%</span>
              <span>mean_score 92.0</span>
            </div>
          </div>

          <div className="mt-8 grid gap-6 md:grid-cols-3">
            <div>
              <h3 className="text-[15px] font-semibold">{isZh ? '确定性评分器' : 'Deterministic'}</h3>
              <p className="mt-1.5 font-mono text-[13px] leading-6 text-muted-foreground">exact · contains · regex · file · trajectory · command</p>
            </div>
            <div>
              <h3 className="text-[15px] font-semibold">{isZh ? '模型评审' : 'Model judge'}</h3>
              <p className="mt-1.5 font-mono text-[13px] leading-6 text-muted-foreground">
                {isZh ? 'llm_judge 按 rubric 打分并附理由' : 'llm_judge scores open outputs with rubric and rationale'}
              </p>
            </div>
            <div>
              <h3 className="text-[15px] font-semibold">{isZh ? '多次采样' : 'Repeated trials'}</h3>
              <p className="mt-1.5 font-mono text-[13px] leading-6 text-muted-foreground">
                {isZh ? 'trials 自动统计 pass@k、pass^k、成本与耗时' : 'trials reports pass@k, pass^k, cost, and latency'}
              </p>
            </div>
          </div>
        </div>
      </section>

      {/* Bottom navigation */}
      <section className="border-t border-border">
        <div className="mx-auto grid w-full max-w-6xl gap-4 px-6 py-16 md:grid-cols-2">
          <Link href={href('/recording')} className="brand-card group flex items-start justify-between gap-4 p-6">
            <div>
              <p className="font-mono text-[13px] tracking-[0.08em] text-muted-foreground uppercase">
                {isZh ? '下一步' : 'NEXT'}
              </p>
              <h3 className="mt-2 text-xl font-semibold">{isZh ? '流量录制' : 'Recording'}</h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh ? '黑盒记录全过程，离线零成本重评。' : 'Record traffic at the boundary and re-score offline.'}
              </p>
            </div>
            <ArrowRight className="mt-1 size-5 shrink-0 text-brand-periwinkle-ink transition-transform duration-200 group-hover:translate-x-1 dark:text-brand-periwinkle" />
          </Link>
          <Link href={href('/docs/reference/benchmark-config')} className="brand-card group flex items-start justify-between gap-4 p-6">
            <div>
              <p className="font-mono text-[13px] tracking-[0.08em] text-muted-foreground uppercase">
                {isZh ? '深入参考' : 'REFERENCE'}
              </p>
              <h3 className="mt-2 text-xl font-semibold">
                {isZh ? 'Benchmark 与 Evaluation 配置' : 'Benchmark & Evaluation Config'}
              </h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh ? '完整字段定义与组合规则。' : 'Full schema definitions and matrix rules.'}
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

function MatrixRow({ row, cells }: { row: string; cells: [string, string, boolean][] }) {
  return (
    <>
      <span className="flex items-center font-mono text-[13px] font-medium text-brand-periwinkle-ink dark:text-brand-periwinkle">
        {row}
      </span>
      {cells.map(([label, note, highlight]) => (
        <span
          key={label}
          className={[
            'block border px-3 py-3',
            highlight
              ? 'border-brand-periwinkle/60 bg-brand-periwinkle-soft/60 dark:bg-brand-periwinkle/10'
              : 'border-border bg-background',
          ].join(' ')}
        >
          <span className="block font-mono text-[13px] font-semibold text-foreground">{label}</span>
          <span className="mt-1 block font-mono text-[13px] text-muted-foreground">{note}</span>
        </span>
      ))}
    </>
  );
}
