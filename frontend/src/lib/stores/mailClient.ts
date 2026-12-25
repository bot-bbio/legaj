import { writable } from 'svelte/store';

import type { MailClient } from '../api';

/**
 * Where a follow-up opens (R27): the user's mail client, chosen once per
 * device. The Interviews tab and the job page share the choice.
 */
export interface MailClientInfo {
  id: MailClient;
  label: string;
  /** The text of the button that opens a draft there. */
  action: string;
  /** Shown under the picker while this client is chosen (R88). */
  note?: string;
}

const GMAIL: MailClientInfo = { id: 'gmail', label: 'Gmail', action: 'Open in Gmail' };

export const MAIL_CLIENTS: readonly MailClientInfo[] = [
  GMAIL,
  { id: 'outlook', label: 'Outlook.com', action: 'Open in Outlook.com' },
  { id: 'outlook365', label: 'Outlook (work or school)', action: 'Open in Outlook' },
  {
    id: 'mailto',
    label: 'My mail app',
    action: 'Open in your mail app',
    // Windows picks the app a mailto: link opens; LeGaJ can't (D87).
    note: 'Opens your default mail app. To change it: Windows Settings › Apps › Default apps.',
  },
];

const KEY = 'legaj.mailClient';

/** The client's label and its open button's text; Gmail for an unknown id. */
export function mailClientInfo(id: string | null): MailClientInfo {
  return MAIL_CLIENTS.find((c) => c.id === id) ?? GMAIL;
}

function saved(): MailClient {
  try {
    return mailClientInfo(localStorage.getItem(KEY)).id;
  } catch {
    return GMAIL.id; // Storage unavailable: use the default.
  }
}

export const mailClient = writable<MailClient>(saved());

mailClient.subscribe((id) => {
  try {
    localStorage.setItem(KEY, id);
  } catch {
    // A per-device convenience only.
  }
});
