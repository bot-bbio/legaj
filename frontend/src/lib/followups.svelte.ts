import { get } from 'svelte/store';

import { api, type DueView, type FollowupDraft, type FollowupInput, type FollowupKind } from './api';
import { errorMessage } from './errors';
import { dueStore } from './stores/due';
import { mailClient } from './stores/mailClient';

/**
 * One follow-up's identity on a screen: its kind, its application and the
 * round it's about (0: none). A due item keeps its key through a kind
 * switch; a started one's follows its draft (FollowupSession.switchKind).
 */
export const followupKey = (d: Pick<DueView, 'kind' | 'appId' | 'roundId'>): string =>
  `${d.kind}:${d.appId}:${d.roundId}`;

/** The four kinds, in the order the pickers offer them (R84). */
export const FOLLOWUP_KINDS: readonly FollowupKind[] = ['applied_nudge', 'thank_you', 'check_in', 'custom'];

export const isKind = (k: string): k is FollowupKind =>
  k === 'applied_nudge' || k === 'thank_you' || k === 'check_in' || k === 'custom';

const LABELS: Record<FollowupKind, string> = {
  applied_nudge: 'Follow-up',
  thank_you: 'Thank-you',
  check_in: 'Check-in',
  custom: 'Custom follow-up',
};

/** A composer's title: "<label>: <company>". */
export const followupLabel = (kind: string): string => (isKind(kind) ? LABELS[kind] : 'Follow-up');

const NAMES: Record<FollowupKind, string> = {
  applied_nudge: 'Applied nudge',
  thank_you: 'Thank-you',
  check_in: 'Check-in',
  custom: 'Custom',
};

/** A kind's name in the pickers. */
export const kindName = (k: FollowupKind): string => NAMES[k];

/**
 * Guide it's premade directions for each kind (R87, D90 (a)). Each asks only
 * for a change of tone or length, which needs no facts beyond the draft
 * (D86); custom has none, as it starts from a direction the user types.
 */
export const GUIDE_CHIPS: Record<FollowupKind, readonly string[]> = {
  applied_nudge: ['Keep it short', 'Restate my interest', 'Ask about next steps'],
  thank_you: ['Keep it to two lines', 'Warmer', 'More formal'],
  check_in: ['Ask about the timeline', 'Keep it short', 'Restate my interest'],
  custom: [],
};

/** The text and model a guided rewrite replaced, which Undo restores (R87, D90 (c)). */
export interface GuideUndo {
  subject: string;
  body: string;
  model: string;
}

/** The name a follow-up goes by: its company, else its role (an application row works too). */
export const followupName = (d: Pick<DueView, 'company' | 'role'>): string =>
  d.company || d.role || 'Untitled application';

const plural = (n: number, word: string): string => `${n} ${word}${n === 1 ? '' : 's'}`;
const when = (iso: string): string =>
  new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });

/**
 * Why a due item is due, under its composer's title (R84): '' for a custom
 * follow-up and for one the user started, which aren't due.
 */
export function followupContext(d: DueView, started: boolean): string {
  if (started) return '';
  const who = d.interviewer ? ` · ${d.interviewer}` : '';
  switch (d.kind) {
    case 'thank_you':
      return `Interview ended ${when(d.dueSince)}${who}`;
    case 'applied_nudge':
      return `Applied ${plural(d.daysSince, 'day')} ago`;
    case 'check_in':
      // A check-in's days count from the start of its quiet spell (R86).
      return `No news for ${plural(d.daysSince, 'day')}${who}`;
  }
  return '';
}

/**
 * Whether a composer for `a` already shows `b`'s draft: the same key, or
 * check-ins of one application, which has one check-in draft whatever its
 * round (DI-28).
 */
const covers = (a: DueView, b: DueView): boolean =>
  followupKey(a) === followupKey(b) || (a.kind === 'check_in' && b.kind === 'check_in' && a.appId === b.appId);

const TAKEN = 'This job already has a draft of that kind. Send, skip or edit that one instead.';

/** A follow-up the user started on this screen (R84); `id` keeps its place in the list. */
export interface StartedFollowup {
  id: number;
  item: DueView;
}

const input = (d: FollowupDraft): FollowupInput => ({
  kind: d.kind,
  appId: d.appId,
  roundId: d.roundId,
  to: d.to,
  subject: d.subject,
  body: d.body,
  due: d.due,
  model: d.model, // the last guided rewrite's (R87): a save or a log never wipes it
});

