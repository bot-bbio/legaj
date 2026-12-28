import { get, writable } from 'svelte/store';

import { navigate } from './route';

/** How the Files tab should open when another view sends the user there (R58). */
export interface FilesIntent {
  /** The file to select in the list, by its full path. */
  select: string;
}

const pending = writable<FilesIntent | null>(null);

/** Switches to the Files tab with a file selected (Show in Files, R58). */
export function openFiles(intent: FilesIntent): void {
  pending.set(intent);
  navigate('files');
}

/** The Files tab takes the intent once, as it opens; a later visit opens plain. */
export function takeFilesIntent(): FilesIntent | null {
  const intent = get(pending);
  pending.set(null);
  return intent;
}
