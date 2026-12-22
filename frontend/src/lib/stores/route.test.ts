import { get } from 'svelte/store';
import { beforeEach, describe, expect, it } from 'vitest';

import { closeJob, isDetailsField, jobRoute, navigate, openJob, route } from './route';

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
