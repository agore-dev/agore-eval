'use client';

import { useRef } from 'react';
import { motion } from 'motion/react';
import { useReducedMotionFlag, useRevealState } from '@/components/motion/use-motion';

const CELLS = [
  { x: 424, y: 130 },
  { x: 462, y: 130 },
  { x: 500, y: 130 },
  { x: 424, y: 162 },
  { x: 462, y: 162 },
  { x: 500, y: 162 },
];

const PATH_BENCHMARK = 'M 302 76 L 345 76 L 345 140 L 396 140';
const PATH_EVALUATION = 'M 302 226 L 345 226 L 345 182 L 396 182';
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
    evaluation: ['写 Evaluation', '被测对象（Agent、Model、Skill、MCP）'],
    run: '运行评测',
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
  visible,
  reduce,
  delay,
}: {
  x: number;
  y: number;
  w: number;
  h: number;
  title: string;
  note: string;
  visible: boolean;
  reduce: boolean;
  delay: number;
}) {
  return (
    <motion.g
      data-motion-item=""
      initial={{ opacity: 0, x: -12 }}
      animate={visible ? { opacity: 1, x: 0 } : { opacity: 0, x: -12 }}
      transition={{ delay: reduce ? 0 : delay, duration: reduce ? 0 : 0.4, ease: 'easeOut' }}
    >
      <rect x={x + 5} y={y + 5} width={w} height={h} className="fill-brand-periwinkle" fillOpacity={0.2} stroke="none" />
      <rect x={x} y={y} width={w} height={h} className="stroke-brand-periwinkle-ink fill-brand-periwinkle dark:stroke-brand-periwinkle" fillOpacity={0.08} strokeWidth={2} />
      <text x={x + w / 2} y={y + h / 2 - 4} textAnchor="middle" className="fill-current font-mono text-[14px] font-semibold">
        {title}
      </text>
      <text x={x + w / 2} y={y + h / 2 + 18} textAnchor="middle" className="fill-current font-mono text-[13px] opacity-80">
        {note}
      </text>
    </motion.g>
  );
}

