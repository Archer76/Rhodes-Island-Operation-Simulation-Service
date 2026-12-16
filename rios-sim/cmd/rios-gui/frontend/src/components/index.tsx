import React from 'react';

export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';
export type ButtonSize = 'sm' | 'md';

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
}

const BUTTON_VARIANTS: Record<ButtonVariant, string> = {
  primary:
    'bg-accent-primary text-ink-inverse hover:bg-accent-hover border border-transparent font-semibold',
  secondary:
    'bg-surface-elevated text-ink-primary hover:border-line-strong border border-line-subtle',
  ghost:
    'bg-transparent text-ink-secondary hover:text-ink-primary hover:bg-surface-elevated border border-transparent',
  danger:
    'bg-status-danger-soft text-status-danger hover:border-status-danger border border-line-subtle font-medium',
};

const BUTTON_SIZES: Record<ButtonSize, string> = {
  sm: 'px-2.5 py-1 text-xs',
  md: 'px-3.5 py-1.5 text-sm',
};

export const Button: React.FC<ButtonProps> = ({
  variant = 'secondary',
  size = 'md',
  className = '',
  disabled,
  ...rest
}) => (
  <button
    disabled={disabled}
    className={`inline-flex items-center justify-center gap-1.5 rounded-control transition-colors focus:outline-none focus:ring-2 focus:ring-accent-primary/40 disabled:opacity-45 disabled:pointer-events-none ${BUTTON_VARIANTS[variant]} ${BUTTON_SIZES[size]} ${className}`}
    {...rest}
  />
);

/**
 * 机能风主行动大按钮：
 * 默认态：大块浅蓝 + 底部深蓝色条（58:4 比例）
 * Hover 态：高反差亮白底 + 底部浅蓝色条
 */
export const TacticalActionButton: React.FC<{
  eyebrow: string;
  title: string;
  onClick?: () => void;
  disabled?: boolean;
  className?: string;
}> = ({ eyebrow, title, onClick, disabled, className = '' }) => (
  <button
    type="button"
    onClick={onClick}
    disabled={disabled}
    className={`group relative w-full text-left overflow-hidden rounded-control bg-accent-primary text-ink-inverse hover:bg-cta-hover-bg hover:text-cta-hover-ink transition-colors duration-150 disabled:opacity-45 disabled:pointer-events-none ${className}`}
  >
    <div className="px-4 pt-3 pb-3.5 flex items-center justify-between gap-2">
      <div>
        <div className="font-mono text-[10px] font-bold tracking-[0.16em] opacity-75 group-hover:text-accent-primary group-hover:opacity-100 transition-colors">
          {eyebrow}
        </div>
        <div className="text-[15px] font-bold mt-0.5">{title}</div>
      </div>
      <span className="text-lg font-bold transition-transform group-hover:translate-x-1">→</span>
    </div>
    <div className="h-1 w-full bg-accent-deep group-hover:bg-accent-primary transition-colors" />
  </button>
);

/**
 * 右上角斜切青蓝勾选角标（用于卡片选中态）
 */
export const SelectedCornerBadge: React.FC = () => (
  <span className="pointer-events-none absolute top-0 right-0 w-7 h-7 overflow-hidden">
    <svg viewBox="0 0 28 28" className="w-full h-full">
      <polygon points="0,0 28,0 28,28" fill="var(--rios-accent-primary)" />
      <path
        d="M14 9 L18 13 L24 6"
        fill="none"
        stroke="var(--rios-ink-inverse)"
        strokeWidth="2.2"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  </span>
);

export type BadgeTone = 'neutral' | 'ok' | 'warn' | 'danger' | 'info' | 'accent';

const BADGE_TONES: Record<BadgeTone, string> = {
  neutral: 'bg-surface-elevated text-ink-secondary border-line-subtle',
  ok: 'bg-status-ok-soft text-status-ok border-transparent',
  warn: 'bg-status-warn-soft text-status-warn border-transparent',
  danger: 'bg-status-danger-soft text-status-danger border-transparent',
  info: 'bg-status-info-soft text-status-info border-transparent',
  accent: 'bg-accent-soft text-accent-primary border-transparent',
};

export const Badge: React.FC<{
  tone?: BadgeTone;
  className?: string;
  children: React.ReactNode;
}> = ({ tone = 'neutral', className = '', children }) => (
  <span
    className={`inline-flex items-center gap-1 px-2 py-0.5 text-xs font-medium rounded-control border ${BADGE_TONES[tone]} ${className}`}
  >
    {children}
  </span>
);

export const Card: React.FC<{
  className?: string;
  children: React.ReactNode;
}> = ({ className = '', children }) => (
  <div
    className={`bg-surface-panel border border-line-subtle rounded-panel shadow-panel ${className}`}
    style={{ padding: 'var(--rios-space-panel)' }}
  >
    {children}
  </div>
);

