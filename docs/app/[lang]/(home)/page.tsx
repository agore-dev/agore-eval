import Link from 'next/link';
import {
  ArrowRight,
  Cable,
  Check,
  ChevronRight,
  Cpu,
  Gauge,
  GitBranch,
  RefreshCw,
  Scale,
} from 'lucide-react';
import { NumberTicker } from '@/components/magicui/number-ticker';
import { FlowAnimation } from '@/components/landing/flow-animation';
import { BoundaryAnimation } from '@/components/landing/boundary-animation';
import { AgoreLiveTerminal } from '@/components/agore/agore-live-terminal';
import { AgoreFooter } from '@/components/agore/agore-footer';
import { TactileCard } from '@/components/motion/tactile';
import type { Metadata } from 'next';

export async function generateMetadata(props: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await props.params;
  return {
    title:
      lang === 'zh'
        ? 'Agore Eval：无侵入 Agent 评测框架'
        : 'Agore Eval — non-intrusive agent evaluation',
    description:
      lang === 'zh'
        ? '用可复用 Benchmark 把 Agent、Model、Skill 与 MCP 组成矩阵逐格运行，产出可复现、可比较的评测报告。'
        : 'Run agents, models, skills and MCP servers as a matrix over reusable benchmarks and get reproducible, comparable reports.',
    alternates: {
      canonical: `/${lang}`,
      languages: {
        en: '/en',
        zh: '/zh',
        'x-default': '/en',
      },
    },
  };
}

const btnPrimary =
  'inline-flex h-11 items-center rounded-none border border-primary bg-primary px-6 text-[15px] font-semibold whitespace-nowrap text-primary-foreground shadow-[0_1px_2px_rgba(17,19,24,0.08)] transition-[transform,box-shadow,background-color] hover:-translate-y-0.5 hover:bg-primary/90 hover:shadow-[0_12px_28px_-16px_rgba(76,70,182,0.6)] active:translate-y-0 active:shadow-[0_1px_2px_rgba(17,19,24,0.08)]';

const btnOutline =
  'inline-flex h-11 items-center rounded-none border border-foreground/20 bg-card px-6 text-[15px] font-medium whitespace-nowrap text-foreground transition-[border-color,background-color] hover:border-brand-periwinkle hover:bg-brand-periwinkle-soft/40';

