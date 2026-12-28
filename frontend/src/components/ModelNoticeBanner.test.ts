import { render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { EntityChange } from '../lib/events';

const listeners = vi.hoisted(() => new Set<(c: EntityChange) => void>());
vi.mock('../lib/events', () => ({
  onEntityChanged: (cb: (c: EntityChange) => void) => {
    listeners.add(cb);
    return () => listeners.delete(cb);
  },
}));

const api = {
  modelNotice: vi.fn<() => Promise<string[]>>(),
  dismissModelNotice: vi.fn<() => Promise<void>>(() => Promise.resolve()),
};
vi.mock('../lib/api', () => ({ api }));

const { default: ModelNoticeBanner } = await import('./ModelNoticeBanner.svelte');

describe('R68 model notice', () => {
  beforeEach(() => vi.clearAllMocks());

  it('says once which model Gemini stopped offering, until OK', async () => {
    const user = userEvent.setup();
    api.modelNotice.mockResolvedValue(['gemini-3.1-flash-lite']);
    render(ModelNoticeBanner);
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Gemini no longer offers gemini-3.1-flash-lite, so LeGaJ moved on to the next model on its list.',
    );
    await user.click(screen.getByRole('button', { name: 'OK' }));
    expect(api.dismissModelNotice).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('names every model that went, in one sentence', async () => {
    api.modelNotice.mockResolvedValue(['gemini-a-flash', 'gemini-b-flash', 'gemini-c-flash']);
    render(ModelNoticeBanner);
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Gemini no longer offers gemini-a-flash, gemini-b-flash and gemini-c-flash, so LeGaJ moved on to the next model on its list.',
    );
  });

  it('appears when a model goes while LeGaJ is open', async () => {
    api.modelNotice.mockResolvedValue([]);
    render(ModelNoticeBanner);
    await waitFor(() => expect(api.modelNotice).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    api.modelNotice.mockResolvedValue(['gemini-3.1-flash-lite']);
    for (const cb of listeners) cb({ entity: 'settings', ids: [] });
    expect(await screen.findByRole('status')).toHaveTextContent('gemini-3.1-flash-lite');
  });

  it('stays up if the dismissal fails, so the notice is not lost', async () => {
    const user = userEvent.setup();
    api.modelNotice.mockResolvedValue(['gemini-3.1-flash-lite']);
    api.dismissModelNotice.mockRejectedValueOnce('disk full');
    render(ModelNoticeBanner);
    await user.click(await screen.findByRole('button', { name: 'OK' }));
    expect(screen.getByRole('status')).toBeInTheDocument();
  });
});
