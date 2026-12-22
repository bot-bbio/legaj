import { beforeEach, describe, expect, it, vi } from 'vitest';

const api = { setWindowTheme: vi.fn<(a: string) => void>() };
vi.mock('./api', () => ({ api }));

const { applyAppearance, rememberedAppearance, toAppearance } = await import('./theme');

describe('R76 appearance', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    delete document.documentElement.dataset.theme;
  });

  it('is System unless Light or Dark is chosen', () => {
    expect(toAppearance('light')).toBe('light');
    expect(toAppearance('dark')).toBe('dark');
    for (const other of ['system', '', 'Dark', 'blue', undefined, null, 1]) {
      expect(toAppearance(other)).toBe('system');
    }
  });

  it('pins the page and the title bar to the chosen mode, and remembers it for the next start', () => {
    expect(rememberedAppearance()).toBe('system');
    expect(applyAppearance('dark')).toBe('dark');
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(api.setWindowTheme).toHaveBeenLastCalledWith('dark');
    expect(rememberedAppearance()).toBe('dark');

    applyAppearance('system');
    expect(document.documentElement.dataset.theme).toBe('system');
    expect(api.setWindowTheme).toHaveBeenLastCalledWith('system');
    expect(rememberedAppearance()).toBe('system');
  });

  it('treats an unknown value as System', () => {
    applyAppearance('neon');
    expect(document.documentElement.dataset.theme).toBe('system');
    expect(api.setWindowTheme).toHaveBeenLastCalledWith('system');
    localStorage.setItem('legaj.appearance', 'neon');
    expect(rememberedAppearance()).toBe('system');
  });

  it('still changes the colours when the title bar or storage refuses', () => {
    api.setWindowTheme.mockImplementation(() => {
      throw new Error('no window');
    });
    const setItem = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('storage off');
    });
    try {
      expect(applyAppearance('light')).toBe('light');
      expect(document.documentElement.dataset.theme).toBe('light');
    } finally {
      setItem.mockRestore();
    }
  });
});
