import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { BUILTIN_THEMES } from './themes';
import type { LayoutDensity, ThemeContextValue, ThemeDefinition } from './types';

const STORAGE_THEME_KEY = 'rios.gui.theme';
const STORAGE_DENSITY_KEY = 'rios.gui.density';

const ThemeContext = createContext<ThemeContextValue | null>(null);

function applyThemeToDOM(theme: ThemeDefinition, density: LayoutDensity) {
  const root = document.documentElement;
  root.dataset.theme = theme.id;
  root.dataset.density = density;
  root.style.colorScheme = theme.colorScheme;

  for (const [key, value] of Object.entries(theme.tokens)) {
    root.style.setProperty(key, value);
  }
}

export const ThemeProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [themes, setThemes] = useState<ThemeDefinition[]>(BUILTIN_THEMES);
  const [activeId, setActiveId] = useState<string>(() => {
    try {
      return localStorage.getItem(STORAGE_THEME_KEY) || BUILTIN_THEMES[0].id;
    } catch {
      return BUILTIN_THEMES[0].id;
    }
  });
  const [density, setDensityState] = useState<LayoutDensity>(() => {
    try {
      const saved = localStorage.getItem(STORAGE_DENSITY_KEY);
      return saved === 'compact' ? 'compact' : 'comfortable';
    } catch {
      return 'comfortable';
    }
  });

  const activeTheme = useMemo(
    () => themes.find((t) => t.id === activeId) ?? themes[0],
    [themes, activeId]
  );

  useEffect(() => {
    applyThemeToDOM(activeTheme, density);
  }, [activeTheme, density]);

  const setTheme = useCallback((id: string) => {
    setActiveId(id);
    try {
      localStorage.setItem(STORAGE_THEME_KEY, id);
    } catch {
      // ignore storage errors
    }
  }, []);

  const setDensity = useCallback((next: LayoutDensity) => {
    setDensityState(next);
    try {
      localStorage.setItem(STORAGE_DENSITY_KEY, next);
    } catch {
      // ignore storage errors
    }
  }, []);

  const registerTheme = useCallback((theme: ThemeDefinition) => {
    setThemes((prev) => {
      const idx = prev.findIndex((t) => t.id === theme.id);
      if (idx >= 0) {
        const next = [...prev];
        next[idx] = theme;
        return next;
      }
      return [...prev, theme];
    });
  }, []);

  const value = useMemo<ThemeContextValue>(
    () => ({ activeTheme, themes, density, setTheme, setDensity, registerTheme }),
    [activeTheme, themes, density, setTheme, setDensity, registerTheme]
  );

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
};

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) {
    throw new Error('useTheme must be used inside ThemeProvider');
  }
  return ctx;
}
