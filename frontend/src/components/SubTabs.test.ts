import { render, screen, within } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';

import SubTabs from './SubTabs.svelte';

const tabs = [
  { id: 'basic', label: 'Basic' },
  { id: 'logistics', label: 'Logistics' },
] as const;

describe('R116 the sub-tabs', () => {
  it('are a named tab list, with the open one selected', () => {
    render(SubTabs, { props: { tabs, selected: 'logistics', name: 'demo', label: 'Demo sections', onselect: vi.fn() } });
    const list = screen.getByRole('tablist', { name: 'Demo sections' });
    expect(within(list).getAllByRole('tab').map((t) => [t.textContent.trim(), t.getAttribute('aria-selected')])).toEqual([
      ['Basic', 'false'],
      ['Logistics', 'true'],
    ]);
  });

  it("carry the ids the panel's label needs", () => {
    render(SubTabs, { props: { tabs, selected: 'basic', name: 'demo', label: 'Demo sections', onselect: vi.fn() } });
    const tab = screen.getByRole('tab', { name: 'Basic' });
    expect(tab.id).toBe('demo-tab-basic');
    expect(tab).toHaveAttribute('aria-controls', 'demo-panel');
  });

  it('a click asks for that tab', async () => {
    const onselect = vi.fn<(id: string) => void>();
    render(SubTabs, { props: { tabs, selected: 'basic', name: 'demo', label: 'Demo sections', onselect } });
    await userEvent.click(screen.getByRole('tab', { name: 'Logistics' }));
    expect(onselect.mock.calls).toEqual([['logistics']]);
  });
});