/**
 * The follow-ups one screen is working on (R27, R29, R84): their drafts,
 * which are open for editing, which were opened in the mail client and wait
 * for the "Sent?" answer, each one's last error, and the follow-ups the user
 * started that aren't due. The Interviews tab and the job page each make
 * their own; every composer on the screen shares it, so Open all due opens
 * the drafts as the user edited them. LeGaJ never sends anything itself.
 */
export class FollowupSession {
  drafts = $state<Record<string, FollowupDraft>>({});
  editing = $state<Record<string, boolean>>({});
  opened = $state<Record<string, boolean>>({});
  errors = $state<Record<string, string>>({});
  /** What each draft's last guided rewrite replaced, while Undo can restore it (one step). */
  undo = $state<Record<string, GuideUndo>>({});
  busy = $state(false);
  /** Started follow-ups, oldest first; replaced whole on every change. */
  started = $state.raw<StartedFollowup[]>([]);

  /** The subject and body the backend last returned for each draft. */
  private returned: Record<string, { subject: string; body: string }> = {};
  /** Each draft's save in flight, which a switch waits for. */
  private saving: Record<string, Promise<void>> = {};
  private nextId = 1;

  private keep(key: string, d: FollowupDraft): void {
    this.drafts[key] = d;
    this.returned[key] = { subject: d.subject, body: d.body };
  }

