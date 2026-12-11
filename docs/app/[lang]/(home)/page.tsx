import Link from 'next/link';
import {
  ArrowRight,
  Cable,
  Check,
  Cpu,
  Gauge,
  GitBranch,
  RefreshCw,
  Scale,
  Sparkles,
} from 'lucide-react';
import { AnimatedGridPattern } from '@/components/magicui/animated-grid-pattern';
import { NumberTicker } from '@/components/magicui/number-ticker';
import { ShimmerButton } from '@/components/ui/shimmer-button';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { FlowAnimation } from '@/components/landing/flow-animation';
import { BoundaryAnimation } from '@/components/landing/boundary-animation';
import { LiveTerminal } from '@/components/live-terminal';
import { AgoreFooter } from '@/components/agore-footer';
import type { Metadata } from 'next';

export async function generateMetadata(props: {
  params: Promise<{ lang: string }>;
}): Promise<Metadata> {
  const { lang } = await props.params;
  return {
    title: 'agore-eval — 无侵入 Agent 评测框架',
    description:
      '用可复用 Benchmark 把 Agent、Model、Skill 与 MCP 组成矩阵逐格运行，产出可复现、可比较的评测报告。',
    alternates: {
      canonical: `/${lang}`,
      languages: {
        zh: `/${lang}`,
        'x-default': `/${lang}`,
      },
    },
  };
}

