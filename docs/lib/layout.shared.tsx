import type { BaseLayoutProps } from 'fumadocs-ui/layouts/shared';
import { uiTranslations } from 'fumadocs-ui/i18n';
import { AgoreLogo, AgoreMark } from '@/components/agore/agore-logo';
import { AgoreLanguageSelect, AgoreLanguageSelectText } from '@/components/agore/agore-language-select';
import { AgoreDocsThemeSwitch } from '@/components/agore/agore-docs-theme-switch';
import { gitConfig } from './shared';
import { i18n } from './i18n';

export const translations = i18n
  .translations()
  .extend(uiTranslations())
  .add({
    zh: {
      displayName: '中文',
      'Ask AI(AI chat button)': '询问 AI',
      'Back to Home(404 not found page)': '返回首页',
      'Choose a language(language switcher)': '选择语言',
      'Close Banner(banner)(aria-label)': '关闭横幅',
      'Close Search(search dialog)(aria-label)': '关闭搜索',
      'Close Sidebar(aria-label)': '关闭侧边栏',
      'Close Sidebar(sidebar)(aria-label)': '关闭侧边栏',
      'Close(image zoom)(aria-label)': '关闭',
      'Collapse Sidebar(sidebar)(aria-label)': '折叠侧边栏',
      'Copied Anchor Link(heading anchor)(aria-label)': '已复制标题链接',
      'Copied Link(accordion)(aria-label)': '已复制链接',
      'Copied Markdown(page actions)': '已复制 Markdown',
      'Copied Text(code block)(aria-label)': '已复制文本',
      'Copy Anchor Link(heading anchor)(aria-label)': '复制标题链接',
      'Copy Link(accordion)(aria-label)': '复制链接',
      'Copy Markdown(page actions)': '复制 Markdown',
      'Copy Text(code block)(aria-label)': '复制文本',
      'Dark(theme switcher)(aria-label)': '深色',
      'Default(type table)': '默认',
      'Edit on GitHub(edit page)': '在 GitHub 上编辑',
      'Hide Sidebar(sidebar)': '隐藏侧边栏',
      'Image Viewer(image zoom)(aria-label)': '图片查看器',
      'Language(language switcher)': '语言',
      'Last updated on(page footer)': '最后更新于',
      'Layout Tab(layout tab trigger)': '布局标签',
      'Light(theme switcher)(aria-label)': '浅色',
      'Next Image(image zoom)(aria-label)': '下一张图片',
      'Next Page(pagination)': '下一页',
      'No Headings(table of contents)': '无标题',
      'No results found(search dialog)': '未找到结果',
      'On this page(table of contents)': '本页内容',
      'Open Search(search trigger)(aria-label)': '打开搜索',
      'Open Sidebar(aria-label)': '打开侧边栏',
      'Open Sidebar(sidebar)(aria-label)': '打开侧边栏',
      'Open in ChatGPT(page actions)': '在 ChatGPT 中打开',
      'Open in Claude(page actions)': '在 Claude 中打开',
      'Open in Cursor(page actions)': '在 Cursor 中打开',
      'Open in GitHub(page actions)': '在 GitHub 中打开',
      'Open in Scira AI(page actions)': '在 Scira AI 中打开',
      'Open(page actions)': '打开',
      'Options(aria-label)': '选项',
      'Page Not Found(404 not found page)': '页面未找到',
      'Parameters(type table)': '参数',
      'Previous Image(image zoom)(aria-label)': '上一张图片',
      'Previous Page(pagination)': '上一页',
      'Prop(type table)': '属性',
      'Read {url}, I want to ask questions about it.(page actions)': '阅读 {url}，我想就它提问。',
      'Returns(type table)': '返回值',
      'Search failed(search dialog)': '搜索失败',
      'Search failed, showing results for {query}(search dialog)': '搜索失败，显示 {query} 的结果',
      'Search(search dialog)': '搜索',
      'Search(search trigger)': '搜索',
      'Show Sidebar(sidebar)': '显示侧边栏',
      'Skip to Content(skip link)': '跳到正文',
      'System(theme switcher)(aria-label)': '跟随系统',
      'Table of Contents(inline table of contents)': '目录',
      'The page you are looking for might have been removed, had its name changed, or is temporarily unavailable.(404 not found page)':
        '页面可能已被移除、更名或暂时不可用。',
      'Theme(site menu)': '主题',
      'Toggle Menu(home layout header)(aria-label)': '切换菜单',
      'Toggle Theme(theme switcher)(aria-label)': '切换主题',
      'Type(type table)': '类型',
      'View as Markdown(page actions)': '以 Markdown 查看',
    },
  });

/**
 * Ecosystem menu shared by nav and footer. Every entry uses the standard
 * Agore mark; projects are told apart by name and description, with each
 * site's accent living in its own theme, not in the symbol.
 */
function ecosystemItems(locale: string) {
  const isZh = locale === 'zh';
  const projects = [
    {
      text: 'Agore',
      url: `https://agore.dev/${locale}`,
      description: isZh ? 'Agore 官网与博客' : 'Agore home and blog',
    },
    {
      text: 'Agore Skill',
      url: `https://skill.agore.dev/${locale}`,
      description: isZh ? 'Agent Skill 生命周期 CLI' : 'Agent Skill lifecycle CLI',
    },
    {
      text: 'Agore Eval',
      url: `https://eval.agore.dev/${locale}`,
      description: isZh ? '无侵入 Agent 评测框架' : 'Non-intrusive agent evaluation',
    },
  ];
  return projects.map((p) => ({
    icon: <AgoreMark className="size-5" />,
    text: p.text,
    description: p.description,
    url: p.url,
    external: true,
  }));
}

export function baseOptions(
  locale: string,
  { links = true }: { links?: boolean } = {},
): BaseLayoutProps {
  const isZh = locale === 'zh';
  return {
    nav: {
      title: (
        <AgoreLogo
          brandProduct="EVAL"
          href={null}
          sizeClassName="h-[20px] w-auto sm:h-[24px]"
        />
      ),
      url: `/${locale}`,
    },
    githubUrl: `https://github.com/${gitConfig.user}/${gitConfig.repo}`,
    slots: {
      languageSelect: {
        root: AgoreLanguageSelect,
        text: AgoreLanguageSelectText,
      },
      themeSwitch: AgoreDocsThemeSwitch,
    },
    ...(links
      ? {
          links: [
            {
              text: isZh ? '评估' : 'Evaluate',
              url: `/${locale}/evaluate`,
              active: 'url' as const,
            },
            {
              text: isZh ? '流量录制' : 'Recording',
              url: `/${locale}/recording`,
              active: 'url' as const,
            },
            {
              text: isZh ? '快速开始' : 'Quickstart',
              url: `/${locale}/quickstart`,
              active: 'url' as const,
            },
            {
              text: isZh ? '参考' : 'Reference',
              url: `/${locale}/docs`,
              active: 'nested-url' as const,
            },
            {
              type: 'menu' as const,
              text: isZh ? '生态' : 'Ecosystem',
              items: ecosystemItems(locale),
            },
          ],
        }
      : {}),
  };
}
