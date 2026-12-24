'use client';

import { useRef } from 'react';
import { motion } from 'motion/react';
import { useReducedMotionFlag, useRevealState } from '@/components/motion/use-motion';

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

/** Differentiator animation: boundary, channels, and connections reveal in order; pulses show boundary-only evidence. */
export function BoundaryAnimation({ lang = 'en' }: { lang?: 'en' | 'zh' }) {
  const t = copy[lang];
  const ref = useRef<HTMLDivElement>(null);
  const reduce = useReducedMotionFlag();
  const { inView, revealed } = useRevealState(ref);
  const visible = revealed;

  return (
    <div
      ref={ref}
      data-motion-boundary=""
      data-inview={inView ? 'true' : 'false'}
      className="text-foreground"
    >
      <svg viewBox="0 0 700 430" className="mx-auto hidden w-full max-w-xl xl:block" role="img" aria-label={t.aria}>
        {/* Observable boundary */}
        <motion.rect
          data-motion-item=""
          x={14}
          y={16}
          width={672}
          height={330}
          className="stroke-brand-periwinkle-ink dark:stroke-brand-periwinkle"
          fill="none"
          strokeWidth={2}
          strokeDasharray="8 6"
          initial={{ opacity: 0 }}
          animate={visible ? { opacity: 1 } : { opacity: 0 }}
          transition={{ delay: reduce ? 0 : 0, duration: reduce ? 0 : 0.35, ease: 'easeOut' }}
        />
        <motion.text
          data-motion-item=""
          x={350}
          y={44}
          textAnchor="middle"
          className="fill-current font-mono text-[13px] opacity-80"
          initial={{ opacity: 0 }}
          animate={visible ? { opacity: 1 } : { opacity: 0 }}
          transition={{ delay: reduce ? 0 : 0.1, duration: reduce ? 0 : 0.3, ease: 'easeOut' }}
        >
          {t.boundary}
        </motion.text>

        {/* Agent black box */}
        <motion.g
          data-motion-item=""
          initial={{ opacity: 0, y: 6 }}
          animate={visible ? { opacity: 1, y: 0 } : { opacity: 0, y: 6 }}
          transition={{ delay: reduce ? 0 : 0.24, duration: reduce ? 0 : 0.32, ease: 'easeOut' }}
        >
          <rect x={245} y={163} width={220} height={80} className="fill-brand-periwinkle" fillOpacity={0.16} stroke="none" />
          <rect x={240} y={158} width={220} height={80} className="stroke-brand-periwinkle-ink dark:stroke-brand-periwinkle fill-brand-periwinkle-ink dark:fill-brand-periwinkle" fillOpacity={0.12} strokeWidth={2} />
          <text x={350} y={192} textAnchor="middle" className="fill-current font-mono text-[16px] font-semibold">
            Agent
          </text>
          <text x={350} y={214} textAnchor="middle" className="fill-current font-mono text-[13px] opacity-80">
            {t.agentNote}
          </text>
        </motion.g>

        {/* Four observation channels and their connectors, revealed in order */}
        {t.channels.map((channel, index) => (
          <g key={channel.title}>
            <motion.g
              data-motion-item=""
              initial={{ opacity: 0, y: 4 }}
              animate={visible ? { opacity: 1, y: 0 } : { opacity: 0, y: 4 }}
              transition={{
                delay: reduce ? 0 : 0.44 + index * 0.15,
                duration: reduce ? 0 : 0.3,
                ease: 'easeOut',
              }}
            >
              <rect
                x={channel.x + 4}
                y={channel.y + 4}
                width={190}
                height={62}
                className="fill-brand-periwinkle"
                fillOpacity={0.16}
                stroke="none"
              />
              <rect
                x={channel.x}
                y={channel.y}
                width={190}
                height={62}
                className="stroke-brand-periwinkle-ink dark:stroke-brand-periwinkle fill-brand-periwinkle"
                fillOpacity={0.08}
                strokeWidth={1.5}
              />
              <text x={channel.x + 95} y={channel.y + 26} textAnchor="middle" className="fill-current font-mono text-[13px] font-semibold">
                {channel.title}
              </text>
              <text x={channel.x + 95} y={channel.y + 46} textAnchor="middle" className="fill-current font-mono text-[13px] opacity-80">
                {channel.note}
              </text>
            </motion.g>
            <motion.path
              data-motion-item=""
              d={channel.path}
              fill="none"
              className="stroke-brand-periwinkle-ink dark:stroke-brand-periwinkle"
              strokeWidth={1.5}
              initial={{ pathLength: 0, opacity: 0 }}
              animate={visible ? { pathLength: 1, opacity: 1 } : { pathLength: 0, opacity: 0 }}
              transition={{
                delay: reduce ? 0 : 0.56 + index * 0.15,
                duration: reduce ? 0 : 0.35,
                ease: 'easeInOut',
              }}
            />
          </g>
        ))}

        {/* Unobservable */}
        <motion.g
          data-motion-item=""
          initial={{ opacity: 0 }}
          animate={visible ? { opacity: 1 } : { opacity: 0 }}
          transition={{ delay: reduce ? 0 : 1.38, duration: reduce ? 0 : 0.32, ease: 'easeOut' }}
        >
          <rect
            x={55}
            y={382}
            width={590}
            height={40}
            className="stroke-red-500"
            fill="none"
            strokeWidth={2}
            strokeDasharray="6 5"
          />
          <text x={350} y={407} textAnchor="middle" className="fill-current font-mono text-[13px] opacity-80">
            {t.beyond}
          </text>
        </motion.g>
      </svg>

      {/* Mobile/tablet final-state layout: readable channel stack without ambient motion. */}
      <div className="mx-auto max-w-md xl:hidden" role="group" aria-label={t.aria}>
        <p className="text-center font-mono text-[13px] tracking-[0.08em] text-muted-foreground uppercase">
          {t.boundary}
        </p>
        <div className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2">
          {t.channels.map((channel) => (
            <div
              key={channel.title}
              className="border border-brand-periwinkle-ink/50 bg-brand-periwinkle/5 px-2 py-2 text-center dark:border-brand-periwinkle"
            >
              <p className="font-mono text-[13px] leading-tight font-semibold text-foreground">{channel.title}</p>
              <p className="mt-1 font-mono text-[13px] leading-snug text-muted-foreground">{channel.note}</p>
            </div>
          ))}
        </div>
        <div aria-hidden className="flex justify-center py-1">
          <span className="h-4 w-px bg-brand-periwinkle-ink/50 dark:bg-brand-periwinkle/60" />
        </div>
        <div className="border border-brand-periwinkle-ink/60 bg-brand-periwinkle-soft/60 px-3 py-2 text-center dark:border-brand-periwinkle">
          <p className="font-mono text-[15px] font-semibold text-foreground">Agent</p>
          <p className="mt-1 font-mono text-[13px] leading-snug text-muted-foreground">{t.agentNote}</p>
        </div>
        <div className="mt-4 border border-dashed border-red-500 px-2 py-2 text-center">
          <p className="font-mono text-[13px] leading-snug text-muted-foreground">{t.beyond}</p>
        </div>
      </div>
    </div>
  );
}
