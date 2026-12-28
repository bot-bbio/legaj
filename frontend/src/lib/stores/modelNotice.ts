import { api } from '../api';
import { entityStore } from './entity';

/** Models Gemini stopped offering that the user hasn't been told about yet (R68). */
export const modelNoticeStore = entityStore(['settings'], () => api.modelNotice());
