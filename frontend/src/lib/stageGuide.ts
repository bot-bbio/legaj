import type { Stage } from './api';

/** One stage in Help › Stages (R115). */
export interface StageGuideRow {
  stage: Stage;
  /** What the stage means. */
  means: string;
  /** LeGaJ makes this move by itself (internal/pipeline/stage.go). */
  automatic: boolean;
  /** How a job gets there; an automatic one says when. */
  how: string;
}

/** The eight stages, in pipeline order. */
export const STAGE_GUIDE: readonly StageGuideRow[] = [
  { stage: 'lead', means: 'Saved, nothing sent yet.', automatic: false, how: 'Every clipped or pasted job starts here.' },
  { stage: 'ready', means: 'Materials done, ready to apply.', automatic: true, how: 'when everything you chose for a Lead is approved' },
  { stage: 'applied', means: 'You sent the application.', automatic: false, how: 'You set this. Follow-ups count from here.' },
  { stage: 'interviewing', means: 'At least one round is booked.', automatic: true, how: 'when you add the first interview round to a Lead, Ready or Applied job' },
  { stage: 'offer', means: 'They made an offer.', automatic: false, how: 'You set this.' },
  { stage: 'rejected', means: 'They said no.', automatic: false, how: 'You set this.' },
  { stage: 'withdrawn', means: 'You pulled out.', automatic: false, how: 'You set this.' },
  { stage: 'ghosted', means: 'They stopped replying.', automatic: false, how: 'You set this.' },
];
