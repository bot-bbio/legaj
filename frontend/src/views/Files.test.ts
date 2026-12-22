import { render, screen } from '@testing-library/svelte';
import { get } from 'svelte/store';
import { describe, expect, it } from 'vitest';

import { openFiles, takeFilesIntent } from '../lib/stores/filesIntent';
import { route } from '../lib/stores/route';
import Files from './Files.svelte';

describe('R58 Show in Files', () => {
  it('lands on the Files tab with the file selected, once', () => {
    openFiles({ select: 'C:\\Users\\ada\\Documents\\LeGaJ\\Cover Letters\\Acme - Dev v2.pdf' });
    expect(get(route)).toBe('files');
    render(Files);
    expect(screen.getByRole('status')).toHaveTextContent('Selected: Acme - Dev v2.pdf');
    // Taken as the tab opened: a later visit opens plain.
    expect(takeFilesIntent()).toBeNull();
  });
});
