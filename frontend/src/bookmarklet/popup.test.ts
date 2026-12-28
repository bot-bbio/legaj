import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';

import popupPage from '../../../internal/clip/static/clip.html?raw';
import popupScript from '../../../internal/clip/static/clip.js?raw';
import { bookmarkletURL } from './bookmarklet';

/**
 * The popup's real page and script (R18, R100, D33), run in jsdom, alone and
 * then together with the real built bookmarklet. Go serves these same two
 * files.
 */

const PORT = 47123;
const POPUP_ORIGIN = `http://127.0.0.1:${PORT}`;
const JOB_ORIGIN = 'https://jobs.example.com';
const SESSION = 'ab'.repeat(16);

const $ = <T extends HTMLElement>(id: string): T => {
  const el = document.getElementById(id);
  if (!el) throw new Error(`no #${id}`);
  return el as T;
};
const status = (): string => $('status').textContent;
const retryButton = (): HTMLButtonElement => $<HTMLButtonElement>('retry');
const confirmButton = (): HTMLButtonElement => $<HTMLButtonElement>('confirm');

const snapshot = (over: Record<string, unknown> = {}): Record<string, unknown> => ({
  type: 'legaj-clip',
  v: 1,
  url: `${JOB_ORIGIN}/jobs/42`,
  title: 'Data Analyst | Contoso',
  jsonld: [],
  meta: {},
  h1: ['Data Analyst'],
  selection: '',
  text: 'The posting',
  ...over,
});

const newJob = { created: true, role: 'Data Analyst', company: 'Contoso' };

let opener: { postMessage: ReturnType<typeof vi.fn> };
let fetchMock: ReturnType<typeof vi.fn>;
let closeMock: ReturnType<typeof vi.fn>;
let addListener: ReturnType<typeof vi.spyOn>;

/** Loads the popup's page and runs its script, as a window opened by `from`. */
function openPopup(from: unknown): void {
  const page = new DOMParser().parseFromString(popupPage.replace('{{.Session}}', SESSION), 'text/html');
  document.head.innerHTML = page.head.innerHTML;
  document.body.innerHTML = page.body.innerHTML;
  vi.stubGlobal('opener', from);
  const run = eval;
  run(popupScript);
}

function send(data: unknown, source: unknown = opener, origin = JOB_ORIGIN): void {
  window.dispatchEvent(Object.assign(new Event('message'), { source, origin, data }));
}

function reply(httpStatus: number, body: unknown): void {
  fetchMock.mockResolvedValueOnce(new Response(JSON.stringify(body), { status: httpStatus }));
}

/** Waits for the save in flight to finish, without moving the clock. */
async function settle(): Promise<void> {
  for (let i = 0; i < 100 && status() === 'Saving…'; i++) await vi.advanceTimersByTimeAsync(0);
  expect(status()).not.toBe('Saving…');
}

/** The posted bodies, in order. */
function posted(): { session: string; page: Record<string, unknown> }[] {
  return fetchMock.mock.calls.map(([, init]) => JSON.parse((init as RequestInit).body as string) as { session: string; page: Record<string, unknown> });
}

beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'innerText', {
    configurable: true,
    get(this: HTMLElement) {
      return this.textContent;
    },
  });
});

beforeEach(() => {
  opener = { postMessage: vi.fn() };
  // A save nobody answers, unless the test gives a reply.
  fetchMock = vi.fn(() => new Promise<Response>(() => {}));
  vi.stubGlobal('fetch', fetchMock);
  closeMock = vi.fn();
  vi.stubGlobal('close', closeMock);
  addListener = vi.spyOn(window, 'addEventListener');
  // Each test is a new popup window, with nothing in its session storage.
  sessionStorage.clear();
  // Every test runs on a fake clock for the popup's timers (promises still
  // run), so a window one test saved can't close itself during the next.
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
});

