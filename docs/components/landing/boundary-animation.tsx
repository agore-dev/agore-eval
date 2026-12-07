const copy = {
  en: {
    channels: [
      { title: 'Process behavior', note: 'exit code · output · latency', x: 40, y: 70, path: 'M 210 105 L 258 158' },
      { title: 'LLM Proxy', note: 'requests · tools · usage', x: 470, y: 70, path: 'M 470 105 L 422 158' },
      { title: 'File system', note: 'files in the workspace', x: 40, y: 268, path: 'M 210 268 L 258 215' },
      { title: 'MCP Gateway', note: 'tools · results · latency', x: 470, y: 268, path: 'M 470 268 L 422 215' },
    ],
    boundary: 'Observable boundary of the framework',
    agentNote: 'internal reasoning stays invisible',
    beyond: 'Beyond the boundary: internal chains of thought, unreported tokens and cost',
    aria: 'Black-box boundary animation: four observation channels and an unobservable interior',
  },
  zh: {
    channels: [
      { title: '进程行为', note: '退出码 · 输出 · 耗时', x: 40, y: 70, path: 'M 210 105 L 258 158' },
      { title: 'LLM Proxy', note: '请求 · 工具 · 用量', x: 470, y: 70, path: 'M 470 105 L 422 158' },
      { title: '文件系统', note: '工作目录中的文件', x: 40, y: 268, path: 'M 210 268 L 258 215' },
      { title: 'MCP Gateway', note: '工具 · 结果 · 耗时', x: 470, y: 268, path: 'M 470 268 L 422 215' },
    ],
    boundary: '评测框架可观察的边界',
    agentNote: '内部推理不可见',
    beyond: '边界之外：内部推理链、未上报的 token 与成本',
    aria: '黑盒边界动画示意图：四条观测通道与不可观察的内部',
  },
} as const;

/** Differentiator animation: a black-box agent with four observation channels; pulses show evidence collected only at the boundary. */
export function BoundaryAnimation({ lang = 'en' }: { lang?: 'en' | 'zh' }) {
  const t = copy[lang];
  return (
    <div className="text-foreground">
      <style>{`
        .landing-boundary-dot {
          offset-path: path(var(--landing-path));
          offset-distance: 0%;
          animation: landing-boundary-pulse 2.4s ease-in-out infinite;
        }
        @keyframes landing-boundary-pulse {
          0% { offset-distance: 0%; opacity: 0; }
          25% { opacity: 1; }
          75% { opacity: 1; }
          100% { offset-distance: 100%; opacity: 0; }
        }
        @media (prefers-reduced-motion: reduce) {
          .landing-boundary-dot { display: none; }
        }
      `}</style>
      <svg viewBox="0 0 700 430" className="mx-auto w-full max-w-md" role="img" aria-label={t.aria}>
        {/* Observable boundary */}
        <rect x={14} y={16} width={672} height={330} rx={14} className="stroke-gray-500" fill="none" strokeWidth={1.5} strokeDasharray="8 6" />
        <text x={350} y={44} textAnchor="middle" className="fill-current text-[13px] opacity-60">
          {t.boundary}
        </text>

        {/* Agent black box */}
        <rect x={258} y={158} width={184} height={80} rx={10} className="stroke-gray-400 fill-gray-500" fillOpacity={0.25} strokeWidth={1.5} />
        <text x={350} y={192} textAnchor="middle" className="fill-current text-[16px] font-medium">
          Agent
        </text>
        <text x={350} y={214} textAnchor="middle" className="fill-current text-[12px] opacity-60">
          {t.agentNote}
        </text>

        {/* Four observation channels */}
        {t.channels.map((channel, index) => (
          <g key={channel.title}>
            <rect
              x={channel.x}
              y={channel.y}
              width={190}
              height={62}
              rx={10}
              className="stroke-gray-400 fill-gray-500"
              fillOpacity={0.12}
              strokeWidth={1.5}
            />
            <text x={channel.x + 95} y={channel.y + 26} textAnchor="middle" className="fill-current text-[13px] font-medium">
              {channel.title}
            </text>
            <text x={channel.x + 95} y={channel.y + 46} textAnchor="middle" className="fill-current text-[11px] opacity-60">
              {channel.note}
            </text>
            <path d={channel.path} fill="none" className="stroke-gray-500" strokeWidth={1.2} />
            <circle
              r={3.5}
              className="landing-boundary-dot fill-brand-periwinkle"
              style={
                {
                  '--landing-path': `path('${channel.path}')`,
                  animationDelay: `${index * 0.6}s`,
                } as React.CSSProperties
              }
            />
          </g>
        ))}

        {/* Unobservable */}
        <rect
          x={135}
          y={382}
          width={430}
          height={40}
          rx={10}
          className="stroke-red-500"
          fill="none"
          strokeWidth={1.2}
          strokeDasharray="6 5"
        />
        <text x={350} y={407} textAnchor="middle" className="fill-current text-[13px] opacity-70">
          {t.beyond}
        </text>
      </svg>
    </div>
  );
}
