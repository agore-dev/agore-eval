'use client';

import { useI18n } from 'fumadocs-ui/contexts/i18n';

export type TuiKeymapScope = 'report' | 'filter' | 'detail' | 'all';

export interface TuiKeymapProps {
  /** Which part of the interactive report to document. Defaults to all. */
  scope?: TuiKeymapScope;
}

interface KeyRow {
  keys: string[];
  action: string;
}

interface KeySection {
  scope: Exclude<TuiKeymapScope, 'all'>;
  title: string;
  intro: string;
  rows: KeyRow[];
}

interface DetailPanel {
  name: string;
  description: string;
}

interface TuiKeymapCopy {
  sections: KeySection[];
  detailPanels: DetailPanel[];
  evidenceTitle: string;
}

const zh: TuiKeymapCopy = {
  sections: [
    {
      scope: 'report',
      title: '报告主屏',
      intro: 'Overview、Explorer 与 Failures 三个顶层视图共用这一组按键。',
      rows: [
        {
          keys: ['1', '2', '3', 'Tab', 'Shift+Tab'],
          action:
            '在 Overview（总览图表与测评组合对比）、Explorer（全部结果明细）与 Failures（未通过与错误项）之间切换。',
        },
        {
          keys: ['↑', '↓', 'k', 'j'],
          action: '在当前表格或测评组合列表中上下移动光标。',
        },
        {
          keys: ['Enter'],
          action:
            '在 Overview 下钻当前测评组合详情（Summary、Scorers、Results），在 Explorer 与 Failures 下钻评测用例详情。',
        },
        {
          keys: ['/'],
          action: '在 Explorer 或 Failures 打开多维筛选弹窗。',
        },
        {
          keys: ['e'],
          action: '把当前报告导出为当前目录下的 report.html。',
        },
        {
          keys: ['q', 'Ctrl+C'],
          action:
            '退出交互式报告屏。评测运行尚未结束时按这两个键会取消任务，并停留在界面中查看已完成的结果。',
        },
      ],
    },
    {
      scope: 'filter',
      title: '多维筛选弹窗',
      intro: '在 Explorer 或 Failures 视图按 / 打开，用于从大量结果中收窄范围。',
      rows: [
        {
          keys: ['↑', '↓', 'k', 'j'],
          action:
            '在 Keyword（跨列子串搜索）与 Status、Agent、Model、Skill、MCP 六个筛选字段之间移动焦点。',
        },
        {
          keys: ['←', '→', 'h', 'l'],
          action: '切换当前维度字段的选项取值（all 或具体值）。',
        },
        {
          keys: ['Enter'],
          action: '应用筛选条件，右上角状态栏显示匹配计数（visible/total）。',
        },
        {
          keys: ['Esc'],
          action: '取消并关闭弹窗。',
        },
      ],
    },
    {
      scope: 'detail',
      title: '评测用例详情页',
      intro: '在 Explorer 或 Failures 中选中一条结果按 Enter 进入。',
      rows: [
        {
          keys: ['1', '2', '3', '4', '5', 'Tab', 'Shift+Tab'],
          action:
            '切换五个证据子视图：Conversation、Trajectory、Scores、Logs 与 Files。',
        },
        {
          keys: ['Enter', 'o'],
          action:
            '在 Trajectory 展开下半屏，并排对比选中步骤的 args 与 result。在 Scores 展开下半屏查看 rationale 与证据。',
        },
        {
          keys: ['t'],
          action: '在 Logs 视图循环切换单类日志过滤。',
        },
        {
          keys: ['Esc', 'q'],
          action: '返回上一级报告屏，保留原光标位置。',
        },
      ],
    },
  ],
  detailPanels: [
    {
      name: 'Conversation',
      description: '逐轮用户输入与模型或 Agent 响应，失败原因高亮显示。',
    },
    {
      name: 'Trajectory',
      description: '期望工具轨迹的匹配进度、实际调用步骤表，可展开对比参数与结果。',
    },
    {
      name: 'Scores',
      description: '各评分器的维度、得分、标签与置信度，可展开查看判分理由。',
    },
    {
      name: 'Logs',
      description: '按消息、工具调用、模型请求、用量与工作目录变更分类的完整会话记录。',
    },
    {
      name: 'Files',
      description: '左侧是工作目录快照文件树，右侧是保留产物与文件变更记录。',
    },
  ],
  evidenceTitle: '五个证据子视图',
};

