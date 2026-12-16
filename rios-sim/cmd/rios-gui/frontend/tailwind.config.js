/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      colors: {
        surface: {
          canvas: 'var(--rios-surface-canvas)',
          panel: 'var(--rios-surface-panel)',
          elevated: 'var(--rios-surface-elevated)',
          inset: 'var(--rios-surface-inset)',
        },
        ink: {
          primary: 'var(--rios-ink-primary)',
          secondary: 'var(--rios-ink-secondary)',
          muted: 'var(--rios-ink-muted)',
          inverse: 'var(--rios-ink-inverse)',
        },
        line: {
          subtle: 'var(--rios-line-subtle)',
          strong: 'var(--rios-line-strong)',
        },
        accent: {
          primary: 'var(--rios-accent-primary)',
          hover: 'var(--rios-accent-hover)',
          deep: 'var(--rios-accent-deep)',
          soft: 'var(--rios-accent-soft)',
        },
        cta: {
          'hover-bg': 'var(--rios-cta-hover-bg)',
          'hover-ink': 'var(--rios-cta-hover-ink)',
        },
        status: {
          ok: 'var(--rios-status-ok)',
          'ok-soft': 'var(--rios-status-ok-soft)',
          warn: 'var(--rios-status-warn)',
          'warn-soft': 'var(--rios-status-warn-soft)',
          danger: 'var(--rios-status-danger)',
          'danger-soft': 'var(--rios-status-danger-soft)',
          info: 'var(--rios-status-info)',
          'info-soft': 'var(--rios-status-info-soft)',
        },
      },
      fontFamily: {
        sans: ['var(--rios-font-sans)'],
        display: ['var(--rios-font-display)'],
        mono: ['var(--rios-font-mono)'],
      },
      borderRadius: {
        control: 'var(--rios-radius-control)',
        panel: 'var(--rios-radius-panel)',
      },
      boxShadow: {
        panel: 'var(--rios-shadow-panel)',
        elevated: 'var(--rios-shadow-elevated)',
      },
    },
  },
  plugins: [],
};
