'use strict';

// The LeGaJ clip popup (R18, R100). The bookmarklet opened this window from
// a job page, and that page sends its snapshot here with postMessage (D15,
// D33). A snapshot that passes the checks goes to LeGaJ on this computer at
// once: clicking the bookmarklet is the user's choice (D77). A new job closes
// the window a second later; anything else stays on screen (D103).
// Everything the page sends is untrusted: it's checked, and only ever shown
// as text.
(() => {
  const $ = (id) => document.getElementById(id);
  const session = document.querySelector('meta[name="legaj-session"]').content;
  // How long a saved job's result shows before the window closes (D110 (a)).
  const CLOSE_AFTER_MS = 1000;
  // One automatic save per window, so one click on a page is one row (D103,
  // D139). A page can load /clip into the window it opened again and again:
  // the mark is set before a save is sent, and a load that finds it asks,
  // and only the user can answer. A save that made no row (a duplicate, a
  // refusal, an error) takes the mark off, so the user's next click in this
  // window saves by itself. Storage it can't read counts as marked.
  const SAVED_MARK = 'legaj-saved';
  let page = null;

  function savedHere() {
    try {
      return sessionStorage.getItem(SAVED_MARK) !== null;
    } catch {
      return true;
    }
  }

  function markSaved() {
    try {
      sessionStorage.setItem(SAVED_MARK, '1');
    } catch {
      // savedHere reads unusable storage as marked already.
    }
  }

  function unmark() {
    try {
      sessionStorage.removeItem(SAVED_MARK);
    } catch {
      // As above.
    }
  }

  function setStatus(text, kind) {
    const el = $('status');
    el.textContent = text;
    el.className = 'status' + (kind ? ' ' + kind : '');
  }

  function hostOf(url) {
    try {
      return new URL(url).host;
    } catch {
      return '';
    }
  }

  // Only http(s) has a real origin. Any other scheme reads as 'null', the
  // same as a sandboxed sender, so it could pass for one.
  function originOf(url) {
    try {
      const u = new URL(url);
      return u.protocol === 'https:' || u.protocol === 'http:' ? u.origin : '';
    } catch {
      return '';
    }
  }

  function stringList(v, max) {
    return Array.isArray(v) && v.length <= max && v.every((s) => typeof s === 'string');
  }

  function valid(p) {
    return (
      p !== null &&
      typeof p === 'object' &&
      p.type === 'legaj-clip' &&
      p.v === 1 &&
      typeof p.url === 'string' &&
      typeof p.title === 'string' &&
      stringList(p.jsonld, 20) &&
      stringList(p.h1, 5) &&
      typeof p.selection === 'string' &&
      typeof p.text === 'string' &&
      p.meta !== null &&
      typeof p.meta === 'object' &&
      !Array.isArray(p.meta) &&
      Object.values(p.meta).every((v) => typeof v === 'string')
    );
  }

  function accept(p) {
    // Keep only the fields LeGaJ reads.
    page = { type: 'legaj-clip', v: 1, url: p.url, title: p.title, jsonld: p.jsonld, meta: p.meta, h1: p.h1, selection: p.selection, text: p.text };
    $('page-title').textContent = String(p.h1[0] || p.title || 'Untitled page').slice(0, 200);
    $('page-host').textContent = hostOf(p.url);
    $('preview').hidden = false;
    if (savedHere()) {
      setStatus('Save this job to LeGaJ?');
      $('confirm').hidden = false;
      $('confirm').focus();
      return;
    }
    save();
  }

  function describe(r) {
    const job = [r.role, r.company].filter((s) => typeof s === 'string' && s !== '').join(' at ');
    if (!r.created) {
      return job ? 'Already in your pipeline: ' + job + '.' : 'This job is already in your pipeline.';
    }
    if (r.needsCompany) {
      const saved = job ? 'Saved ' + job + '. ' : 'Saved. ';
      return saved + (r.enriching ? 'LeGaJ is looking up the company name.' : 'Add the company name in LeGaJ.');
    }
    return 'Saved to LeGaJ: ' + job + '.';
  }

  // save posts the snapshot with this window's single-use session. A retry
  // posts the same one: the server keeps it after a 429 or a 5xx (R18).
  async function save() {
    $('retry').hidden = true;
    markSaved();
    setStatus('Saving…');
    try {
      const res = await fetch('/api/clips', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ session: session, page: page }),
      });
      const body = await res.json().catch(() => ({}));
      if (res.ok && body.ok && body.result) {
        setStatus(describe(body.result), 'good');
        // Only a new job closes the window. "Already in your pipeline" stays,
        // so the user sees nothing new was added.
        if (body.result.created) {
          setTimeout(() => window.close(), CLOSE_AFTER_MS);
        } else {
          unmark();
        }
        return;
      }
      unmark();
      setStatus(typeof body.message === 'string' && body.message !== '' ? body.message : "LeGaJ couldn't save this clip.", 'bad');
      // Too many clips, or a problem on LeGaJ's side: this window can try
      // again. Anything else needs a fresh click on the bookmarklet.
      if (res.status === 429 || res.status >= 500) {
        $('retry').hidden = false;
        $('retry').focus();
      }
    } catch {
      unmark();
      setStatus("LeGaJ isn't answering. Make sure it's running, then click the bookmarklet again.", 'bad');
    }
  }

  $('retry').addEventListener('click', save);
  $('confirm').addEventListener('click', () => {
    $('confirm').hidden = true;
    save();
  });

  if (!window.opener) {
    // The job page cut the link to this window (Cross-Origin-Opener-Policy, C43).
    setStatus("This page doesn't let LeGaJ read it. Open the job's own page, or use Paste job in LeGaJ.", 'bad');
    return;
  }

  const timer = setTimeout(() => {
    if (page === null) {
      setStatus("The job page didn't answer. Reload it, then click the bookmarklet again.", 'bad');
    }
  }, 8000);

  window.addEventListener('message', (e) => {
    // Only the page that opened this window, and only its first snapshot.
    if (e.source !== window.opener || page !== null || !e.data || e.data.type !== 'legaj-clip') {
      return;
    }
    clearTimeout(timer);
    // The browser vouches for e.origin; the url is only the page's word, and
    // it's what the preview shows and the row stores.
    if (!valid(e.data) || originOf(e.data.url) !== e.origin) {
      setStatus("The page sent something LeGaJ can't read.", 'bad');
      return;
    }
    accept(e.data);
  });

  // "ready" carries no data, so any origin may hear it: the opener's origin
  // isn't known yet. The bookmarklet answers only a message from this origin.
  window.opener.postMessage({ type: 'legaj-ready', v: 1 }, '*');
})();
