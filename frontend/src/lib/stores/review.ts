import { api } from '../api';
import { entityStore } from './entity';

/**
 * Letters in progress (R23, R52): generation jobs and drafts awaiting
 * review, which the rows and the job page's Letter section follow. Jobs
 * report progress as `job` changes; approving a draft is a `document`
 * change; deleting a row is an `application` change.
 */
export const reviewStore = entityStore(['job', 'document', 'application'], () => api.reviewQueue());