const en: TuiKeymapCopy = {
  sections: [
    {
      scope: 'report',
      title: 'Report screen',
      intro: 'The three top-level views Overview, Explorer, and Failures share this key set.',
      rows: [
        {
          keys: ['1', '2', '3', 'Tab', 'Shift+Tab'],
          action:
            'Switch between Overview (summary charts and Cell comparison), Explorer (all result details), and Failures (failed and error items).',
        },
        {
          keys: ['↑', '↓', 'k', 'j'],
          action: 'Move the cursor up and down in the current table or Cell list.',
        },
        {
          keys: ['Enter'],
          action:
            'Drill into the current Cell details (Summary, Scorers, Results) in Overview, and into case details in Explorer and Failures.',
        },
        {
          keys: ['/'],
          action: 'Open the multi-dimensional filter dialog in Explorer or Failures.',
        },
        {
          keys: ['e'],
          action: 'Export the current report as report.html in the current directory.',
        },
        {
          keys: ['q', 'Ctrl+C'],
          action:
            'Quit the interactive report screen. Pressing either key while the run is still going cancels the tasks and stays in the interface to browse finished results.',
        },
      ],
    },
    {
      scope: 'filter',
      title: 'Filter dialog',
      intro: 'Opened with / in the Explorer or Failures view to narrow down large result sets.',
      rows: [
        {
          keys: ['↑', '↓', 'k', 'j'],
          action:
            'Move focus between the six filter fields Keyword (cross-column substring search), Status, Agent, Model, Skill, and MCP.',
        },
        {
          keys: ['←', '→', 'h', 'l'],
          action: 'Cycle the option value of the current axis field (all or a concrete value).',
        },
        {
          keys: ['Enter'],
          action: 'Apply the filters; the status bar at the top right shows the match count (visible/total).',
        },
        {
          keys: ['Esc'],
          action: 'Cancel and close the dialog.',
        },
      ],
    },
    {
      scope: 'detail',
      title: 'Case detail page',
      intro: 'Entered with Enter on a selected result in Explorer or Failures.',
      rows: [
        {
          keys: ['1', '2', '3', '4', '5', 'Tab', 'Shift+Tab'],
          action:
            'Switch between the five evidence subviews: Conversation, Trajectory, Scores, Logs, and Files.',
        },
        {
          keys: ['Enter', 'o'],
          action:
            'In Trajectory, expand the lower half to compare the args and result of the selected step side by side. In Scores, expand the lower half for the rationale and evidence.',
        },
        {
          keys: ['t'],
          action: 'Cycle single-kind log filtering in the Logs view.',
        },
        {
          keys: ['Esc', 'q'],
          action: 'Return to the previous report screen, keeping the cursor position.',
        },
      ],
    },
  ],
  detailPanels: [
    {
      name: 'Conversation',
      description: 'Per-turn user inputs and model or Agent responses, with failure reasons highlighted.',
    },
    {
      name: 'Trajectory',
      description: 'Match progress of the expected tool trajectory and the actual call step table, expandable to compare arguments and results.',
    },
    {
      name: 'Scores',
      description: 'Each scorer’s dimension, value, label, and confidence, expandable for the grading rationale.',
    },
    {
      name: 'Logs',
      description: 'The complete session record classified by messages, tool calls, model requests, usage, and workspace changes.',
    },
    {
      name: 'Files',
      description: 'The workspace snapshot file tree on the left, preserved artifacts and file change records on the right.',
    },
  ],
  evidenceTitle: 'The five evidence subviews',
};

function Keys({ keys }: { keys: string[] }) {
  return (
    <span className="inline-flex flex-wrap items-center gap-1">
      {keys.map((key) => (
        <kbd
          key={key}
          className="rounded-md border bg-muted px-1.5 py-0.5 font-mono text-[0.72rem] font-medium text-foreground shadow-sm"
        >
          {key}
        </kbd>
      ))}
    </span>
  );
}

/**
 * Keyboard cheatsheet for the interactive report, mirroring the bindings in
 * internal/cli/tui_chrome.go, tui_filter.go and tui_detail.go.
 */
export function TuiKeymap({ scope = 'all' }: TuiKeymapProps) {
  const { locale } = useI18n();
  const copy = locale === 'en' ? en : zh;
  const visible =
    scope === 'all'
      ? copy.sections
      : copy.sections.filter((section) => section.scope === scope);

  return (
    <div className="not-prose my-6 space-y-4">
      {visible.map((section) => (
        <div key={section.scope} className="overflow-hidden rounded-xl border">
          <div className="border-b bg-muted/40 px-4 py-2.5">
            <div className="text-sm font-semibold">{section.title}</div>
            <p className="m-0 mt-0.5 text-xs text-muted-foreground">
              {section.intro}
            </p>
          </div>
          <table className="w-full border-collapse text-sm">
            <tbody>
              {section.rows.map((row, index) => (
                <tr
                  key={row.keys.join('+') + index}
                  className="border-b last:border-b-0"
                >
                  <td className="w-56 px-4 py-2.5 align-top">
                    <Keys keys={row.keys} />
                  </td>
                  <td className="px-4 py-2.5 align-top leading-relaxed text-muted-foreground">
                    {row.action}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {section.scope === 'detail' ? (
            <div className="border-t bg-muted/20 px-4 py-3">
              <div className="mb-1.5 text-xs font-medium text-muted-foreground">
                {copy.evidenceTitle}
              </div>
              <ol className="m-0 list-decimal space-y-1 pl-5 text-xs leading-relaxed text-muted-foreground">
                {copy.detailPanels.map((panel) => (
                  <li key={panel.name}>
                    <span className="font-medium text-foreground">{panel.name}</span>
                    {locale === 'en' ? ': ' : '：'}
                    {panel.description}
                  </li>
                ))}
              </ol>
            </div>
          ) : null}
        </div>
      ))}
    </div>
  );
}