export const SectionHeader: React.FC<{
  eyebrow?: string;
  title: string;
  subtitle?: string;
  actions?: React.ReactNode;
}> = ({ eyebrow, title, subtitle, actions }) => (
  <div className="flex flex-wrap items-start justify-between gap-3 mb-4">
    <div>
      {eyebrow && (
        <div className="font-mono text-[10px] tracking-[0.2em] text-accent-primary uppercase">
          {eyebrow}
        </div>
      )}
      <h2 className="text-lg font-display font-bold text-ink-primary tracking-tight">{title}</h2>
      {subtitle && <p className="text-xs text-ink-muted mt-0.5">{subtitle}</p>}
    </div>
    {actions && <div className="flex items-center gap-2">{actions}</div>}
  </div>
);

export const Input: React.FC<React.InputHTMLAttributes<HTMLInputElement>> = ({
  className = '',
  ...rest
}) => (
  <input
    className={`w-full bg-surface-inset text-ink-primary placeholder:text-ink-muted border border-line-subtle rounded-control px-3 py-1.5 text-sm focus:outline-none focus:border-accent-primary ${className}`}
    {...rest}
  />
);

/**
 * 极细贯通战术进度线（取自图1/图3视觉语言）
 */
export const ProgressBar: React.FC<{
  value: number;
  max: number;
  label?: string;
}> = ({ value, max, label }) => {
  const pct = max > 0 ? Math.min(100, Math.max(0, Math.round((value / max) * 100))) : 0;
  return (
    <div className="space-y-2">
      <div className="flex items-baseline justify-between gap-3">
        <span className="text-xs text-ink-secondary truncate">{label || ''}</span>
        <span className="font-mono text-xl font-bold text-accent-primary tabular-nums">{pct}%</span>
      </div>
      <div className="relative h-[3px] w-full bg-line-subtle">
        <div
          className="h-full bg-accent-primary transition-all duration-200 relative"
          style={{ width: `${pct}%` }}
        >
          {pct > 0 && pct < 100 && (
            <span className="absolute right-0 top-1/2 -translate-y-1/2 translate-x-1/2 w-2 h-2 rounded-full bg-accent-primary" />
          )}
        </div>
      </div>
    </div>
  );
};

export const LogConsole: React.FC<{
  lines: Array<{ id: number; stream?: string; text: string }>;
  emptyText?: string;
  maxHeightClass?: string;
}> = ({ lines, emptyText = '暂无日志输出。', maxHeightClass = 'max-h-60' }) => {
  const containerRef = React.useRef<HTMLDivElement | null>(null);
  React.useEffect(() => {
    const el = containerRef.current;
    if (el) {
      el.scrollTop = el.scrollHeight;
    }
  }, [lines.length]);

  return (
    <div
      ref={containerRef}
      className={`bg-surface-inset border border-line-subtle rounded-control p-3 font-mono text-xs overflow-y-auto space-y-0.5 ${maxHeightClass}`}
    >
      {lines.length === 0 ? (
        <div className="text-ink-muted">{emptyText}</div>
      ) : (
        lines.map((ln) => (
          <div
            key={ln.id}
            className={
              ln.stream === 'stderr'
                ? 'text-status-warn whitespace-pre-wrap break-all'
                : 'text-ink-secondary whitespace-pre-wrap break-all'
            }
          >
            {ln.text}
          </div>
        ))
      )}
    </div>
  );
};

export const EmptyState: React.FC<{
  title: string;
  description?: string;
  action?: React.ReactNode;
}> = ({ title, description, action }) => (
  <div className="flex flex-col items-center justify-center text-center py-10 px-4 border border-dashed border-line-subtle rounded-panel bg-surface-inset/40">
    <p className="text-sm font-medium text-ink-primary">{title}</p>
    {description && <p className="text-xs text-ink-muted mt-1 max-w-md">{description}</p>}
    {action && <div className="mt-4">{action}</div>}
  </div>
);

/**
 * 森空岛二维码矩阵 SVG 渲染器（可供顶栏悬停浮层与账号页共用）
 */
export const QRMatrixSVG: React.FC<{ matrix: string[]; sizeClass?: string }> = ({
  matrix,
  sizeClass = 'w-40 h-40',
}) => {
  const n = matrix.length;
  if (n === 0) return null;
  const cells: React.ReactNode[] = [];
  for (let y = 0; y < n; y++) {
    const row = matrix[y];
    for (let x = 0; x < row.length; x++) {
      const ch = row[x];
      if (ch === '1' || ch === '#' || ch === 'X' || ch === '█') {
        cells.push(
          <rect key={`${x}-${y}`} x={x + 2} y={y + 2} width={1} height={1} fill="#000000" />
        );
      }
    }
  }
  return (
    <svg
      viewBox={`0 0 ${n + 4} ${n + 4}`}
      className={`${sizeClass} bg-white rounded-control p-1.5 border border-line-subtle`}
      shapeRendering="crispEdges"
    >
      <rect x={0} y={0} width={n + 4} height={n + 4} fill="#ffffff" />
      {cells}
    </svg>
  );
};