export default async function HomePage({ params }: PageProps<'/[lang]'>) {
  const { lang } = await params;
  const href = (path: string) => `/${lang}${path}`;

  const eyebrow = (label: string) => (
    <div className="mb-3 flex items-center gap-3 text-[11px] font-medium uppercase tracking-[0.3em] text-primary/80">
      <span className="h-px w-8 bg-primary/40" />
      {label}
    </div>
  );

  return (
    <main className="flex flex-1 flex-col">
      {/* Hero: full-bleed brand-night, live-terminal theme */}
      <section>
        <div className="relative overflow-hidden border-b border-white/8 bg-[#0a0f17] text-white">
          <AnimatedGridPattern
            className="text-white/[0.07]"
            maxOpacity={0.18}
            numSquares={40}
            width={52}
            height={52}
            duration={6}
          />
          <div className="pointer-events-none absolute -top-48 left-1/2 h-[420px] w-[760px] -translate-x-1/2 rounded-full bg-[radial-gradient(closest-side,rgba(138,143,240,0.24),rgba(138,143,240,0.04),transparent)]" />
          <div className="pointer-events-none absolute -right-40 top-1/3 size-[420px] rounded-full bg-[radial-gradient(closest-side,rgba(104,224,180,0.12),transparent)]" />
          {/* Giant wordmark, anchored left */}
          <div
            aria-hidden
            className="pointer-events-none absolute top-1/2 -left-10 hidden -translate-y-1/2 font-display text-[13rem] leading-none font-bold tracking-tighter text-brand-periwinkle/[0.06] select-none md:block"
          >
            EVAL
          </div>

          <div className="relative z-10 mx-auto flex max-w-3xl flex-col items-center px-6 pt-20 pb-14 text-center md:pt-24">
            <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-white/12 bg-white/[0.045] px-3 py-1 text-xs text-white/70 backdrop-blur">
              <Sparkles className="size-3.5 text-brand-periwinkle" />
              黑盒 · 可复现 · 可比较
            </div>

            <h1 className="text-4xl md:text-6xl">
              <span className="gradient-text">无侵入式</span>
              <br />
              Agent 评测框架
            </h1>

            <p className="mt-6 max-w-2xl text-pretty text-base leading-7 text-white/60 md:text-lg">
              一个 CLI，即可对 Agent、Model、Skill 与 MCP 做可复现、可比较的评测。不改被测代码，不接 SDK。
            </p>

            <div className="mt-10 flex flex-col items-center gap-3 sm:flex-row">
              <ShimmerButton
                className="h-11 px-6 text-sm font-medium text-white"
                background="linear-gradient(135deg, #5146b8, #7a7ee8)"
                shimmerColor="#e0e2ff"
                onClick={undefined}
              >
                <Link href={href('/docs/user/tutorials')} className="flex items-center gap-2">
                  从教程开始
                  <ArrowRight className="size-4" />
                </Link>
              </ShimmerButton>
              <Link
                href={href('/docs')}
                className="inline-flex h-11 items-center rounded-lg border border-white/15 bg-white/[0.03] px-6 text-sm font-medium text-white transition-colors hover:bg-white/[0.08]"
              >
                阅读文档
              </Link>
            </div>

            <figure className="mt-14 w-full max-w-2xl">
              {/* Live terminal: eval loop, real TUI output shape from the demo run */}
              <LiveTerminal
                command="agore-eval eval eval.yaml"
                title="first-eval — zsh"
                accent="#8a8ff0"
                accentInk="#5146b8"
                accentBright="#b9bcff"
                rows={[
                  { label: 'eval tiny-mmlu', state: '100 cases' },
                  { label: 'status', state: '✓ completed in 2s' },
                  { label: 'results', state: '✓ 3 · ✗ 0' },
                  { label: 'progress', state: '3/3' },
                ]}
                summary="pass_rate 100.0% · latency 2s"
              />
              <figcaption className="mt-2.5 text-xs text-white/50">
                真实运行的输出形态：inspect → eval → report
              </figcaption>
            </figure>
          </div>
        </div>

        {/* Stats row */}
        <div className="mx-auto grid max-w-6xl grid-cols-2 border-b md:grid-cols-4">
          {[
            { value: 4, label: '个可组合维度', hint: 'agent × model × skill × mcp' },
            { value: 6, label: '个内置评分器', hint: 'deterministic + LLM' },
            { value: 2, label: '种 Agent 执行路径', hint: 'session × process' },
            { value: 1, label: '个可执行文件', hint: 'no python runtime' },
          ].map((stat, index) => (
            <div
              key={stat.label}
              className={cn(
                'px-4 py-7 md:px-6',
                index % 2 === 1 && 'border-l',
                index >= 2 && 'border-t md:border-t-0',
                index >= 2 && 'md:border-l',
              )}
            >
              <div className="flex items-baseline gap-0.5">
                <span className="font-display text-3xl font-bold tracking-[-0.04em] md:text-[2.1rem]">
                  <NumberTicker value={stat.value} />
                </span>
              </div>
              <p className="mt-1 text-[12.5px] font-medium text-foreground/80">{stat.label}</p>
              <p className="mt-0.5 font-mono text-[10px] text-muted-foreground/70">{stat.hint}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="border-t">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            {eyebrow('现状困境')}
            <h2 className="text-3xl tracking-tight">评测为什么难</h2>
            <p className="mt-3 text-muted-foreground">评测 Agent 或模型时，最常见的三种困境。</p>
          </div>
          <div className="grid gap-4 md:grid-cols-3">
            {[
              {
                icon: RefreshCw,
                title: '结果难以复现',
                body: '数据漂移与隐藏的配置差异，让两次运行的分数不可比较。',
              },
              {
                icon: Cable,
                title: '接入成本高',
                body: '埋点式评测要求修改被测代码，评测对象因此失真。',
              },
              {
                icon: Scale,
                title: '比较无从下手',
                body: '多组受测组合的对照依赖手工整理，结论容易失真。',
              },
            ].map((item) => (
              <div key={item.title} className="rounded-2xl border bg-card p-6">
                <item.icon className="size-5 text-primary" />
                <h3 className="mt-4 font-semibold">{item.title}</h3>
                <p className="mt-2 text-sm leading-6 text-muted-foreground">{item.body}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="border-t">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            {eyebrow('工作方式')}
            <h2 className="text-3xl tracking-tight">两份配置，一次执行</h2>
            <p className="mt-3 text-muted-foreground">
              Benchmark 声明评测内容与判分规则，Evaluation 声明受测对象与要比较的组合。二者职责分离：换一批受测对象，评测基准无需任何修改。
            </p>
          </div>
          <FlowAnimation />
          <div className="mt-10 flex flex-wrap justify-center gap-3">
            {[
              { label: '编写 Benchmark', href: '/docs/user/how-to-guides/benchmarks' },
              { label: '评测 Agent', href: '/docs/user/how-to-guides/evaluate/evaluate-agent' },
              { label: '评测 Model', href: '/docs/user/how-to-guides/evaluate/evaluate-model' },
              { label: '使用 Skill', href: '/docs/user/how-to-guides/evaluate/use-skills' },
              { label: '使用 MCP', href: '/docs/user/how-to-guides/evaluate/use-mcp' },
            ].map((chip) => (
              <Link
                key={chip.href}
                href={href(chip.href)}
                className="rounded-full border bg-card px-4 py-1.5 text-xs text-muted-foreground transition-colors hover:text-foreground"
              >
                {chip.label}
              </Link>
            ))}
          </div>
        </div>
      </section>

      <section className="border-t">
        <div className="mx-auto grid w-full max-w-6xl gap-12 px-6 py-20 md:grid-cols-2 md:items-center">
          <div>
            {eyebrow('证据链')}
            <h2 className="text-3xl tracking-tight">不侵入，也能看清全过程</h2>
            <p className="mt-4 text-muted-foreground">
              评测全程只观察 Agent 的对外表现：对话、产出文件、耗时与成本都成为判分证据，内部实现无需任何配合。
            </p>
            <ul className="mt-6 space-y-3 text-sm">
              {[
                '每一轮对话与每一次工具调用都有记录，可回溯、可审计。',
                'Agent 产出的文件本身就是判分依据，无需解析日志。',
                '每次执行都有完整录制，结果存疑时随时回放复核。',
                '评测的成本与耗时自动统计，无需手工对账。',
              ].map((item) => (
                <li key={item} className="flex items-start gap-2">
                  <Check className="mt-0.5 size-4 text-brand-periwinkle" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>
          <div className="rounded-2xl border bg-card p-6">
            <BoundaryAnimation />
          </div>
        </div>
      </section>

      <section className="border-t">
        <div className="mx-auto w-full max-w-6xl px-6 py-20">
          <div className="mb-10 max-w-2xl">
            {eyebrow('工程特性')}
            <h2 className="text-3xl tracking-tight">为工程流程而设计</h2>
          </div>
          <div className="grid gap-4 md:grid-cols-3">
            {[
              {
                icon: Cpu,
                title: '单二进制',
                body: '以单个 Go 可执行文件交付，无需 Python 运行时。',
              },
              {
                icon: Gauge,
                title: '可复现',
                body: '数据或配置的任何变化都会被发现。结果可导出为 JSON 报告，便于自动化校验。',
              },
              {
                icon: GitBranch,
                title: 'CI 友好',
                body: '稳定的退出码与 JUnit 报告。是否阻塞合并，由团队自行决定。',
              },
            ].map((item) => (
              <div key={item.title} className="rounded-2xl border bg-card p-6">
                <item.icon className="size-5 text-primary" />
                <h3 className="mt-4 font-semibold">{item.title}</h3>
                <p className="mt-2 text-sm leading-6 text-muted-foreground">{item.body}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="border-t py-20">
        <div className="mx-auto flex w-full max-w-4xl flex-col items-center px-6 text-center">
          <h2 className="text-3xl tracking-tight">开始第一次评测</h2>
          <p className="mt-3 max-w-xl text-muted-foreground">
            从一个最小 Evaluation 开始，约一分钟即可获得第一份完整报告，再接入自己的 Agent、Model、Skill 或 MCP。
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <Button size="lg" render={<Link href={href('/docs/user/tutorials')} />} nativeButton={false}>
              开始教程
            </Button>
            <Button variant="outline" size="lg" render={<Link href={href('/docs/user/reference/cli')} />} nativeButton={false}>
              CLI 参考
            </Button>
          </div>
          <p className={cn('mt-6 text-xs text-muted-foreground')}>MIT · 单二进制 · 可自托管</p>
        </div>
      </section>

      {/* Unified simple footer */}
      {/* Shared registry footer; every colour comes from this site's tokens. */}
      <AgoreFooter
        productName="agore-eval"
        tagline="无侵入、黑盒的 Agent 评测框架"
        note="MIT"
        columns={[
          {
            title: '文档',
            links: [
              { label: '用户文档', href: href('/docs/user') },
              { label: '贡献者文档', href: href('/docs/contributor') },
            ],
          },
          {
            title: '生态',
            links: [
              {
                label: 'GitHub',
                href: 'https://github.com/agore-dev/agore-eval',
                external: true,
              },
              { label: 'agore.dev', href: 'https://agore.dev', external: true },
              {
                label: 'agore-skill',
                href: 'https://skill.agore.dev',
                external: true,
              },
            ],
          },
        ]}
      />
    </main>
  );
}