export default async function HomePage({ params }: PageProps<'/[lang]'>) {
  const { lang } = await params;
  const isZh = lang === 'zh';
  const href = (path: string) => `/${lang}${path}`;

  const stats = [
    { value: 4, label: isZh ? '个可组合维度' : 'composable axes', hint: 'agent × model × skill × mcp' },
    { value: 6, label: isZh ? '个内置评分器' : 'built-in scorers', hint: 'deterministic + LLM' },
    { value: 2, label: isZh ? '种 Agent 执行路径' : 'agent paths', hint: 'session × process' },
    { value: 1, label: isZh ? '个可执行文件' : 'single binary', hint: 'no python runtime' },
  ];

  const problems = [
    {
      icon: RefreshCw,
      title: isZh ? '结果难以复现' : 'Results are hard to reproduce',
      body: isZh
        ? '数据漂移与隐藏的配置差异，让两次运行的分数不可比较。'
        : 'Data drift and hidden config differences make scores from two runs incomparable.',
    },
    {
      icon: Cable,
      title: isZh ? '接入成本高' : 'Integration is costly',
      body: isZh
        ? '埋点式评测要求修改被测代码，评测对象因此失真。'
        : 'Instrumented evaluation requires touching the code under test, distorting the subject itself.',
    },
    {
      icon: Scale,
      title: isZh ? '比较无从下手' : 'Comparison is unwieldy',
      body: isZh
        ? '多组被测组合全靠手工拼表，条件一多结论就容易失真。'
        : 'Comparing many subject combinations depends on manual bookkeeping that breaks easily.',
    },
  ];

  const features = [
    {
      icon: Cpu,
      title: isZh ? '单二进制' : 'Single binary',
      body: isZh ? '以单个 Go 可执行文件交付，无需 Python 运行时。' : 'A single Go binary, no Python runtime.',
    },
    {
      icon: Gauge,
      title: isZh ? '可复现' : 'Reproducible',
      body: isZh
        ? '数据或配置的任何变化都会被发现。结果可导出为 JSON 报告，便于自动化校验。'
        : 'Data or config drift is caught before you compare. Results export to JSON for automated checks.',
    },
    {
      icon: GitBranch,
      title: isZh ? 'CI 友好' : 'CI friendly',
      body: isZh
        ? '稳定的退出码与 JUnit 报告。是否阻塞合并，由团队自行决定。'
        : 'Stable exit codes and JUnit output. Whether a failure blocks the merge is your call.',
    },
  ];

  return (
    <main className="flex flex-1 flex-col">
      {/* Hero: warm paper, measured periwinkle signal, charcoal evidence window */}
      <section className="relative overflow-hidden border-b border-border">
        <div className="surface-grid pointer-events-none absolute inset-0 opacity-45 [mask-image:linear-gradient(to_bottom,black,transparent_92%)]" aria-hidden="true" />
        <div className="relative z-10 mx-auto flex w-full max-w-4xl flex-col items-center px-6 pt-20 pb-16 text-center md:pt-24">
          <div className="group inline-flex max-w-full items-center gap-2 border border-border bg-card py-1 pr-3 pl-1 text-[14px] text-muted-foreground shadow-[0_1px_2px_rgba(17,19,24,0.03)]">
            <span className="bg-brand-periwinkle-soft px-2 py-0.5 text-[13px] font-semibold tracking-wide text-brand-periwinkle-ink uppercase">
              {isZh ? '黑盒 · 可复现 · 可比较' : 'Black-box · Reproducible · Comparable'}
            </span>
            <ChevronRight className="size-3.5 shrink-0 transition-transform duration-300 ease-in-out group-hover:translate-x-0.5 motion-reduce:transition-none" aria-hidden="true" />
          </div>

          <h1 className="mt-6 text-4xl md:text-6xl">
            {isZh ? (
              <>
                <span className="text-brand-periwinkle-ink dark:text-brand-periwinkle">无侵入式</span>
                <br />
                Agent 评测框架
              </>
            ) : (
              <>
                The{' '}
                <span className="text-brand-periwinkle-ink dark:text-brand-periwinkle">non-intrusive</span>
                <br />
                agent evaluation framework
              </>
            )}
          </h1>

          <p className="lede mt-6">
            {isZh
              ? '一个 CLI，即可对 Agent、Model、Skill 与 MCP 做可复现、可比较的评测。不改被测代码，不接 SDK。'
              : 'One CLI to evaluate agents, models, skills, and MCP servers — no code changes, no SDK.'}
          </p>

          <div className="mt-10 flex flex-col items-center gap-3 sm:flex-row">
            <Link href={href('/docs/quickstart')} className={btnPrimary}>
              {isZh ? '快速开始' : 'Quickstart'}
              <ArrowRight className="ml-2 size-4" />
            </Link>
            <Link href={href('/docs')} className={btnOutline}>
              {isZh ? '查看文档' : 'Read the docs'}
            </Link>
          </div>

          <figure className="mt-14 w-full max-w-3xl">
            {/* Live terminal: eval loop, real TUI output shape from the demo run */}
            <AgoreLiveTerminal
              command="agore-eval eval eval.yaml --limit 3"
              title="tiny-mmlu — zsh"
              accent="#8a8ff0"
              accentInk="#4c46b6"
              accentBright="#b9bcff"
              rows={[
                { label: 'benchmark', state: 'tiny-mmlu (limit 3)' },
                { label: 'status', state: '✓ completed in 2s' },
                { label: 'results', state: '✓ 3 · ✗ 0' },
                { label: 'progress', state: '3/3' },
              ]}
              summary="pass_rate 100.0% · latency 2s"
            />
            <figcaption className="mt-3 text-[13px] text-muted-foreground">
              {isZh ? '真实运行的输出形态：inspect → eval → report' : 'The shape of a real run: inspect → eval → report'}
            </figcaption>
          </figure>
        </div>
      </section>

      {/* Stats row */}
      <section className="border-t border-border">
        <div className="mx-auto grid w-full max-w-6xl grid-cols-2 gap-4 px-6 py-16 md:grid-cols-4">
          {stats.map((stat) => (
            <div key={stat.label} className="brand-card px-5 py-6">
              <span className="font-display text-3xl font-bold tracking-[-0.04em] text-brand-periwinkle-ink dark:text-brand-periwinkle md:text-[2.1rem]">
                <NumberTicker value={stat.value} />
              </span>
              <p className="mt-1.5 text-[15px] font-medium text-foreground/85">{stat.label}</p>
              <p className="mt-1 font-mono text-[13px] tracking-[0.04em] text-muted-foreground">{stat.hint}</p>
            </div>
          ))}
        </div>
      </section>

      {/* Problem */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '现状困境' : 'The problem'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '评测为什么难' : 'Why evaluation is hard'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? '评测 Agent 或模型时，最常见的三种困境。'
                : 'The three most common difficulties when evaluating agents and models.'}
            </p>
          </div>
          <div className="grid gap-4 md:grid-cols-3">
            {problems.map((item) => (
              <TactileCard key={item.title} className="brand-card group p-6">
                <span className="flex size-10 items-center justify-center border border-brand-periwinkle/30 bg-brand-periwinkle-soft text-brand-periwinkle-ink transition-transform duration-200 group-hover:-translate-y-0.5">
                  <item.icon className="size-4.5" />
                </span>
                <h3 className="mt-4 text-lg font-semibold">{item.title}</h3>
                <p className="mt-2 text-[15px] leading-7 text-muted-foreground">{item.body}</p>
              </TactileCard>
            ))}
          </div>
        </div>
      </section>

      {/* How it works */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '工作方式' : 'How it works'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '两份配置，一次执行' : 'Two configs, one run'}
            </h2>
            <p className="lede mt-3">
              {isZh
                ? 'Benchmark 声明题目与判分规则，Evaluation 声明被测对象与对比矩阵。换一批模型或 Agent，题目和判分一行不用改。'
                : 'A Benchmark declares what to ask and how to grade. An Evaluation declares the subjects and the combinations to compare. Change the subjects, and the benchmark stays unchanged.'}
            </p>
          </div>
          <div className="brand-card p-4 sm:p-6">
            <FlowAnimation lang={isZh ? 'zh' : 'en'} />
          </div>
          <div className="mt-8 flex flex-wrap gap-3">
            {[
              { label: isZh ? '编写 Benchmark' : 'Write a benchmark', href: '/docs/guides/authoring-benchmarks' },
              { label: isZh ? '评测 Agent 与模型' : 'Evaluate agents & models', href: '/docs/guides/evaluate-agents-models' },
              { label: isZh ? '评测 Skill 与 MCP' : 'Evaluate skills & MCP', href: '/docs/guides/evaluate-skills-mcp' },
              { label: isZh ? '评分器与指标' : 'Scorers & metrics', href: '/docs/guides/scorers-and-metrics' },
              { label: isZh ? '接入 CI 门禁' : 'CI PR gates', href: '/docs/guides/ci-integration' },
            ].map((chip) => (
              <Link
                key={chip.href}
                href={href(chip.href)}
                className="rounded-none border border-border bg-card px-4 py-2 text-[15px] text-muted-foreground transition-[border-color,color] hover:border-brand-periwinkle hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus-ring)]"
              >
                {chip.label}
              </Link>
            ))}
          </div>
        </div>
      </section>

      {/* Evidence */}
      <section className="border-t border-border">
        <div className="mx-auto grid w-full max-w-6xl gap-12 px-6 py-20 md:grid-cols-2 md:items-center">
          <div>
            <p className="eyebrow">{isZh ? '证据链' : 'Evidence'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '不侵入，也能看清全过程' : 'See everything without touching the code'}
            </h2>
            <p className="lede mt-4">
              {isZh
                ? '评测全程只观察 Agent 的对外表现：对话、产出文件、耗时与成本都成为判分证据，内部实现无需任何配合。'
                : 'Evaluation only watches what the agent exposes: conversations, output files, latency, and cost — all become grading evidence. The internals stay untouched.'}
            </p>
            <ul className="mt-6 space-y-3 text-[15px] leading-7">
              {[
                isZh ? '每一轮对话与每一次工具调用都有记录，可回溯、可审计。' : 'Every turn and every tool call is recorded, traceable and auditable.',
                isZh ? 'Agent 产出的文件本身就是判分依据，无需解析日志。' : 'Files produced by the agent are grading evidence on their own, without log parsing.',
                isZh ? '每次执行都有完整录制，结果存疑时随时回放复核。' : 'Every run is fully recorded. Replay any run whenever a result looks suspicious.',
                isZh ? '评测的成本与耗时自动统计，无需手工对账。' : 'Cost and latency are tracked automatically, without manual accounting.',
              ].map((item) => (
                <li key={item} className="flex items-start gap-2">
                  <Check className="mt-1 size-4 shrink-0 text-brand-periwinkle-ink dark:text-brand-periwinkle" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>
          <div className="brand-card p-4 sm:p-6">
            <BoundaryAnimation lang={isZh ? 'zh' : 'en'} />
          </div>
        </div>
      </section>

      {/* Engineering */}
      <section className="border-t border-border">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            <p className="eyebrow">{isZh ? '工程特性' : 'Engineering'}</p>
            <h2 className="mt-3 text-3xl tracking-tight">
              {isZh ? '为工程流程而设计' : 'Built for engineering workflows'}
            </h2>
          </div>
          <div className="grid gap-4 md:grid-cols-3">
            {features.map((item) => (
              <TactileCard key={item.title} className="brand-card group p-6">
                <span className="flex size-10 items-center justify-center border border-brand-periwinkle/30 bg-brand-periwinkle-soft text-brand-periwinkle-ink transition-transform duration-200 group-hover:-translate-y-0.5">
                  <item.icon className="size-4.5" />
                </span>
                <h3 className="mt-4 text-lg font-semibold">{item.title}</h3>
                <p className="mt-2 text-[15px] leading-7 text-muted-foreground">{item.body}</p>
              </TactileCard>
            ))}
          </div>
        </div>
      </section>

      {/* Bottom CTA */}
      <section className="relative overflow-hidden border-t border-border">
        <div className="surface-grid pointer-events-none absolute inset-0 opacity-45 [mask-image:linear-gradient(to_bottom,black,transparent_92%)]" aria-hidden="true" />
        <div className="relative mx-auto flex w-full max-w-3xl flex-col items-center px-6 py-20 text-center">
          <p className="eyebrow">{isZh ? '开始评测' : 'Get started'}</p>
          <h2 className="mt-3 text-3xl tracking-tight">
            {isZh ? '开始第一次评测' : 'Ready to run your first eval?'}
          </h2>
          <p className="lede mt-3">
            {isZh
              ? '一分钟跑通零密钥示例，拿到第一份完整报告，再接上你自己的 Agent、Model、Skill 或 MCP。'
              : 'Start with a minimal Evaluation and get a complete report in about a minute — then plug in your own agent, model, skill, or MCP.'}
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <Link href={href('/docs/quickstart')} className={btnPrimary}>
              {isZh ? '快速开始' : 'Quickstart'}
            </Link>
            <Link href={href('/docs/reference/cli')} className={btnOutline}>
              {isZh ? 'CLI 参考' : 'CLI reference'}
            </Link>
          </div>
          <p className="mt-6 font-mono text-[13px] text-muted-foreground">
            {isZh ? 'Apache-2.0 · 单二进制 · 可自托管' : 'Apache-2.0 · single binary · self-hosted'}
          </p>
        </div>
      </section>

      {/* Shared registry footer; every colour comes from this site's tokens. */}
      <AgoreFooter
        productName="Agore Eval"
        productLabel="EVAL"
        homeHref={`/${lang}`}
        brandLabel={isZh ? 'Agore Eval 首页' : 'Agore Eval home'}
        tagline={
          isZh
            ? '无侵入、黑盒的 Agent 评测框架'
            : 'Non-intrusive, black-box agent evaluation'
        }
        note="Apache-2.0"
        columns={[
          {
            title: isZh ? '文档' : 'Docs',
            links: [
              { label: isZh ? '快速开始' : 'Quickstart', href: href('/docs/quickstart') },
              { label: isZh ? '文档概览' : 'Docs overview', href: href('/docs') },
              { label: isZh ? 'CLI 参考' : 'CLI reference', href: href('/docs/reference/cli') },
              { label: isZh ? '参与贡献' : 'Contributing', href: href('/docs/contributing/dev-setup') },
            ],
          },
          {
            title: isZh ? '生态' : 'Ecosystem',
            links: [
              {
                label: 'GitHub',
                href: 'https://github.com/agore-dev/agore-eval',
                external: true,
              },
              { label: 'Agore', href: `https://agore.dev/${lang}`, external: true },
              {
                label: 'Agore Skill',
                href: `https://skill.agore.dev/${lang}`,
                external: true,
              },
            ],
          },
        ]}
      />
    </main>
  );
}
