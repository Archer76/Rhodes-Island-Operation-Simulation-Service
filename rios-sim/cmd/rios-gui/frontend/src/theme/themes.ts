import type { ThemeDefinition } from './types';

export const prtsDarkTheme: ThemeDefinition = {
  id: 'prts-dark',
  name: 'PRTS 机能暗色',
  description: '深炭冷黑底色搭配机能青蓝强调，面向长时间战术推演。',
  colorScheme: 'dark',
  tokens: {
    '--rios-surface-canvas': '#0c0f14',
    '--rios-surface-panel': '#12171f',
    '--rios-surface-elevated': '#18202b',
    '--rios-surface-inset': '#0b0e13',

    '--rios-ink-primary': '#eff4fa',
    '--rios-ink-secondary': '#9fb0c3',
    '--rios-ink-muted': '#64748b',
    '--rios-ink-inverse': '#041520',

    '--rios-line-subtle': '#1f2836',
    '--rios-line-strong': '#2d3c50',
    '--rios-grid-line': 'rgba(255, 255, 255, 0.025)',

    '--rios-accent-primary': '#00b8e6',
    '--rios-accent-hover': '#22c7f0',
    '--rios-accent-deep': '#005f87',
    '--rios-accent-soft': 'rgba(0, 184, 230, 0.14)',

    '--rios-cta-hover-bg': '#f1f5f9',
    '--rios-cta-hover-ink': '#0f172a',

    '--rios-status-ok': '#34d399',
    '--rios-status-ok-soft': 'rgba(52, 211, 153, 0.14)',
    '--rios-status-warn': '#f2c94c',
    '--rios-status-warn-soft': 'rgba(242, 201, 76, 0.14)',
    '--rios-status-danger': '#e85d3f',
    '--rios-status-danger-soft': 'rgba(232, 93, 63, 0.16)',
    '--rios-status-info': '#38bdf8',
    '--rios-status-info-soft': 'rgba(56, 189, 248, 0.14)',

    '--rios-font-sans': '"Segoe UI", "Microsoft YaHei UI", "PingFang SC", system-ui, sans-serif',
    '--rios-font-display': '"Segoe UI", "Microsoft YaHei UI", system-ui, sans-serif',
    '--rios-font-mono': '"Cascadia Code", "JetBrains Mono", Consolas, monospace',

    '--rios-radius-control': '2px',
    '--rios-radius-panel': '3px',
    '--rios-shadow-panel': '0 2px 8px rgba(0, 0, 0, 0.28)',
    '--rios-shadow-elevated': '0 12px 32px rgba(0, 0, 0, 0.48)',
  },
};

export const rhodesLightTheme: ThemeDefinition = {
  id: 'rhodes-light',
  name: 'Rhodes 明快工程',
  description: '高对比度亮色工程基线，保留青蓝主色与锐利块面。',
  colorScheme: 'light',
  tokens: {
    '--rios-surface-canvas': '#eef2f6',
    '--rios-surface-panel': '#ffffff',
    '--rios-surface-elevated': '#f5f8fb',
    '--rios-surface-inset': '#e6ecf2',

    '--rios-ink-primary': '#0f172a',
    '--rios-ink-secondary': '#475569',
    '--rios-ink-muted': '#64748b',
    '--rios-ink-inverse': '#ffffff',

    '--rios-line-subtle': '#d8e0ea',
    '--rios-line-strong': '#b4c2d4',
    '--rios-grid-line': 'rgba(15, 23, 42, 0.035)',

    '--rios-accent-primary': '#0284c7',
    '--rios-accent-hover': '#0369a1',
    '--rios-accent-deep': '#075985',
    '--rios-accent-soft': 'rgba(2, 132, 199, 0.12)',

    '--rios-cta-hover-bg': '#0f172a',
    '--rios-cta-hover-ink': '#f8fafc',

    '--rios-status-ok': '#059669',
    '--rios-status-ok-soft': 'rgba(5, 150, 105, 0.12)',
    '--rios-status-warn': '#d97706',
    '--rios-status-warn-soft': 'rgba(217, 119, 6, 0.12)',
    '--rios-status-danger': '#dc2626',
    '--rios-status-danger-soft': 'rgba(220, 38, 38, 0.12)',
    '--rios-status-info': '#0284c7',
    '--rios-status-info-soft': 'rgba(2, 132, 199, 0.12)',

    '--rios-font-sans': '"Segoe UI", "Microsoft YaHei UI", "PingFang SC", system-ui, sans-serif',
    '--rios-font-display': '"Segoe UI", "Microsoft YaHei UI", system-ui, sans-serif',
    '--rios-font-mono': '"Cascadia Code", "JetBrains Mono", Consolas, monospace',

    '--rios-radius-control': '2px',
    '--rios-radius-panel': '3px',
    '--rios-shadow-panel': '0 1px 3px rgba(15, 23, 42, 0.06)',
    '--rios-shadow-elevated': '0 10px 28px rgba(15, 23, 42, 0.12)',
  },
};

export const BUILTIN_THEMES: ThemeDefinition[] = [prtsDarkTheme, rhodesLightTheme];
