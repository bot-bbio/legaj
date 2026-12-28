import { api } from '../api';
import { entityStore } from './entity';

/**
 * The Gmail account a follow-up opens in (R89), which the open button names
 * (R107): the Gmail address setting, else a Gmail profile email, so it
 * reloads when either changes. "" for none.
 */
export const gmailAccountStore = entityStore(['settings', 'profile'], () => api.gmailAccount());
