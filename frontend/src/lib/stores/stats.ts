import { api } from '../api';
import { entityStore } from './entity';

/** Home's numbers (R45): counts, letters waiting, newest 5, next interview. */
export const statsStore = entityStore(['application', 'round', 'document'], () => api.pipelineStats());
