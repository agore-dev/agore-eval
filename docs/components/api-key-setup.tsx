'use client';

import { useI18n } from 'fumadocs-ui/contexts/i18n';

export interface ApiKeySetupProps {
  /** Environment variable name, e.g. DEEPSEEK_API_KEY. */
  env: string;
  /** Provider name shown in the prompt, e.g. DeepSeek. */
  provider?: string;
  /** Optional supplementary note rendered as secondary text. */
  note?: string;
}

/**
 * Secure API key setup block: reads the key without echo, exports it into the
 * current shell, and never writes the value to shell history. The zsh and bash
 * commands differ in read flags, so both are shown instead of one broken line.
 */
export function ApiKeySetup({ env, provider, note }: ApiKeySetupProps) {
  const { locale } = useI18n();
  const label = provider ?? env;
  const zsh = `read -rs "${env}?${label} API key: " && export ${env} && echo "✓ ${env} is set"`;
  const bash = `read -rsp "${label} API key: " ${env} && export ${env} && echo -e "\\n✓ ${env} is set"`;
  const shells = [
    { name: 'zsh', command: zsh },
    { name: 'bash', command: bash },
  ];

  return (
    <div className="not-prose my-6 overflow-hidden rounded-none border border-foreground/20 bg-muted/30">
      <div className="flex flex-wrap items-center gap-2 border-b border-foreground/15 px-4 py-3">
        <code className="rounded-none border border-brand-periwinkle bg-brand-periwinkle-soft px-2 py-1 font-mono text-xs font-semibold text-brand-periwinkle-ink">
          {env}
        </code>
        <span className="text-xs text-muted-foreground">
          {locale === 'en'
            ? 'Write the environment variable securely (no echo, no shell history)'
            : '安全写入环境变量（不回显、不留存历史记录）'}
        </span>
      </div>
      <div className="divide-y">
        {shells.map((shell) => (
          <div key={shell.name} className="px-4 py-3">
            <div className="mb-1.5 text-xs font-medium text-muted-foreground">
              {shell.name}
            </div>
            <pre
              role="region"
              tabIndex={0}
              aria-label={locale === 'zh' ? `${shell.name} 命令` : `${shell.name} command`}
              className="m-0 overflow-x-auto whitespace-pre rounded-none border border-foreground/15 bg-[#0a0f17] px-3 py-2 font-mono text-xs leading-6 text-zinc-100"
            >
              <code>{shell.command}</code>
            </pre>
          </div>
        ))}
      </div>
      {note ? (
        <p className="m-0 border-t px-4 py-3 text-xs leading-relaxed text-muted-foreground">
          {note}
        </p>
      ) : null}
    </div>
  );
}
