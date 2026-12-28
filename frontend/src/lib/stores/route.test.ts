import { get } from 'svelte/store';
import { beforeEach, describe, expect, it } from 'vitest';

import {
  closeJob,
  discardAndLeave,
  guardLeave,
  isDetailsField,
  jobRoute,
  keepEditing,
  navigate,
  openJob,
  pendingLeave,
  route,
} from './route';

describe('R50 the job route', () => {
  beforeEach(() => {
    navigate('home');
  });

  it('opens the Pipeline tab on that job, from any tab', () => {
    openJob(4, 'letter');
    expect(get(route)).toBe('pipeline');
    expect(get(jobRoute)).toEqual({ id: 4, section: 'letter' });
  });

  it('opens on Details, with a field only when one is given (D63)', () => {
    openJob(4);
    expect(get(jobRoute)).toEqual({ id: 4, section: 'details' });
    openJob(4, 'details', 'notes');
    expect(get(jobRoute)).toEqual({ id: 4, section: 'details', focus: 'notes' });
  });

  it('any tab closes the job page, Pipeline included', () => {
    openJob(4);
    navigate('pipeline');
    expect(get(jobRoute)).toBeNull();
    expect(get(route)).toBe('pipeline');
  });

  it('Back closes the job page and stays in Pipeline', () => {
    openJob(4);
    closeJob();
    expect(get(jobRoute)).toBeNull();
    expect(get(route)).toBe('pipeline');
  });

  it('knows the four fields a table cell lands in', () => {
    expect(['company', 'role', 'location', 'notes', 'url', '', null, undefined].map(isDetailsField)).toEqual([
      true,
      true,
      true,
      true,
      false,
      false,
      false,
      false,
    ]);
  });
});

describe('R51 a move that would lose edits waits for the answer', () => {
  beforeEach(() => {
    navigate('home');
  });

  it('waits; Keep editing drops it; Discard changes makes it', () => {
    const release = guardLeave(() => true);
    openJob(4);
    expect(get(route)).toBe('home');
    expect(get(pendingLeave)).not.toBeNull();
    keepEditing();
    expect(get(pendingLeave)).toBeNull();
    expect(get(route)).toBe('home');

    openJob(4);
    discardAndLeave();
    expect(get(route)).toBe('pipeline');
    expect(get(jobRoute)).toEqual({ id: 4, section: 'details' });
    // The guard stays: the next job's edits are protected too.
    closeJob();
    expect(get(pendingLeave)).not.toBeNull();
    release();
  });

  it('moves at once when nothing would be lost', () => {
    const release = guardLeave(() => false);
    openJob(5, 'files');
    expect(get(jobRoute)).toEqual({ id: 5, section: 'files' });
    release();
  });

  it('the release ends the guard and drops a waiting move', () => {
    const release = guardLeave(() => true);
    navigate('files');
    release();
    expect(get(pendingLeave)).toBeNull();
    navigate('files');
    expect(get(route)).toBe('files');
  });
});