/** Core idea animation: two configs feed a matrix run, cells fill row by row, then results flow into the report. */
export function FlowAnimation({ lang = 'en' }: { lang?: 'en' | 'zh' }) {
  const t = copy[lang];
  const ref = useRef<HTMLDivElement>(null);
  const reduce = useReducedMotionFlag();
  const { revealed } = useRevealState(ref);
  const visible = revealed;

  return (
    <div
      ref={ref}
      data-motion-flow=""
    >
      <svg viewBox="0 0 860 300" className="mx-auto hidden w-full max-w-3xl md:block" role="img" aria-label={t.aria}>
        {/* Config boxes */}
        <Box
          x={30}
          y={40}
          w={272}
          h={72}
          title={t.benchmark[0]}
          note={t.benchmark[1]}
          visible={visible}
          reduce={reduce}
          delay={0}
        />
        <Box
          x={30}
          y={190}
          w={272}
          h={72}
          title={t.evaluation[0]}
          note={t.evaluation[1]}
          visible={visible}
          reduce={reduce}
          delay={0.12}
        />

        {/* Merge lines: drawn in order after the two configs settle */}
        <motion.path
          data-motion-item=""
          d={PATH_BENCHMARK}
          fill="none"
          className="stroke-brand-periwinkle-ink/50 dark:stroke-brand-periwinkle/60"
          strokeWidth={1.5}
          initial={{ pathLength: 0, opacity: 0 }}
          animate={visible ? { pathLength: 1, opacity: 1 } : { pathLength: 0, opacity: 0 }}
          transition={{ delay: reduce ? 0 : 0.42, duration: reduce ? 0 : 0.45, ease: 'easeInOut' }}
        />
        <motion.path
          data-motion-item=""
          d={PATH_EVALUATION}
          fill="none"
          className="stroke-brand-periwinkle-ink/50 dark:stroke-brand-periwinkle/60"
          strokeWidth={1.5}
          initial={{ pathLength: 0, opacity: 0 }}
          animate={visible ? { pathLength: 1, opacity: 1 } : { pathLength: 0, opacity: 0 }}
          transition={{ delay: reduce ? 0 : 0.52, duration: reduce ? 0 : 0.45, ease: 'easeInOut' }}
        />
        <motion.path
          data-motion-item=""
          d={PATH_REPORT}
          fill="none"
          className="stroke-brand-periwinkle-ink/50 dark:stroke-brand-periwinkle/60"
          strokeWidth={1.5}
          initial={{ pathLength: 0, opacity: 0 }}
          animate={visible ? { pathLength: 1, opacity: 1 } : { pathLength: 0, opacity: 0 }}
          transition={{ delay: reduce ? 0 : 1.82, duration: reduce ? 0 : 0.36, ease: 'easeInOut' }}
        />

        {/* Run evaluation: matrix frame and cells appear in row-major order */}
        <motion.rect
          data-motion-item=""
          x={401}
          y={111}
          width={168}
          height={110}
          className="fill-brand-periwinkle"
          fillOpacity={0.18}
          stroke="none"
          initial={{ opacity: 0 }}
          animate={visible ? { opacity: 1 } : { opacity: 0 }}
          transition={{ delay: reduce ? 0 : 0.95, duration: reduce ? 0 : 0.3, ease: 'easeOut' }}
        />
        <motion.rect
          data-motion-item=""
          x={396}
          y={106}
          width={168}
          height={110}
          className="stroke-brand-periwinkle-ink fill-brand-periwinkle dark:stroke-brand-periwinkle"
          fillOpacity={0.06}
          strokeWidth={2}
          initial={{ opacity: 0 }}
          animate={visible ? { opacity: 1 } : { opacity: 0 }}
          transition={{ delay: reduce ? 0 : 0.95, duration: reduce ? 0 : 0.3, ease: 'easeOut' }}
        />
        <motion.text
          data-motion-item=""
          x={480}
          y={98}
          textAnchor="middle"
          className="fill-current font-mono text-[14px] font-semibold"
          initial={{ opacity: 0 }}
          animate={visible ? { opacity: 1 } : { opacity: 0 }}
          transition={{ delay: reduce ? 0 : 0.95, duration: reduce ? 0 : 0.3, ease: 'easeOut' }}
        >
          {t.run}
        </motion.text>
        {CELLS.map((cell, index) => (
          <motion.rect
            key={`${cell.x}-${cell.y}`}
            data-motion-item=""
            data-motion-cell=""
            x={cell.x}
            y={cell.y}
            width={30}
            height={24}
            className="stroke-brand-periwinkle fill-brand-periwinkle"
            initial={{ opacity: 0, fillOpacity: 0.12 }}
            animate={visible ? { opacity: 1, fillOpacity: 0.85 } : { opacity: 0, fillOpacity: 0.12 }}
            transition={{
              delay: reduce ? 0 : 1.08 + index * 0.09,
              duration: reduce ? 0 : 0.28,
              ease: 'easeOut',
            }}
          />
        ))}

        {/* Report box */}
        <Box
          x={634}
          y={126}
          w={190}
          h={70}
          title={t.report[0]}
          note={t.report[1]}
          visible={visible}
          reduce={reduce}
          delay={2.18}
        />
      </svg>

      {/* Mobile final-state layout: readable stacked flow without ambient motion. */}
      <div className="mx-auto max-w-sm space-y-2 md:hidden" role="group" aria-label={t.aria}>
        <div className="border border-brand-periwinkle-ink/60 bg-brand-periwinkle-soft/60 px-3 py-2 text-center dark:border-brand-periwinkle">
          <p className="font-mono text-[13px] font-semibold text-foreground">{t.benchmark[0]}</p>
          <p className="mt-1 font-mono text-[13px] leading-snug text-muted-foreground">{t.benchmark[1]}</p>
        </div>
        <div className="border border-brand-periwinkle-ink/60 bg-brand-periwinkle/10 px-3 py-2 text-center dark:border-brand-periwinkle">
          <p className="font-mono text-[13px] font-semibold text-foreground">{t.evaluation[0]}</p>
          <p className="mt-1 font-mono text-[13px] leading-snug text-muted-foreground">{t.evaluation[1]}</p>
        </div>
        <div aria-hidden className="flex justify-center py-1">
          <span className="h-4 w-px bg-brand-periwinkle-ink/50 dark:bg-brand-periwinkle/60" />
        </div>
        <div className="border border-brand-periwinkle-ink/60 bg-brand-periwinkle-soft/60 p-3 dark:border-brand-periwinkle">
          <p className="text-center font-mono text-[13px] font-semibold text-foreground">{t.run}</p>
          <div className="mt-2 grid grid-cols-3 gap-1.5">
            {CELLS.map((cell) => (
              <span key={`${cell.x}-${cell.y}`} className="h-5 border border-brand-periwinkle bg-brand-periwinkle/80" />
            ))}
          </div>
        </div>
        <div aria-hidden className="flex justify-center py-1">
          <span className="h-4 w-px bg-brand-periwinkle-ink/50 dark:bg-brand-periwinkle/60" />
        </div>
        <div className="border border-brand-periwinkle-ink/60 bg-brand-periwinkle/10 px-3 py-2 text-center dark:border-brand-periwinkle">
          <p className="font-mono text-[13px] font-semibold text-foreground">{t.report[0]}</p>
          <p className="mt-1 font-mono text-[13px] leading-snug text-muted-foreground">{t.report[1]}</p>
        </div>
      </div>
    </div>
  );
}
