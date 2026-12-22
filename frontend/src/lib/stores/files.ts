import { api } from '../api';
import { entityStore } from './entity';

/**
 * The save folder's files (R58). Letters and resume copies change with
 * their records (`document`, `resume`); choosing another folder is a
 * `settings` change. A file changed outside LeGaJ shows on the next load.
 */
export const filesStore = entityStore(['document', 'resume', 'settings'], () => api.listFiles());
