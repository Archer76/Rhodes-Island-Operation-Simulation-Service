export type ColorScheme = 'dark' | 'light';
export type LayoutDensity = 'compact' | 'comfortable';

/**
 * 语义化外观设计 Token 契约。
 * 所有业务组件与页面只消费语义类，严禁硬编码具体色值。
 */
export interface ThemeTokens {
  '--rios-surface-canvas': string;
  '--rios-surface-panel': string;
  '--rios-surface-elevated': string;
  '--rios-surface-inset': string;

  '--rios-ink-primary': string;
  '--rios-ink-secondary': string;
  '--rios-ink-muted': string;
  '--rios-ink-inverse': string;

  '--rios-line-subtle': string;
  '--rios-line-strong': string;
  '--rios-grid-line': string;

  '--rios-accent-primary': string;
  '--rios-accent-hover': string;
  '--rios-accent-deep': string;
  '--rios-accent-soft': string;

  '--rios-cta-hover-bg': string;
  '--rios-cta-hover-ink': string;

  '--rios-status-ok': string;
  '--rios-status-ok-soft': string;
  '--rios-status-warn': string;
  '--rios-status-warn-soft': string;
  '--rios-status-danger': string;
  '--rios-status-danger-soft': string;
  '--rios-status-info': string;
  '--rios-status-info-soft': string;

  '--rios-font-sans': string;
  '--rios-font-display': string;
  '--rios-font-mono': string;

  '--rios-radius-control': string;
  '--rios-radius-panel': string;
  '--rios-shadow-panel': string;
  '--rios-shadow-elevated': string;
}

export interface ThemeDefinition {
  id: string;
  name: string;
  description: string;
  colorScheme: ColorScheme;
  tokens: ThemeTokens;
  className?: string;
}

export interface ThemeContextValue {
  activeTheme: ThemeDefinition;
  themes: ThemeDefinition[];
  density: LayoutDensity;
  setTheme: (id: string) => void;
  setDensity: (density: LayoutDensity) => void;
  registerTheme: (theme: ThemeDefinition) => void;
}
