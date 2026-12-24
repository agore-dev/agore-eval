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
import type { Metadata } from 'next';

const btnPrimary =
  'inline-flex h-11 items-center rounded-none border border-primary bg-primary px-6 text-[15px] font-semibold whitespace-nowrap text-primary-foreground shadow-[0_1px_2px_rgba(17,19,24,0.08)] transition-[transform,box-shadow,background-color] hover:-translate-y-0.5 hover:bg-primary/90 hover:shadow-[0_12px_28px_-16px_rgba(76,70,182,0.6)] active:translate-y-0 active:shadow-[0_1px_2px_rgba(17,19,24,0.08)]';

const btnOutline =
  'inline-flex h-11 items-center rounded-none border border-foreground/20 bg-card px-6 text-[15px] font-medium whitespace-nowrap text-foreground transition-[border-color,background-color] hover:border-brand-periwinkle hover:bg-brand-periwinkle-soft/40';

const BENCHMARK_YAML = `# benchmark.yaml（怎么考） — 来自仓库 examples/tiny-mmlu
name: tiny-mmlu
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

const EVAL_YAML = `# eval.yaml（考谁） — 来自仓库 examples/tiny-mmlu
name: tiny-mmlu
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

export async function generateMetadata(props: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await props.params;
  return {
    title: lang === 'zh' ? '评估' : 'Evaluate',
    description:
      lang === 'zh'
        ? '写一次题目，横向对比所有 Agent、模型与工具。'
        : 'Write your benchmark once. Compare any agent, model, or tool.',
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

  return (
    <main className="flex flex-1 flex-col">
      {/* Hero */}
      <section className="relative overflow-hidden border-b border-border">
        <div className="surface-grid pointer-events-none absolute inset-0 opacity-45 [mask-image:linear-gradient(to_bottom,black,transparent_92%)]" aria-hidden="true" />
        <div className="relative z-10 mx-auto flex w-full max-w-4xl flex-col items-center px-6 pt-20 pb-16 text-center md:pt-24">
          <div className="inline-flex items-center gap-2 rounded-full border border-brand-periwinkle/25 bg-brand-periwinkle-soft/60 px-4 py-1.5 text-[14px] font-medium text-brand-periwinkle-ink">
            <span className="size-1.5 shrink-0 rounded-full bg-brand-periwinkle" aria-hidden="true" />
            {isZh ? '评估' : 'EVALUATE'}
          </div>
          <h1 className="mt-6 text-4xl md:text-6xl">
            {isZh
              ? '写一次题目，横向对比所有 Agent、模型与工具。'
              : 'Write your benchmark once. Compare any agent, model, or tool.'}
          </h1>
          <p className="mt-6 max-w-2xl text-[18px] leading-[1.75] text-muted-foreground">
            {isZh
              ? '换一个模型就复制一遍脚本，最后谁也说不清用的是不是同一把尺子。Agore Eval 把“怎么考”和“考谁”拆成两份清晰的 YAML，让你不改一行被测代码，直接跑出可复现的对比矩阵。'
              : 'Copying test scripts every time you swap a model makes comparisons meaningless. Agore Eval separates what you test from who you test into two clean YAML files—giving you reproducible matrices without touching target code.'}
          </p>
          <div className="mt-10 flex flex-col items-center gap-3 sm:flex-row">
            <Link href={href('/quickstart')} className={btnPrimary}>
              {isZh ? '五分钟上手' : 'Quickstart'}
              <ArrowRight className="ml-2 size-4" />
            </Link>
            <Link href={href('/docs/reference/evaluation-config')} className={btnOutline}>
              {isZh ? '查看配置参考' : 'Config reference'}
            </Link>
          </div>
        </div>
      </section>

      {/* 01 · Two-file design */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '双配置解耦' : 'TWO-FILE DESIGN'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '题目归题目，被测对象归被测对象。' : 'Keep the yardstick separate from what you measure.'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '同一套考题，既可以拿来测完整 Agent，也可以直接测裸模型，或者对比挂上不同 Skill 与 MCP 之后的差距——题目和判分标准一行都不用改。'
                : 'Run the exact same benchmark against a full agent, a raw model, or different Skill and MCP combinations—without rewriting a single case or scorer.'}
            </p>
          </div>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="brand-card p-6">
              <span className="flex size-10 items-center justify-center border border-brand-periwinkle/30 bg-brand-periwinkle-soft text-brand-periwinkle-ink">
                <FileText className="size-4.5" />
              </span>
              <h3 className="mt-4 text-lg font-semibold">benchmark.yaml</h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh
                  ? '定义题目、外部数据集、答案抽取方式和评分规则。用 benchmark sync 锁定数据版本后，半年后再跑依然是同一把尺子。'
                  : 'Declares cases, external datasets, answer extraction, and scorers. Lock dataset versions with benchmark sync so runs stay comparable months later.'}
              </p>
            </div>
            <div className="brand-card p-6">
              <span className="flex size-10 items-center justify-center border border-brand-periwinkle/30 bg-brand-periwinkle-soft text-brand-periwinkle-ink">
                <Users className="size-4.5" />
              </span>
              <h3 className="mt-4 text-lg font-semibold">eval.yaml</h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh
                  ? '声明要对比的 Agent、模型、Skill 和 MCP。用 base 固定公共条件，用 matrix 展开你想横向对比的变量。'
                  : 'Declares the agents, models, Skills, and MCP servers under test. Pin shared settings in base and fan out variables in matrix.'}
              </p>
            </div>
          </div>
          <div className="mt-6">
            <AgoreCodeWindow
              ariaLabel={isZh ? 'benchmark.yaml 与 eval.yaml 精简示例' : 'Trimmed benchmark.yaml and eval.yaml examples'}
              tabs={[
                { id: 'benchmark', label: 'benchmark.yaml', code: BENCHMARK_YAML },
                { id: 'eval', label: 'eval.yaml', code: EVAL_YAML },
              ]}
            />
          </div>
        </div>
      </section>

      {/* 02 · Comparison matrix */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '多维矩阵' : 'COMPARISON MATRIX'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '想比什么，就在矩阵里展开什么。' : 'Expand only the dimensions you want to compare.'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '不需要写胶水代码去遍历排列组合。声明好维度，框架自动按你配置的组合推导执行路径，并汇总成同一张对比表。'
                : 'No glue scripts to loop over combinations. Declare your dimensions and let the runner derive the execution path and tabulate every cell side by side.'}
            </p>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {[
              {
                icon: Bot,
                title: 'Agent',
                body: isZh
                  ? '接入内置循环或外部 CLI Agent，不要求被测程序引入任何 SDK。'
                  : 'Run built-in loops or external CLI agents without adding an SDK.',
              },
              {
                icon: Cpu,
                title: 'Model',
                body: isZh
                  ? '横向对比不同模型，也可以不接 Agent 直接对裸模型做基准测试。'
                  : 'Compare models inside an agent or benchmark raw models directly.',
              },
              {
                icon: Package,
                title: 'Skill',
                body: isZh
                  ? '挂上新旧版本 Skill，配合空白对照（none）一眼看出到底有没有提分。'
                  : 'Mount Skill directories alongside a none baseline to measure real lift.',
              },
              {
                icon: Cable,
                title: 'MCP',
                body: isZh
                  ? '对比接入不同 MCP Server 后，Agent 的工具调用成功率与耗时变化。'
                  : 'Measure how different MCP servers affect task success, latency, and cost.',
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

          {/* Light matrix schematic: labels come from the real matrix snippet in the docs */}
          <div className="brand-card mt-6 p-6 sm:p-8">
            <p className="font-mono text-[13px] tracking-[0.08em] text-muted-foreground uppercase">
              {isZh ? 'matrix 展开示意' : 'Matrix expansion'}
            </p>
            <div className="mt-5 overflow-x-auto">
              <div className="mx-auto grid min-w-[560px] max-w-3xl grid-cols-[7rem_repeat(2,1fr)] gap-2">
                <span aria-hidden className="flex items-end pb-2 font-mono text-[13px] text-muted-foreground">
                  base · agent=solver
                </span>
                {['skill=none', 'skill=pdf'].map((col) => (
                  <span key={col} className="pb-2 text-center font-mono text-[13px] font-medium text-brand-periwinkle-ink dark:text-brand-periwinkle">
                    {col}
                  </span>
                ))}
                {['model=mini', 'model=fast'].map((row) => (
                  <FragmentRow key={row} row={row} isZh={isZh} />
                ))}
              </div>
            </div>
            <p className="mt-5 text-[15px] leading-7 text-muted-foreground">
              {isZh
                ? '在 eval.yaml 里用 base 固定公共条件、用 matrix 列出变量，框架自动把每个组合展开成一个 Cell，报告按 Cell 并排汇总。'
                : 'Pin shared settings in base and list variables in matrix; the runner expands every combination into a Cell and tabulates results side by side.'}
            </p>
          </div>
        </div>
      </section>

      {/* 03 · Scorers & metrics */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 flex flex-wrap items-end justify-between gap-6">
            <div className="max-w-2xl">
              <p className="eyebrow">{isZh ? '评分与指标' : 'SCORERS & METRICS'}</p>
              <h2 className="mt-3 text-3xl tracking-tight">
                {isZh ? '能用规则算清楚的，绝不花一分额外 Token。' : 'Use deterministic checks first; reserve LLM judges for nuance.'}
              </h2>
              <p className="lede mt-3">
                {isZh
                  ? '优先用确定性评分器拿到零成本、完全可复现的结果；遇到开放式回答，再引入 llm_judge 做辅助评分，并结合多次重复（trials）看稳健度。'
                  : 'Start with zero-token deterministic scorers for repeatable grading, layer in llm_judge for open-ended outputs, and use trials to measure consistency.'}
              </p>
            </div>
            <Link
              href={href('/docs/reference/drivers-and-scorers')}
              className="inline-flex items-center gap-1.5 border-b border-brand-periwinkle/50 pb-1 text-[15px] font-medium text-brand-periwinkle-ink transition-colors hover:border-brand-periwinkle hover:text-foreground dark:text-brand-periwinkle"
            >
              {isZh ? '查看全部内置评分器与指标' : 'See all built-in scorers and metrics'}
              <ArrowRight className="size-4" />
            </Link>
          </div>
          <div className="grid gap-4 md:grid-cols-3">
            {[
              {
                icon: CheckCheck,
                tag: isZh ? '零额外 Token' : 'ZERO EXTRA TOKENS',
                title: isZh ? '确定性评分器' : 'Deterministic scorers',
                body: isZh
                  ? '覆盖精确匹配、子串、正则、脚本检查等场景，零额外 Token 成本，结果每次一致。'
                  : 'Exact, substring, regex, and script checks with zero extra token cost and repeatable outcomes.',
              },
              {
                icon: Scale,
                tag: 'llm_judge',
                title: isZh ? 'LLM 裁判' : 'LLM judge',
                body: isZh
                  ? '面向开放问答或代码评审等难以靠正则判断的任务，按你给出的评分标准打分并附理由。'
                  : 'Grades open-ended answers against your rubric with structured rationale when rules aren\'t enough.',
              },
              {
                icon: Repeat,
                tag: isZh ? '多次重复' : 'TRIALS',
                title: isZh ? '多次重复与稳健指标' : 'Trials & robust metrics',
                body: isZh
                  ? '支持设置 trials 多次运行，自动汇总 pass@k、pass^k、成本与耗时，避免把一次运气当能力。'
                  : 'Run multiple trials and roll up pass@k, pass^k, cost, and latency so luck isn\'t mistaken for capability.',
              },
            ].map((item) => (
              <div key={item.tag} className="brand-card p-6">
                <span className="flex size-10 items-center justify-center border border-brand-periwinkle/30 bg-brand-periwinkle-soft text-brand-periwinkle-ink">
                  <item.icon className="size-4.5" />
                </span>
                <p className="mt-4 font-mono text-[13px] font-medium tracking-[0.08em] text-brand-periwinkle-ink uppercase dark:text-brand-periwinkle">
                  {item.tag}
                </p>
                <h3 className="mt-1.5 text-lg font-semibold">{item.title}</h3>
                <p className="mt-2 text-[15px] leading-7 text-muted-foreground">{item.body}</p>
              </div>
            ))}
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
              <h3 className="mt-2 text-xl font-semibold">
                {isZh ? '流量录制' : 'Recording'}
              </h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh
                  ? '黑盒记录全过程，改完评分标准后零成本重评。'
                  : 'Record everything black-box, then re-score for free after changing the rubric.'}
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
                {isZh ? 'Benchmark 与 Evaluation 配置' : 'Benchmark & Evaluation config'}
              </h3>
              <p className="mt-2 text-[15px] leading-7 text-muted-foreground">
                {isZh
                  ? '查看完整字段定义与组合规则。'
                  : 'Full field definitions and combination rules.'}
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

function FragmentRow({ row, isZh }: { row: string; isZh: boolean }) {
  return (
    <>
      <span className="flex items-center font-mono text-[13px] font-medium text-brand-periwinkle-ink dark:text-brand-periwinkle">
        {row}
      </span>
      {['skill=none', 'skill=pdf'].map((col) => (
        <span
          key={col}
          className="flex items-center gap-2 border border-border bg-background px-3 py-2.5 font-mono text-[13px] text-foreground/80"
        >
          <span className="size-1.5 shrink-0 rounded-full bg-brand-periwinkle" aria-hidden="true" />
          {isZh ? '组合 Cell' : 'Cell'} · {row} {col}
        </span>
      ))}
    </>
  );
}
