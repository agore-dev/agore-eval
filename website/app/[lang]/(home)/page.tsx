import Link from 'next/link';
import {
  ArrowRight,
  Boxes,
  Brain,
  Check,
  Cpu,
  Database,
  Gauge,
  GitBranch,
  Layers,
  Sparkles,
  Terminal,
  Workflow,
} from 'lucide-react';
import { AnimatedGradientText } from '@/components/ui/animated-gradient-text';
import { BentoCard, BentoGrid } from '@/components/ui/bento-grid';
import { GridPattern } from '@/components/ui/grid-pattern';
import { Marquee } from '@/components/ui/marquee';
import { NumberTicker } from '@/components/ui/number-ticker';
import { ShimmerButton } from '@/components/ui/shimmer-button';
import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

const marqueeItems = [
  'Benchmark',
  'Agent',
  'Model',
  'Skill',
  'models.dev',
  'OpenAI',
  'Anthropic',
  'Google',
  'JSONL',
  'JUnit',
];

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
            {isZh ? '黑盒 · 可复现 · 矩阵化' : 'Black-box · Reproducible · Matrixed'}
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
              ? '用一个可复用的 Benchmark，把 Agent、Model、Skill 组成矩阵逐格运行。不修改被测代码，不要求接入 SDK，结果可复现、可比较。'
              : 'Run one reusable Benchmark across a matrix of agents, models, and skills — without touching their code or requiring an SDK.'}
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

          <div className="mt-14 w-full max-w-2xl overflow-hidden rounded-xl border bg-card/80 text-left shadow-2xl shadow-black/5 backdrop-blur">
            <div className="flex items-center gap-2 border-b px-4 py-2.5 text-xs text-muted-foreground">
              <span className="size-2.5 rounded-full bg-red-400/80" />
              <span className="size-2.5 rounded-full bg-yellow-400/80" />
              <span className="size-2.5 rounded-full bg-green-400/80" />
              <span className="ml-2 font-mono">terminal</span>
            </div>
            <pre className="overflow-x-auto p-5 font-mono text-[13px] leading-6 text-muted-foreground">
              <code>
                <span className="text-emerald-500">$</span> agore-eval validate eval.yaml{'\n'}
                <span className="text-emerald-500">$</span> agore-eval eval eval.yaml{'\n'}
                <span className="text-cyan-500">✓</span> case-001{'                   '}agent=agore-eval{'\n'}
                <span className="text-cyan-500">✓</span> case-002{'                   '}agent=agore-eval{'\n'}
                CELL{'           '}RESULTS{'  '}pass_rate{'  '}mean_score{'\n'}
                agent=agore-eval{'  '}2{'        '}100.0%{'     '}1.000{'\n'}
                <span className="text-emerald-500">$</span> agore-eval report latest
              </code>
            </pre>
          </div>

          <div className="mt-14 grid w-full max-w-3xl grid-cols-2 gap-6 border-t pt-8 sm:grid-cols-4">
            {[
              { value: 3, label: isZh ? '个矩阵轴' : 'matrix axes', suffix: '' },
              { value: 12, label: isZh ? '个内置 scorer' : 'scorers', suffix: '' },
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

      <section className="border-b py-6">
        <Marquee pauseOnHover className="[--duration:35s]">
          {marqueeItems.map((item) => (
            <span
              key={item}
              className="mx-1 rounded-full border bg-card px-4 py-1.5 text-xs text-muted-foreground"
            >
              {item}
            </span>
          ))}
        </Marquee>
      </section>

      <section className="mx-auto w-full max-w-6xl px-6 py-20">
        <div className="mb-10 max-w-2xl">
          <h2 className="text-3xl font-semibold tracking-tight">
            {isZh ? 'Benchmark 与矩阵' : 'Benchmark and matrix'}
          </h2>
          <p className="mt-3 text-muted-foreground">
            {isZh
              ? 'Benchmark 只描述 data、cases、scorers、metrics；Evaluation 决定执行路径与要跑的组合。同一份协议可复用于不同 Agent 或 Model。'
              : 'A Benchmark owns data, cases, scorers, and metrics. An Evaluation decides the execution path and the combinations to run. Reuse one protocol across agents or models.'}
          </p>
        </div>

        <BentoGrid className="grid-cols-1 md:grid-cols-3">
          <BentoCard
            name="Benchmark"
            className="md:col-span-2"
            background={
              <div className="absolute inset-0 bg-gradient-to-br from-emerald-500/10 via-transparent to-cyan-500/10" />
            }
            Icon={Boxes}
            description={
              isZh
                ? 'data + cases + scorers + metrics。支持本地 JSONL 与 HuggingFace，同一份 Benchmark 可被 Agent 或 Model 复用。'
                : 'data + cases + scorers + metrics. Local JSONL and HuggingFace, reusable by agent or model evaluations.'
            }
            href={href('/docs/user/reference/config/benchmark')}
            cta={isZh ? 'Benchmark 参考' : 'Benchmark reference'}
          />
          <BentoCard
            name="Model"
            className="md:col-span-1"
            background={
              <div className="absolute inset-0 bg-gradient-to-br from-cyan-500/10 to-transparent" />
            }
            Icon={Brain}
            description={
              isZh
                ? 'OpenAI、Anthropic、Google 三种协议；models.dev 提供 base URL、token 限制与价格。'
                : 'OpenAI, Anthropic, and Google protocols; models.dev supplies base URL, limits, and cost.'
            }
            href={href('/docs/user/how-to-guides/evaluate/evaluate-model')}
            cta={isZh ? '评测 Model' : 'Evaluate models'}
          />
          <BentoCard
            name="Skill"
            className="md:col-span-1"
            background={
              <div className="absolute inset-0 bg-gradient-to-br from-violet-500/10 to-transparent" />
            }
            Icon={Layers}
            description={
              isZh
                ? '安装到 workspace，通过环境变量暴露路径；none 与具体 Skill 是普通条件。'
                : 'Installed into the workspace and exposed through an env var; none is just another level.'
            }
            href={href('/docs/user/how-to-guides/evaluate/use-skills')}
            cta={isZh ? '使用 Skill' : 'Use skills'}
          />
          <BentoCard
            name="Agent"
            className="md:col-span-2"
            background={
              <div className="absolute inset-0 bg-gradient-to-br from-amber-500/10 via-transparent to-rose-500/10" />
            }
            Icon={Workflow}
            description={
              isZh
                ? 'ACP 与 builtin 两种执行路径；ACP 通过 stdio 多轮会话，builtin 使用内置 Agent 循环。最终输出、工具轨迹与 workspace 产物一起评分。'
                : 'Two execution paths: ACP over stdio for multi-turn sessions, and the built-in agent loop. Final output, tool trajectory, and workspace artifacts are scored together.'
            }
            href={href('/docs/user/how-to-guides/evaluate/evaluate-agent')}
            cta={isZh ? '评测 Agent' : 'Evaluate agents'}
          />
        </BentoGrid>
      </section>

      <section className="border-y bg-muted/30 py-20">
        <div className="mx-auto grid w-full max-w-6xl gap-12 px-6 md:grid-cols-2 md:items-center">
          <div>
            <h2 className="text-3xl font-semibold tracking-tight">
              {isZh ? '在边界观测，而非侵入代码' : 'Observe at boundaries, not inside code'}
            </h2>
            <p className="mt-4 text-muted-foreground">
              {isZh
                ? '被测 Agent 通过 ACP 运行；harness 记录完整会话、工具调用、workspace 快照与模型 usage，再交给程序化 scorer 或 LLM judge。'
                : 'The agent runs over ACP. The harness records the full session, tool calls, workspace snapshots, and model usage, then hands them to programmatic scorers or an LLM judge.'}
            </p>
            <ul className="mt-6 space-y-3 text-sm">
              {[
                isZh ? '协议边界：ACP session/prompt、session/update、工具调用与权限' : 'Protocol boundary: ACP prompts, updates, tool calls, and permissions',
                isZh ? '工作区边界：workspace 产物可被 file_* / command 检查' : 'Workspace boundary: artifacts checked by file_* / command',
                isZh ? '会话边界：完整 session records、workspace 快照与 replay' : 'Session boundary: full records, workspace snapshots, and replay',
                isZh ? '模型边界：token usage 与按价格表计算的成本' : 'Model boundary: token usage and catalog-based cost',
              ].map((item) => (
                <li key={item} className="flex items-start gap-2">
                  <Check className="mt-0.5 size-4 text-emerald-500" />
                  <span>{item}</span>
                </li>
              ))}
            </ul>
          </div>
          <div className="rounded-2xl border bg-background p-6 shadow-sm">
            <div className="grid gap-3 text-sm">
              {[
                { icon: Terminal, label: isZh ? 'Agent 执行' : 'Agent run', note: 'ACP / builtin' },
                { icon: Database, label: isZh ? 'Benchmark 数据' : 'Benchmark data', note: 'JSONL · HuggingFace' },
                { icon: GitBranch, label: isZh ? '矩阵' : 'Matrix', note: 'agent × model × skill' },
                { icon: Gauge, label: isZh ? '结果与报告' : 'Results and reports', note: 'JSONL · Markdown · HTML · JSON · JUnit' },
              ].map((row, index) => (
                <div key={row.label} className="flex items-center gap-3 rounded-xl border bg-card p-3">
                  <div className="flex size-9 items-center justify-center rounded-lg bg-muted">
                    <row.icon className="size-4" />
                  </div>
                  <div className="min-w-0 flex-1">
                    <div className="font-medium">{row.label}</div>
                    <div className="truncate text-xs text-muted-foreground">{row.note}</div>
                  </div>
                  {index < 3 && <ArrowRight className="size-4 text-muted-foreground" />}
                </div>
              ))}
            </div>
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
                ? 'config hash 覆盖定义与数据；结果逐行写入 JSONL，summary 可直接消费。'
                : 'Config hashes cover definitions and data; results stream to JSONL with a machine-readable summary.',
            },
            {
              icon: GitBranch,
              title: isZh ? 'CI 友好' : 'CI friendly',
              body: isZh
                ? '稳定退出码与 JUnit 报告；是否因失败阻塞由你的流水线决定。'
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
              ? '从一个最小 Evaluation 开始，约十分钟即可获得第一份完整报告，再接入你自己的 Agent、Model 或 Skill。'
              : 'Start from a minimal Evaluation, get a complete report in about ten minutes, then plug in your own agent, model, or skill.'}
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
