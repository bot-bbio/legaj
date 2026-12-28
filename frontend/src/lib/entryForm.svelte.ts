import { getContext, setContext } from 'svelte';

/** Finishes what a field in an entry's form still holds; false keeps the form open. */
type Finish = () => boolean;

const KEY = Symbol('entry form');

/** An entry's form (R113): returns what Done runs first, true when every field is finished. */
export function createEntryForm(): () => boolean {
  const fields: Finish[] = [];
  setContext(KEY, fields);
  return () => fields.every((finish) => finish());
}

/** Called by a field as it starts, for text it holds that isn't in the entry yet. Does nothing outside an entry's form. */
export function onEntryDone(finish: Finish): void {
  const fields = getContext<Finish[] | undefined>(KEY);
  if (!fields) return;
  $effect(() => {
    fields.push(finish);
    return () => {
      fields.splice(fields.indexOf(finish), 1);
    };
  });
}