  /** The saved or freshly rendered draft (a template, no AI). */
  private async ensureDraft(d: DueView): Promise<FollowupDraft | null> {
    const key = followupKey(d);
    const have = this.drafts[key];
    if (have) return have;
    if (!isKind(d.kind)) return null;
    const loaded = await api.followupDraft(d.kind, d.appId, d.roundId);
    this.keep(key, loaded);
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

  /** The due items listed now (the composers above the started ones). */
  private dueNow(): DueView[] {
    const s = get(dueStore);
    return s.status === 'ready' ? s.data : [];
  }

  /** Whether `d` is a follow-up the user started, not a due item. */
  isStarted(d: DueView): boolean {
    return this.started.some((s) => s.item === d);
  }

  /** The started follow-ups to list beside `due`: none that a due item's composer already shows. */
  shown(due: readonly DueView[]): StartedFollowup[] {
    return this.started.filter((s) => !due.some((d) => covers(d, s.item)));
  }

  /**
   * Writes a follow-up that isn't due (R84), drafted as a due one is. The
   * composer already showing it (a due one, or one started before) opens
   * instead, and none is added.
   */
  async start(item: DueView): Promise<void> {
    const due = this.dueNow();
    const open = [...due, ...this.shown(due).map((s) => s.item)].find((d) => covers(d, item));
    if (open) return this.show(open);
    this.started = [...this.started, { id: this.nextId++, item }];
    return this.show(item);
  }

  /**
   * Whether the text differs from what the backend last returned for this
   * draft, or the backend says the stored draft was edited (R84).
   */
  isEdited(key: string): boolean {
    const d = this.drafts[key];
    const returned = this.returned[key];
    if (!d) return false;
    return d.edited || !returned || d.subject !== returned.subject || d.body !== returned.body;
  }

  /** Saves edits and refreshes the draft's problems and warnings. */
  save(key: string): Promise<void> {
    const run = this.saveNow(key);
    this.saving[key] = run;
    return run;
  }

  private async saveNow(key: string): Promise<void> {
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

  /**
   * Switches a draft to another kind (R84): the backend renders that kind's
   * template, keeping the recipient and the round (none for a nudge). A due
   * item's composer keeps its key, as the backend finds its draft by the due
   * item; a started one's key follows the new kind and round, by which the
   * backend finds it, so a later Write of that kind opens it. A started one
   * is never switched onto a draft another composer shows. False when it
   * didn't switch: the error shows on the composer, the draft as it was.
   */
  async switchKind(d: DueView, kind: FollowupKind): Promise<boolean> {
    const key = followupKey(d);
    await this.saving[key];
    const draft = this.drafts[key];
    if (!draft) return false;
    const entry = this.started.find((s) => s.item === d);
    this.errors[key] = '';
    if (entry) {
      const target = { ...d, kind, roundId: kind === 'applied_nudge' ? 0 : d.roundId };
      const due = this.dueNow();
      const others = [...due, ...this.shown(due).filter((s) => s !== entry).map((s) => s.item)];
      if (followupKey(target) !== key && others.some((o) => covers(o, target))) {
        this.errors[key] = TAKEN;
        return false;
      }
    }
    this.busy = true;
    try {
      const next = await api.switchFollowup(input(draft), kind);
      // A template replaced the text, so a guided rewrite's Undo goes.
      Reflect.deleteProperty(this.undo, key);
      if (!entry) {
        this.keep(key, next);
        return true;
      }
      const item = { ...entry.item, kind: next.kind, roundId: next.roundId };
      const to = followupKey(item);
      this.started = this.started.map((s) => (s === entry ? { id: s.id, item } : s));
      this.move(key, to);
      this.keep(to, next);
      return true;
    } catch (err) {
      this.errors[key] = errorMessage(err);
      return false;
    } finally {
      this.busy = false;
    }
  }

  /**
   * Has Gemini rewrite the draft as shown the way `direction` asks (R87),
   * after the save in flight, as a switch waits. The rewrite replaces the
   * draft, and what it replaced becomes the one step Undo restores. The
   * text the backend last returned stays the template's, so the rewrite
   * counts as edited and a kind switch asks first. The loaded draft's
   * edited flag is kept, so a stored edited draft still asks after Undo.
   * On a failure the draft and the Undo step stay as they were, and the
   * error shows.
   */
  async guide(d: DueView, direction: string): Promise<void> {
    const key = followupKey(d);
    await this.saving[key];
    const draft = this.drafts[key];
    if (!draft) return;
    this.busy = true;
    this.errors[key] = '';
    try {
      const before: GuideUndo = { subject: draft.subject, body: draft.body, model: draft.model };
      const next = await api.guideFollowup(input(draft), direction);
      this.undo[key] = before;
      this.drafts[key] = { ...next, edited: draft.edited };
    } catch (err) {
      this.errors[key] = errorMessage(err);
    } finally {
      this.busy = false;
    }
  }

  /**
   * Undo (D90 (c)): stores the draft with the subject, body and model the
   * last guided rewrite replaced, then shows it, with the loaded draft's
   * edited flag (R84). One step: Undo then goes. If the save fails, the
   * error shows and Undo stays.
   */
  async undoGuide(d: DueView): Promise<void> {
    const key = followupKey(d);
    await this.saving[key];
    const draft = this.drafts[key];
    const before = this.undo[key];
    if (!draft || !before) return;
    this.busy = true;
    this.errors[key] = '';
    try {
      const saved = await api.saveFollowupDraft(input({ ...draft, ...before }));
      this.drafts[key] = { ...saved, edited: draft.edited };
      Reflect.deleteProperty(this.undo, key);
    } catch (err) {
      this.errors[key] = errorMessage(err);
    } finally {
      this.busy = false;
    }
  }

  /** The user changed the subject or body: Undo would throw that edit away, so it goes. */
  dropUndo(key: string): void {
    Reflect.deleteProperty(this.undo, key);
  }

  /** Every record keyed by composer. */
  private records(): Record<string, unknown>[] {
    return [this.drafts, this.editing, this.opened, this.errors, this.returned, this.saving, this.undo];
  }

  /** Moves one composer's state to a new key. */
  private move(from: string, to: string): void {
    if (from === to) return;
    for (const rec of this.records()) {
      if (from in rec) {
        rec[to] = rec[from];
        Reflect.deleteProperty(rec, from);
      }
    }
  }

  /** Forgets one composer's state. */
  private forget(key: string): void {
    for (const rec of this.records()) Reflect.deleteProperty(rec, key);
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

  /**
   * Records the answer to "Sent?" (or a skip), so it's no longer due. A
   * started follow-up leaves the list, and so does one a due item's
   * composer was showing; written again, either is a new draft. The logged
   * composer's own state goes too, so the same item falling due again (a
   * new quiet spell) opens a fresh draft, never the sent text. It first
   * waits for the save in flight, as a switch does: bindings run
   * concurrently, and a save landing after the log would store the logged
   * draft again, as a new draft. It's busy meanwhile, so a second answer
   * can't log it twice.
   */
  async log(d: DueView, status: 'sent' | 'skipped'): Promise<void> {
    const key = followupKey(d);
    this.busy = true;
    this.errors[key] = '';
    try {
      await this.saving[key];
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
        model: '',
      };
      await api.logFollowup(draft ? input(draft) : fallback, status);
      this.opened[key] = false;
      Reflect.deleteProperty(this.undo, key);
      const gone = this.started.filter((s) => s.item === d || covers(d, s.item));
      if (gone.length > 0) {
        this.started = this.started.filter((s) => !gone.includes(s));
        for (const s of gone) this.forget(followupKey(s.item));
      }
      await dueStore.refresh();
      // Once the list no longer shows it, so the open draft doesn't fold first.
      this.forget(key);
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
