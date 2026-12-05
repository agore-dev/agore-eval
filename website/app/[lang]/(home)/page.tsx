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
import { AnimatedGradientText } from '@/components/ui/animated-gradient-text';
import { GridPattern } from '@/components/ui/grid-pattern';
import { NumberTicker } from '@/components/ui/number-ticker';
import { ShimmerButton } from '@/components/ui/shimmer-button';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { FlowAnimation } from '@/components/landing/flow-animation';
import { BoundaryAnimation } from '@/components/landing/boundary-animation';

export default async function HomePage({ params }: PageProps<'/[lang]'>) {
  const { lang } = await params;
  const isZh = lang === 'zh';
  const href = (path: string) => (isZh ? path : `/en${path}`);

  return (
    <main className="flex flex-1 flex-col">
      <section className="relative overflow-hidden border-b">
        <GridPattern
          width={56}
          height={56}
          x={-1}
          y={-1}
          className="[mask-image:radial-gradient(ellipse_at_center,white,transparent_75%)] opacity-60"
          squares={[
            [4, 4],
            [5, 1],
            [8, 2],
            [6, 6],
            [10, 4],
            [12, 7],
          ]}
        />
        <div className="relative mx-auto flex w-full max-w-6xl flex-col items-center px-6 py-24 text-center md:py-32">
          <div className="mb-6 inline-flex items-center gap-2 rounded-full border bg-background/70 px-3 py-1 text-xs text-muted-foreground backdrop-blur">
            <Sparkles className="size-3.5 text-primary" />
            {isZh ? '黑盒 · 可复现 · 可比较' : 'Black-box · Reproducible · Comparable'}
          </div>

          <h1 className="max-w-4xl text-balance text-4xl font-semibold tracking-tight md:text-6xl">
            {isZh ? (
              <>
                <AnimatedGradientText colorFrom="#34d399" colorTo="#22d3ee">
                  无侵入式
                </AnimatedGradientText>
                <br />
                Agent 评测框架
              </>
            ) : (
              <>
                The{' '}
                <AnimatedGradientText colorFrom="#34d399" colorTo="#22d3ee">
                  non-intrusive
                </AnimatedGradientText>
                <br />
                agent evaluation framework
              </>
            )}
          </h1>

          <p className="mt-6 max-w-2xl text-pretty text-base leading-7 text-muted-foreground md:text-lg">
            {isZh
              ? '安装一个命令行工具，即可对 Agent、Model、Skill 与 MCP 做可复现、可比较的评测。不修改被测代码，不要求接入 SDK。'
              : 'Install a single CLI tool and evaluate agents and models with reproducible, comparable results. No code changes, no SDK required.'}
          </p>

          <div className="mt-10 flex flex-col items-center gap-3 sm:flex-row">
            <ShimmerButton
              className="h-11 px-6 text-sm font-medium"
              background="linear-gradient(135deg, #065f46, #0e7490)"
              shimmerColor="#a7f3d0"
              onClick={undefined}
            >
              <Link href={href('/docs/user/tutorials')} className="flex items-center gap-2">
                {isZh ? '从教程开始' : 'Start the tutorial'}
                <ArrowRight className="size-4" />
              </Link>
            </ShimmerButton>
            <Button variant="outline" size="lg" render={<Link href={href('/docs')} />} nativeButton={false}>
              {isZh ? '阅读文档' : 'Read the docs'}
            </Button>
          </div>

          <figure className="mt-14 w-full max-w-3xl overflow-hidden rounded-xl border bg-card/80 text-left shadow-2xl shadow-black/5 backdrop-blur">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src="/demo.gif"
              alt={isZh ? 'agore-eval 真实运行录屏：校验、评测与报告' : 'Recorded agore-eval demo: inspect, eval, and report'}
              className="w-full"
            />
            <figcaption className="border-t px-4 py-2.5 text-xs text-muted-foreground">
              {isZh ? '真实运行录屏：inspect → eval → report' : 'Recorded run: inspect → eval → report'}
            </figcaption>
          </figure>

          <div className="mt-14 grid w-full max-w-3xl grid-cols-2 gap-6 border-t pt-8 sm:grid-cols-4">
            {[
              { value: 3, label: isZh ? '个可组合维度' : 'composable dimensions', suffix: '' },
              { value: 12, label: isZh ? '个内置评分器' : 'scorers', suffix: '' },
              { value: 2, label: isZh ? '种 Agent 执行路径' : 'agent paths', suffix: '' },
              { value: 1, label: isZh ? '个可执行文件' : 'single binary', suffix: '' },
            ].map((stat) => (
              <div key={stat.label}>
                <div className="text-2xl font-semibold tracking-tight">
                  <NumberTicker value={stat.value} />
                  {stat.suffix ?? ''}
                </div>
                <div className="mt-1 text-xs text-muted-foreground">{stat.label}</div>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="mx-auto w-full max-w-6xl px-6 py-20">
        <div className="mb-10 max-w-2xl">
          <h2 className="text-3xl font-semibold tracking-tight">
            {isZh ? '评测为什么难' : 'Why evaluation is hard'}
          </h2>
          <p className="mt-3 text-muted-foreground">
            {isZh
              ? '评测 Agent 或模型时，最常见的三种困境。'
              : 'The three most common difficulties when evaluating agents and models.'}
          </p>
        </div>
        <div className="grid gap-4 md:grid-cols-3">
          {[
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
                ? '多组受测组合的对照，依赖手工整理且容易出错。'
                : 'Comparing many subject combinations depends on manual bookkeeping that breaks easily.',
            },
          ].map((item) => (
            <div key={item.title} className="rounded-2xl border bg-card p-6">
              <item.icon className="size-5 text-primary" />
              <h3 className="mt-4 font-semibold">{item.title}</h3>
              <p className="mt-2 text-sm leading-6 text-muted-foreground">{item.body}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="border-b py-20">
        <div className="mx-auto w-full max-w-6xl px-6">
          <div className="mb-10 max-w-2xl">
            <h2 className="text-3xl font-semibold tracking-tight">
              {isZh ? '两份配置，一次执行' : 'Two configs, one run'}
            </h2>
            <p className="mt-3 text-muted-foreground">
              {isZh
                ? 'Benchmark 声明评测内容与判分规则，Evaluation 声明受测对象与要比较的组合。二者职责分离：换一批受测对象，评测基准无需任何修改。'
                : 'A Benchmark declares what to ask and how to grade. An Evaluation declares the subjects and the combinations to compare. Change the subjects, and the benchmark stays as is.'}
            </p>
          </div>
          <FlowAnimation />
          <div className="mt-10 flex flex-wrap justify-center gap-3">
            {[
              { label: isZh ? '编写 Benchmark' : 'Write a benchmark', href: '/docs/user/how-to-guides/benchmarks' },
              { label: isZh ? '评测 Agent' : 'Evaluate agents', href: '/docs/user/how-to-guides/evaluate/evaluate-agent' },
              { label: isZh ? '评测 Model' : 'Evaluate models', href: '/docs/user/how-to-guides/evaluate/evaluate-model' },
              { label: isZh ? '使用 Skill' : 'Use skills', href: '/docs/user/how-to-guides/evaluate/use-skills' },
              { label: isZh ? '使用 MCP' : 'Use MCP', href: '/docs/user/how-to-guides/evaluate/use-mcp' },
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

      <section className="border-y bg-muted/30 py-20">
        <div className="mx-auto grid w-full max-w-6xl gap-12 px-6 md:grid-cols-2 md:items-center">
          <div>
            <h2 className="text-3xl font-semibold tracking-tight">
              {isZh ? '不侵入，也能看清全过程' : 'See everything without touching the code'}
            </h2>
            <p className="mt-4 text-muted-foreground">
              {isZh
                ? '评测全程只观察 Agent 的对外表现：对话、产出文件、耗时与成本都成为判分证据，内部实现无需任何配合。'
                : 'Evaluation only observes what the agent exposes: conversations, produced files, latency, and cost all become grading evidence — no cooperation from the internals required.'}
            </p>
            <ul className="mt-6 space-y-3 text-sm">
              {[
                isZh ? '每一轮对话与每一次工具调用都有记录，可回溯、可审计。' : 'Every turn and every tool call is recorded, traceable and auditable.',
                isZh ? 'Agent 产出的文件本身就是判分依据，无需解析日志。' : 'Files produced by the agent are grading evidence on their own — no log parsing.',
                isZh ? '每次执行都有完整录制，结果存疑时随时回放复核。' : 'Every run is fully recorded; replay it whenever a result looks suspicious.',
                isZh ? '每次评测的成本与耗时自动统计，无需手工对账。' : 'Cost and latency are tracked automatically — no manual accounting.',
              ].map((item) => (
                <li key={item} className="flex items-start gap-2">
                  <Check className="mt-0.5 size-4 text-emerald-500" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>
          <div className="rounded-2xl border bg-background p-6 shadow-sm">
            <BoundaryAnimation />
          </div>
        </div>
      </section>

      <section className="mx-auto w-full max-w-6xl px-6 py-20">
        <div className="grid gap-4 md:grid-cols-3">
          {[
            {
              icon: Cpu,
              title: isZh ? '单二进制' : 'Single binary',
              body: isZh ? '以单个 Go 可执行文件交付，无需 Python 运行时。' : 'A single Go binary, no Python runtime.',
            },
            {
              icon: Gauge,
              title: isZh ? '可复现' : 'Reproducible',
              body: isZh
                ? '数据或配置一旦变化即被发现。结果可导出为 JSON 报告，供脚本判定。'
                : 'Any change to data or config is detected. Results export to JSON reports for scripted judgment.',
            },
            {
              icon: GitBranch,
              title: isZh ? 'CI 友好' : 'CI friendly',
              body: isZh
                ? '稳定的退出码与 JUnit 报告。是否阻塞合并，由团队自行决定。'
                : 'Stable exit codes and JUnit output; whether failures block is your pipeline’s call.',
            },
          ].map((item) => (
            <div key={item.title} className="rounded-2xl border bg-card p-6">
              <item.icon className="size-5 text-primary" />
              <h3 className="mt-4 font-semibold">{item.title}</h3>
              <p className="mt-2 text-sm leading-6 text-muted-foreground">{item.body}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="border-t py-20">
        <div className="mx-auto flex w-full max-w-4xl flex-col items-center px-6 text-center">
          <h2 className="text-3xl font-semibold tracking-tight">
            {isZh ? '开始第一次评测' : 'Ready to run your first eval?'}
          </h2>
          <p className="mt-3 max-w-xl text-muted-foreground">
            {isZh
              ? '从一个最小 Evaluation 开始，约一分钟即可获得第一份完整报告，再接入自己的 Agent、Model、Skill 或 MCP。'
              : 'Start from a minimal Evaluation, get a complete report in about a minute, then plug in your own agent, model, skill, or MCP.'}
          </p>
          <div className="mt-8 flex flex-wrap justify-center gap-3">
            <Button size="lg" render={<Link href={href('/docs/user/tutorials')} />} nativeButton={false}>
              {isZh ? '开始教程' : 'Start tutorial'}
            </Button>
            <Button variant="outline" size="lg" render={<Link href={href('/docs/user/reference/cli')} />} nativeButton={false}>
              {isZh ? 'CLI 参考' : 'CLI reference'}
            </Button>
          </div>
          <p className={cn('mt-6 text-xs text-muted-foreground')}>
            {isZh ? 'MIT · 单二进制 · 可自托管' : 'MIT · single binary · self-hosted'}
          </p>
        </div>
      </section>
    </main>
  );
}