afterEach(() => {
  // Each run of the script adds a listener; only this test's may hear the next.
  for (const [type, listener] of addListener.mock.calls) {
    if (type === 'message') window.removeEventListener(type, listener as EventListener);
  }
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('R18 popup', () => {
  it('says it is ready, with no data in the message', () => {
    openPopup(opener);
    expect(opener.postMessage).toHaveBeenCalledExactlyOnceWith({ type: 'legaj-ready', v: 1 }, '*');
  });

  it('explains when the job page cut the link (D33)', () => {
    openPopup(null);
    expect(status()).toMatch(/doesn't let LeGaJ read it/);
    expect(status()).toMatch(/Paste job/);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('says so when the job page never answers', () => {
    openPopup(opener);
    vi.advanceTimersByTime(8000);
    expect(status()).toMatch(/didn't answer/);
  });

  it('shows hostile page text as text', () => {
    openPopup(opener);
    send(snapshot({ h1: ['<img src=x onerror=alert(1)>'] }));
    expect($('page-title').textContent).toBe('<img src=x onerror=alert(1)>');
    expect(document.querySelector('img')).toBeNull();
  });

  it('listens only to the window that opened it', () => {
    openPopup(opener);
    send(snapshot(), { other: true });
    expect(status()).toMatch(/^Waiting/);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('takes only the first snapshot', () => {
    openPopup(opener);
    send(snapshot());
    send(snapshot({ h1: ['Something else'] }));
    expect($('page-title').textContent).toBe('Data Analyst');
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  // The preview and the stored row show this address, and any site can open
  // this window and claim to be LinkedIn. Only the browser's word counts.
  it('refuses a snapshot claiming to come from another site, and posts nothing', () => {
    openPopup(opener);
    send(snapshot({ url: 'https://www.linkedin.com/jobs/view/123' }), opener, 'https://evil.example');
    expect(status()).toMatch(/can't read/);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  // A sandboxed page's origin is 'null', and so is that of a made-up scheme.
  it('refuses a sandboxed page posing behind a made-up scheme, and posts nothing', () => {
    openPopup(opener);
    send(snapshot({ url: 'foo://www.linkedin.com/jobs/view/1' }), opener, 'null');
    expect(status()).toMatch(/can't read/);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it.each([
    ['another version', { v: 2 }],
    ['no address', { url: '' }],
    ['a bad address', { url: 'not a url' }],
    ['a title that is not text', { title: 7 }],
    ['text that is not text', { text: null }],
    ['too many JSON-LD blocks', { jsonld: new Array(21).fill('{}') }],
    ['too many headings', { h1: new Array(6).fill('x') }],
    ['a heading list that is not a list', { h1: 'Data Analyst' }],
    ['meta that is not a map', { meta: ['x'] }],
    ['a meta value that is not text', { meta: { 'og:title': 7 } }],
  ])('refuses %s, and posts nothing', (_, over) => {
    openPopup(opener);
    send(snapshot(over));
    expect(status()).toMatch(/can't read/);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('posts the session and only the fields LeGaJ reads', async () => {
    reply(200, { ok: true, result: newJob });
    openPopup(opener);
    send(snapshot({ cookies: 'whatever the page added' }));
    await settle();

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/clips');
    expect(init.method).toBe('POST');
    expect(init.headers).toEqual({ 'Content-Type': 'application/json' });
    const [body] = posted();
    expect(body?.session).toBe(SESSION);
    expect(body?.page).toEqual(snapshot());
  });

  it.each([
    ['a new job', { created: true, role: 'Analyst', company: 'Contoso' }, 'Saved to LeGaJ: Analyst at Contoso.'],
    ['a job already saved', { created: false, role: 'Analyst', company: 'Contoso' }, 'Already in your pipeline: Analyst at Contoso.'],
    ['a saved job with no details', { created: false, role: '', company: '' }, 'This job is already in your pipeline.'],
    ['a company being looked up', { created: true, role: 'Analyst', company: '', needsCompany: true, enriching: true }, 'Saved Analyst. LeGaJ is looking up the company name.'],
    ['a company to add by hand', { created: true, role: '', company: '', needsCompany: true, enriching: false }, 'Saved. Add the company name in LeGaJ.'],
  ])('reports %s', async (_, result, text) => {
    reply(200, { ok: true, result });
    openPopup(opener);
    send(snapshot());
    await settle();
    expect(status()).toBe(text);
    expect(retryButton().hidden).toBe(true);
  });

  it('says so when LeGaJ stops answering', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    openPopup(opener);
    send(snapshot());
    await settle();
    expect(status()).toMatch(/isn't answering/);
  });
});

describe('R100 the popup saves and closes by itself', () => {
  it('R100: there is no Save button', () => {
    openPopup(opener);
    expect(document.getElementById('save')).toBeNull();
    expect([...document.querySelectorAll('button')].every((b) => b.hidden)).toBe(true);
    expect(document.body.textContent).not.toMatch(/Save to LeGaJ/);
  });

  it('R100: a valid snapshot is saved with no click', () => {
    openPopup(opener);
    send(snapshot());
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(status()).toBe('Saving…');
    expect($('page-title').textContent).toBe('Data Analyst');
    expect($('page-host').textContent).toBe('jobs.example.com');
    expect($('preview').hidden).toBe(false);
  });

  it.each([
    ['a new job', newJob],
    ['a job whose company LeGaJ is looking up', { created: true, role: 'Analyst', company: '', needsCompany: true, enriching: true }],
  ])('R100: success closes the window after 1 second: %s', async (_, result) => {
    reply(200, { ok: true, result });
    openPopup(opener);
    send(snapshot());
    await settle();
    expect(status()).toMatch(/^Saved/);
    vi.advanceTimersByTime(999);
    expect(closeMock).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(closeMock).toHaveBeenCalledTimes(1);
  });

  it('R100: a duplicate stays open', async () => {
    reply(200, { ok: true, result: { created: false, role: 'Analyst', company: 'Contoso' } });
    openPopup(opener);
    send(snapshot());
    await settle();
    expect(status()).toBe('Already in your pipeline: Analyst at Contoso.');
    vi.advanceTimersByTime(60_000);
    expect(closeMock).not.toHaveBeenCalled();
  });

  it.each([
    [403, 'This clip window has expired. Click the bookmarklet again.'],
    [409, 'This job is already being saved.'],
    [413, 'This page is too large to clip.'],
    [422, 'LeGaJ found nothing to save on this page.'],
  ])('R100: a refusal (%i) stays open, with no Try again', async (code, message) => {
    reply(code, { ok: false, message });
    openPopup(opener);
    send(snapshot());
    await settle();
    expect(status()).toBe(message);
    expect(retryButton().hidden).toBe(true);
    vi.advanceTimersByTime(60_000);
    expect(closeMock).not.toHaveBeenCalled();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it.each([
    [429, 'Wait a moment and try again.'],
    [500, 'LeGaJ couldn’t save this. Try again.'],
    [503, 'LeGaJ couldn’t save this. Try again.'],
  ])('R100: a %i offers Try again, and the retry posts the same session', async (code, message) => {
    reply(code, { ok: false, message });
    openPopup(opener);
    send(snapshot());
    await settle();
    expect(status()).toBe(message);
    expect(retryButton().hidden).toBe(false);
    expect(retryButton().textContent).toBe('Try again');
    vi.advanceTimersByTime(60_000);
    expect(closeMock).not.toHaveBeenCalled();

    reply(200, { ok: true, result: newJob });
    retryButton().click();
    expect(retryButton().hidden).toBe(true);
    await settle();
    expect(status()).toBe('Saved to LeGaJ: Data Analyst at Contoso.');
    const [first, second] = posted();
    expect(second).toEqual(first);
    expect(second?.session).toBe(SESSION);
    vi.advanceTimersByTime(1000);
    expect(closeMock).toHaveBeenCalledTimes(1);
  });

  it('R100: Try again can fail again and still be offered', async () => {
    reply(429, { ok: false, message: 'Wait a moment and try again.' });
    reply(429, { ok: false, message: 'Wait a moment and try again.' });
    openPopup(opener);
    send(snapshot());
    await settle();
    retryButton().click();
    await settle();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(retryButton().hidden).toBe(false);
  });

  it('R100: no snapshot in 8 seconds stays open', () => {
    openPopup(opener);
    vi.advanceTimersByTime(60_000);
    expect(status()).toMatch(/didn't answer/);
    expect(closeMock).not.toHaveBeenCalled();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('R100: a page that cut the link stays open', () => {
    openPopup(null);
    vi.advanceTimersByTime(60_000);
    expect(closeMock).not.toHaveBeenCalled();
  });

  it('R100: a refused snapshot stays open', () => {
    openPopup(opener);
    send(snapshot({ url: 'https://www.linkedin.com/jobs/view/123' }), opener, 'https://evil.example');
    vi.advanceTimersByTime(60_000);
    expect(closeMock).not.toHaveBeenCalled();
  });

  it('R100: LeGaJ not answering stays open, with no Try again', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    openPopup(opener);
    send(snapshot());
    await settle();
    expect(status()).toMatch(/isn't answering/);
    expect(retryButton().hidden).toBe(true);
    vi.advanceTimersByTime(60_000);
    expect(closeMock).not.toHaveBeenCalled();
  });
});

describe('D103 one save per click: one automatic save per window', () => {
  it('D103: the window loaded again asks before saving, so a page that reloads it gets one row', async () => {
    reply(200, { ok: true, result: newJob });
    openPopup(opener);
    send(snapshot());
    await settle();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    // The job page sets the popup's location to /clip again: the same window.
    openPopup(opener);
    send(snapshot({ url: `${JOB_ORIGIN}/jobs/43` }));
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(status()).toBe('Save this job to LeGaJ?');
    expect(confirmButton().hidden).toBe(false);
    expect(confirmButton().textContent).toBe('Save this job');
    expect(document.activeElement).toBe(confirmButton());
    expect($('page-title').textContent).toBe('Data Analyst');
    vi.advanceTimersByTime(60_000);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    reply(200, { ok: true, result: newJob });
    confirmButton().click();
    expect(confirmButton().hidden).toBe(true);
    await settle();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(posted()[1]?.page.url).toBe(`${JOB_ORIGIN}/jobs/43`);
    expect(status()).toBe('Saved to LeGaJ: Data Analyst at Contoso.');
  });

  it('D103: a load while a save is still on its way asks too', () => {
    // The page doesn't wait for the answer: it reloads at once.
    openPopup(opener);
    send(snapshot());
    expect(fetchMock).toHaveBeenCalledTimes(1);
    openPopup(opener);
    send(snapshot({ url: `${JOB_ORIGIN}/jobs/43` }));
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(confirmButton().hidden).toBe(false);
    expect(retryButton().hidden).toBe(true);
  });

  it.each([
    ['a duplicate', 200, { ok: true, result: { created: false, role: 'Analyst', company: 'Contoso' } }],
    ['a refusal', 422, { ok: false, message: 'LeGaJ found nothing to save on this page.' }],
    ['a 429', 429, { ok: false, message: 'Wait a moment and try again.' }],
    ['a 500', 500, { ok: false, message: 'LeGaJ couldn’t save this. Try again.' }],
  ])('D103: after %s, which made no row, the next click in the same window saves by itself', async (_, code, body) => {
    reply(code, body);
    openPopup(opener);
    send(snapshot());
    await settle();
    // The user clicks the bookmarklet on the next job: the same named window.
    openPopup(opener);
    send(snapshot({ url: `${JOB_ORIGIN}/jobs/43` }));
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(confirmButton().hidden).toBe(true);
  });

  it('D103: after LeGaJ didn’t answer, the next click saves by itself', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    openPopup(opener);
    send(snapshot());
    await settle();
    openPopup(opener);
    send(snapshot());
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('D103: a window that can’t keep the mark asks before saving too', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('storage is off');
    });
    openPopup(opener);
    send(snapshot());
    expect(fetchMock).not.toHaveBeenCalled();
    expect(confirmButton().hidden).toBe(false);
  });
});

describe('R18 bookmarklet and popup together', () => {
  it('hands a real snapshot from the job page to the server, with no click', async () => {
    document.title = 'Data Analyst | Contoso';
    document.body.innerHTML = '<main><h1>Data Analyst</h1><p>The posting</p></main>';
    history.replaceState(null, '', '/jobs/42');
    const jobURL = location.href;

    // Two windows, joined the way the browser joins them: each message
    // arrives with the sender's window and origin.
    const page = { postMessage: (data: unknown) => send(data, popup, POPUP_ORIGIN) };
    const popup = {
      closed: false,
      close: vi.fn(),
      focus: vi.fn(),
      postMessage: (data: unknown, target: string) => {
        expect(target).toBe(POPUP_ORIGIN);
        send(data, page, location.origin);
      },
    };
    vi.stubGlobal('open', vi.fn(() => popup));
    vi.stubGlobal('alert', vi.fn());

    reply(200, { ok: true, result: newJob });
    const script = decodeURIComponent(bookmarkletURL(PORT).slice('javascript:'.length));
    const run = eval;
    run(script);
    openPopup(page);

    expect($('page-title').textContent).toBe('Data Analyst');
    await settle();
    const [body] = posted();
    expect(body?.session).toBe(SESSION);
    expect(body?.page).toMatchObject({ type: 'legaj-clip', v: 1, url: jobURL, title: 'Data Analyst | Contoso', h1: ['Data Analyst'] });
    expect(body?.page['text']).toContain('The posting');
    expect(status()).toBe('Saved to LeGaJ: Data Analyst at Contoso.');
  });
});
