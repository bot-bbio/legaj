import { api } from '../api';
import { entityStore } from './entity';

/** Every live application, newest first (R12). */
// A row carries whether a draft waits and its newest letter's version (R47,
// R48), and a draft or an approval changes only documents.
export const applicationsStore = entityStore(['application', 'document'], () => api.listApplications());
