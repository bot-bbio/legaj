import { beforeEach, describe, expect, it, vi } from 'vitest';

const api = { setWindowTheme: vi.fn<(a: string) => void>() };
vi.mock('./api', () => ({ api }));

const { applyAppearance, rememberedAppearance, toAppearance } = await import('./theme');

// Night mode waits for 3.1 (D120). These four pass it in as on, so the code
// that brings it back stays tested.
const root = document.documentElement;

describe('R76 appearance, with night mode on', () => {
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
    expect(applyAppearance('dark', root, true)).toBe('dark');
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(api.setWindowTheme).toHaveBeenLastCalledWith('dark');
    expect(rememberedAppearance()).toBe('dark');

    applyAppearance('system', root, true);
    expect(document.documentElement.dataset.theme).toBe('system');
    expect(api.setWindowTheme).toHaveBeenLastCalledWith('system');
    expect(rememberedAppearance()).toBe('system');
  });

  it('treats an unknown value as System', () => {
    applyAppearance('neon', root, true);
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
      expect(applyAppearance('light', root, true)).toBe('light');
      expect(document.documentElement.dataset.theme).toBe('light');
    } finally {
      setItem.mockRestore();
    }
  });
});

describe('R108 one look in 3.0', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    localStorage.clear();
    delete root.dataset.theme;
  });

  it('R108: System, Light, Dark and junk all show Daylight, and the title bar with them', () => {
    for (const stored of ['system', 'light', 'dark', 'neon', undefined, null]) {
      delete root.dataset.theme;
      api.setWindowTheme.mockClear();
      expect(applyAppearance(stored)).toBe('light');
      expect(root.dataset.theme).toBe('light');
      expect(api.setWindowTheme).toHaveBeenLastCalledWith('light');
    }
  });

  it("R108: the stored choice isn't rewritten", () => {
    localStorage.setItem('legaj.appearance', 'dark');
    applyAppearance(rememberedAppearance());
    expect(localStorage.getItem('legaj.appearance')).toBe('dark');
  });
});
