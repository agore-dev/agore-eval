const CELLS = [
  { x: 424, y: 130, delay: 0 },
  { x: 462, y: 130, delay: 0.45 },
  { x: 500, y: 130, delay: 0.9 },
  { x: 424, y: 162, delay: 1.35 },
  { x: 462, y: 162, delay: 1.8 },
  { x: 500, y: 162, delay: 2.25 },
];

const PATH_BENCHMARK = 'M 270 76 L 340 76 L 340 140 L 396 140';
const PATH_EVALUATION = 'M 270 226 L 340 226 L 340 182 L 396 182';
const PATH_REPORT = 'M 564 161 L 634 161';

const copy = {
  en: {
    benchmark: ['Write Benchmark', 'what to ask, how to grade'],
    evaluation: ['Write Evaluation', 'subjects (Agent, Model, Skill, MCP)'],
    run: 'Run evaluation',
    report: ['Report', 'reviewable · exportable'],
    aria: 'Animation: two configs feed a matrix run and results flow into the report',
  },
  zh: {
    benchmark: ['写 Benchmark', '评测内容与判分规则'],
    evaluation: ['写 Evaluation', '受测对象（Agent、Model、Skill、MCP）'],
    run: '执行评测',
    report: ['报告', '可复查 · 可导出'],
    aria: '两份配置汇入矩阵执行并生成报告的动画示意图',
  },
} as const;

function Box({
  x,
  y,
  w,
  h,
  title,
  note,
  accent,
}: {
  x: number;
  y: number;
  w: number;
  h: number;
  title: string;
  note: string;
  accent: string;
}) {
  return (
    <g>
      <rect x={x} y={y} width={w} height={h} rx={10} className={accent} fillOpacity={0.12} strokeWidth={1.5} />
      <text x={x + w / 2} y={y + h / 2 - 4} textAnchor="middle" className="fill-current text-[15px] font-medium">
        {title}
      </text>
      <text x={x + w / 2} y={y + h / 2 + 18} textAnchor="middle" className="fill-current text-[12px] opacity-60">
        {note}
      </text>
    </g>
  );
}

/** Core idea animation: two configs feed a matrix run, cells light up one by one, results flow into the report. */
export function FlowAnimation({ lang = 'en' }: { lang?: 'en' | 'zh' }) {
  const t = copy[lang];
  return (
    <div className="text-foreground">
      <style>{`
        .landing-flow-line {
          stroke-dasharray: 6 6;
          animation: landing-flow-dash 1.2s linear infinite;
        }
        .landing-flow-dot {
          offset-path: path(var(--landing-path));
          offset-distance: 0%;
          offset-rotate: 0deg;
          animation: landing-flow-dot 2.6s linear infinite;
        }
        .landing-flow-cell {
          animation: landing-flow-cell 3s linear infinite;
        }
        @keyframes landing-flow-dash {
          to { stroke-dashoffset: -24; }
        }
        @keyframes landing-flow-dot {
          0% { offset-distance: 0%; opacity: 0; }
          12% { opacity: 1; }
          88% { opacity: 1; }
          100% { offset-distance: 100%; opacity: 0; }
        }
        @keyframes landing-flow-cell {
          0% { fill-opacity: 0.12; stroke-opacity: 0.3; }
          12% { fill-opacity: 0.85; stroke-opacity: 1; }
          55% { fill-opacity: 0.85; stroke-opacity: 1; }
          80%, 100% { fill-opacity: 0.12; stroke-opacity: 0.3; }
        }
        @media (prefers-reduced-motion: reduce) {
          .landing-flow-line { animation: none; }
          .landing-flow-dot { display: none; }
          .landing-flow-cell { animation: none; fill-opacity: 0.85; stroke-opacity: 1; }
        }
      `}</style>
      <svg viewBox="0 0 860 300" className="mx-auto w-full max-w-3xl" role="img" aria-label={t.aria}>
        {/* Config boxes */}
        <Box x={30} y={40} w={240} h={72} title={t.benchmark[0]} note={t.benchmark[1]} accent="stroke-brand-periwinkle" />
        <Box x={30} y={190} w={240} h={72} title={t.evaluation[0]} note={t.evaluation[1]} accent="stroke-violet-300" />

        {/* Merge lines */}
        <path d={PATH_BENCHMARK} fill="none" className="landing-flow-line stroke-gray-500" strokeWidth={1.5} />
        <path d={PATH_EVALUATION} fill="none" className="landing-flow-line stroke-gray-500" strokeWidth={1.5} />
        <path d={PATH_REPORT} fill="none" className="landing-flow-line stroke-gray-500" strokeWidth={1.5} />
        <circle r={4} className="landing-flow-dot fill-brand-periwinkle" style={{ '--landing-path': `path('${PATH_BENCHMARK}')` } as React.CSSProperties} />
        <circle r={4} className="landing-flow-dot fill-violet-300" style={{ '--landing-path': `path('${PATH_EVALUATION}')` } as React.CSSProperties} />
        <circle r={4} className="landing-flow-dot fill-amber-400" style={{ '--landing-path': `path('${PATH_REPORT}')` } as React.CSSProperties} />

        {/* Run evaluation: matrix cells */}
        <rect x={396} y={106} width={168} height={110} rx={10} className="stroke-amber-400" fillOpacity={0.08} strokeWidth={1.5} />
        <text x={480} y={98} textAnchor="middle" className="fill-current text-[15px] font-medium">
          {t.run}
        </text>
        {CELLS.map((cell) => (
          <rect
            key={`${cell.x}-${cell.y}`}
            x={cell.x}
            y={cell.y}
            width={30}
            height={24}
            rx={4}
            className="landing-flow-cell stroke-brand-periwinkle fill-brand-periwinkle"
            style={{ animationDelay: `${cell.delay}s` }}
          />
        ))}

        {/* Report box */}
        <Box x={634} y={126} w={190} h={70} title={t.report[0]} note={t.report[1]} accent="stroke-gray-400" />
      </svg>
    </div>
  );
}
