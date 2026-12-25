import { get } from 'svelte/store';

import { api, type DueView, type FollowupDraft, type FollowupInput, type FollowupKind } from './api';
import { errorMessage } from './errors';
import { dueStore } from './stores/due';
import { mailClient } from './stores/mailClient';

/** One due follow-up's identity: an application's nudge, or a round's thank-you. */
export const followupKey = (d: Pick<DueView, 'kind' | 'appId' | 'roundId'>): string =>
  `${d.kind}:${d.appId}:${d.roundId}`;

export const followupLabel = (kind: string): string => (kind === 'thank_you' ? 'Thank-you' : 'Follow-up');

export const followupName = (d: DueView): string => d.company || d.role || 'Untitled application';

const isKind = (k: string): k is FollowupKind => k === 'applied_nudge' || k === 'thank_you';

const input = (d: FollowupDraft): FollowupInput => ({
  kind: d.kind,
  appId: d.appId,
  roundId: d.roundId,
  to: d.to,
  subject: d.subject,
  body: d.body,
  due: d.due,
});

/**
 * The follow-ups one screen is working on (R27, R29): their drafts, which
 * are open for editing, which were opened in the mail client and wait for
 * the "Sent?" answer, and each one's last error. The Interviews tab and the
 * job page each make their own; every composer on the screen shares it, so
 * Open all due opens the drafts as the user edited them. LeGaJ never sends
 * anything itself.
 */
export class FollowupSession {
  drafts = $state<Record<string, FollowupDraft>>({});
  editing = $state<Record<string, boolean>>({});
  opened = $state<Record<string, boolean>>({});
  errors = $state<Record<string, string>>({});
  busy = $state(false);

  /** The saved or freshly rendered draft (a template, no AI). */
  private async ensureDraft(d: DueView): Promise<FollowupDraft | null> {
    const key = followupKey(d);
    const have = this.drafts[key];
    if (have) return have;
    if (!isKind(d.kind)) return null;
    const loaded = await api.followupDraft(d.kind, d.appId, d.roundId);
    this.drafts[key] = loaded;
    return loaded;
  }

  /** Shows the draft, or hides it when shown already (Write / Hide draft). */
  async toggle(d: DueView): Promise<void> {
    const key = followupKey(d);
    if (this.editing[key]) {
      this.editing[key] = false;
      return;
    }
    await this.show(d);
  }

  /** Loads the draft and shows it, ready to edit. */
  async show(d: DueView): Promise<void> {
    const key = followupKey(d);
    this.errors[key] = '';
    try {
      await this.ensureDraft(d);
      this.editing[key] = true;
    } catch (err) {
      this.errors[key] = errorMessage(err);
    }
  }

  /** Saves edits and refreshes the draft's problems and warnings. */
  async save(key: string): Promise<void> {
    const d = this.drafts[key];
    if (!d) return;
    try {
      const v = await api.saveFollowupDraft(input(d));
      const current = this.drafts[key];
      if (current) {
        current.problems = v.problems;
        current.warnings = v.warnings;
      }
      this.errors[key] = '';
    } catch (err) {
      this.errors[key] = errorMessage(err);
    }
  }

  /** Opens one draft in the chosen mail client, then asks "Sent?". */
  async openOne(d: DueView): Promise<void> {
    const key = followupKey(d);
    const draft = this.drafts[key];
    if (!draft) return;
    this.busy = true;
    this.errors[key] = '';
    try {
      await api.openCompose(input(draft), get(mailClient));
      this.opened[key] = true;
    } catch (err) {
      this.errors[key] = errorMessage(err);
    } finally {
      this.busy = false;
    }
  }

  /**
   * Opens every draft that's ready (R27). Drafts that still need fixing are
   * skipped; the result names each one not opened, with why.
   */
  async openAll(items: readonly DueView[]): Promise<string[]> {
    this.busy = true;
    const skipped: string[] = [];
    try {
      for (const d of items) {
        try {
          const draft = await this.ensureDraft(d);
          if (!draft) continue;
          if (draft.problems.length > 0) {
            skipped.push(`${followupName(d)}: ${draft.problems[0] ?? ''}`);
            continue;
          }
          await api.openCompose(input(draft), get(mailClient));
          this.opened[followupKey(d)] = true;
        } catch (err) {
          skipped.push(`${followupName(d)}: ${errorMessage(err)}`);
        }
      }
    } finally {
      this.busy = false;
    }
    return skipped;
  }

  /** Records the answer to "Sent?" (or a skip), so it's no longer due. */
  async log(d: DueView, status: 'sent' | 'skipped'): Promise<void> {
    const key = followupKey(d);
    this.busy = true;
    this.errors[key] = '';
    try {
      const draft = this.drafts[key];
      // No draft loaded: the backend works out the due item from the kind.
      const fallback: FollowupInput = {
        kind: d.kind,
        appId: d.appId,
        roundId: d.roundId,
        to: '',
        subject: '',
        body: '',
        due: { kind: '', roundId: 0 },
      };
      await api.logFollowup(draft ? input(draft) : fallback, status);
      this.opened[key] = false;
      await dueStore.refresh();
    } catch (err) {
      this.errors[key] = errorMessage(err);
    } finally {
      this.busy = false;
    }
  }

  /** "Not yet": the draft stays due and can be opened again. */
  notYet(d: DueView): void {
    this.opened[followupKey(d)] = false;
  }
}
