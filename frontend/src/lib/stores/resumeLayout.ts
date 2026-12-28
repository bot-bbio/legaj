import { api } from '../api';
import { entityStore } from './entity';

/**
 * Arrange sections (R121): the sections the saved profile prints and the
 * groups among them, read again when the profile or the settings change.
 */
export const resumeLayoutStore = entityStore(['profile', 'settings'], () => api.resumeLayout());
