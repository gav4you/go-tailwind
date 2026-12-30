// Keeps a page up to date while the app runs in development. The server sends
// its state when this script connects and after every change: which stylesheet
// is current, why the last build failed, and a mark that changes whenever
// pages have to load again (the app restarted, or a template changed).
(() => {
  const script = document.currentScript;
  // htmx and Turbo run it once more if it is in the part of the next page that they put into this one.
  if (window[script.src]) return;
  window[script.src] = true;
  const at = (file) => new URL(file, script.src).href;
  const sheets = at('app.');
  let started = performance.now(); // when the page was there
  const asked = Date.now() - started; // when the browser asked for it
  document.addEventListener('DOMContentLoaded', () => (started = performance.now()));
  let page = script.dataset.page;
  let failure = ''; // why this page did not load again
  let heard = ''; // the state that this page follows
  let events, retry, silence, notice;

  // This tab remembers in sessionStorage:
  //   - by address, what a page leaves for the one that comes after it from
  //     there: { page, times } when it loads itself again, for which mark and
  //     how many times in a row, or { form, from }, when it sent a form there,
  //     and its place in the tab's history;
  //   - by the place in the tab's history, that the page there answers a form,
  //     for when someone goes back to it or loads it again. The browser does not
  //     tell the page;
  //   - the files that change whenever a page loads.
  const key = (name) => `go4wind ${sheets} ${name}`;
  const recall = (name) => JSON.parse(sessionStorage.getItem(key(name)));
  const remember = (name, value) => sessionStorage.setItem(key(name), JSON.stringify(value));
  const forget = (name) => sessionStorage.removeItem(key(name));
  let before = {}; // what the page before left for this one
  let answer = false; // this page answers a form
  let files = [];
  // Before version 4, htmx keeps a copy of a page when it puts the next one into it, and shows
  // that when someone goes back. Once templates have changed, it is old.
  const forgetCopies = () => {
    for (const storage of [localStorage, sessionStorage]) storage.removeItem('htmx-history-cache');
  };
  // A script such as htmx or Turbo gave the page an address. Then the browser asks for that when
  // it loads the page again, and does not send the form.
  let isPushed = false;
  try {
    const { type, redirectCount } = performance.getEntriesByType('navigation')[0];
    const { key: place, index } = window.navigation?.currentEntry ?? {}; // its id is another one in Safari each time
    before = recall(location.href) ?? {};
    forget(location.href);
    if (before.page && type !== 'reload') before = {}; // the page it was for did not come
    if (before.page) forgetCopies(); // htmx may have made one before this page was there
    if (type === 'navigate' || redirectCount) forget(place); // the page there before, or a form that led to this one
    // The note is an old one if the answer had no script, such as an error. Then
    // someone went back, or opened the page once more. But they can also have gone
    // back before the script ran, and now forward to the answer.
    const isAnswer = type === 'navigate' ? Math.abs(asked - before.form) < 3000
      : before.form && (type === 'reload' || window.navigation.entries()[index - 1]?.key === before.from);
    if (isAnswer && !redirectCount) remember(place, true);
    if (history.state) forget(place); // such a script was here before
    answer = recall(place) ?? false;
    window.navigation?.addEventListener('currententrychange', ({ navigationType }) => {
      const place = window.navigation.currentEntry.key;
      if (isPushed && navigationType !== 'traverse') forget(place);
      else if (answer && navigationType === 'push') remember(place, true); // a link inside the page
      answer = recall(place) ?? false;
      // Another page can be in the place of this one now, or only another part of it shows.
      if (failure && navigationType !== 'replace') page = heard = failure = '';
    });
    if (type === 'reload' && !before.page) forget('files'); // someone loads the page again
    files = recall('files') ?? [];
  } catch {
    // The browser keeps nothing for this page. New styles show all the same.
  }
  let leaving = 0; // until when another page may come, to which someone goes
  const leave = (ms) => (leaving = Math.max(leaving, performance.now() + ms));
  window.navigation?.addEventListener('navigate', ({ navigationType, hashChange, destination, formData }) => {
    if (formData) remember(destination.url, { form: Date.now(), from: window.navigation.currentEntry.key });
    if (navigationType !== 'reload' && !destination.sameDocument) leave(5000);
    // Or it is a link to the place in the page where the browser is already.
    isPushed = destination.sameDocument && !hashChange && !(destination.url === location.href && /#/.test(destination.url));
  });
  // The browser sends a form a moment after this, and Safari opens a link's page like that too. It
  // forgets that if the page loads again in between. Older ones have no event for what follows.
  window.addEventListener('submit', ({ defaultPrevented }) => {
    if (defaultPrevented) return;
    leave(window.navigation ? 1000 : 5000);
    // Once the page has begun to load again, Safari goes on with that instead of the form.
    if (isOld && navigator.vendor.startsWith('Apple')) {
      window.stop();
      again();
    }
  });
  window.addEventListener('click', ({ isTrusted }) => {
    leave(1000);
    if (isTrusted) before = {}; // someone is here, so the page did not load again so often by itself
  }, true);
  // Its next version does not come if someone goes back inside the page just then, or to another
  // page and returns. Then ask for it once more when the app says its state again.
  let isOld = false;
  const again = () => {
    if (isOld) page = heard = '';
    isOld = false;
  };
  window.navigation?.addEventListener('currententrychange', again);
  window.addEventListener('pageshow', () => {
    leaving = 0; // someone came back
    again();
  });

  function follow(state) {
    if (state.page !== page) {
      page = state.page;
      reload(state);
    } else if (state.css) {
      load(at(state.css));
    }
    if (state.error) {
      // Next to the body, because scripts such as htmx and Turbo put the next page into this one.
      show('The stylesheet did not build, so this page keeps the last good one:\n\n' + state.error, document.documentElement);
    } else {
      show(failure);
    }
  }

  // The page's links to the stylesheet. Turbo can add one from an older page behind
  // the others. And if a page has no <head> tag, htmx puts its link into the body,
  // where it stays only until someone goes back.
  const links = () =>
    [...document.querySelectorAll('link[rel="stylesheet"]')].filter((l) => l.href.startsWith(sheets));
  const made = new WeakSet(); // the links that this script made. If one does not load, it goes.
  let current; // the address of the stylesheet that this page has

  // The old stylesheet stays until the new one is in, so nothing flashes.
  function load(href) {
    current = href;
    for (const place of new Set(links().map((l) => l.parentNode))) {
      const old = links().filter((l) => l.parentNode === place);
      const last = old.at(-1);
      if (last.href === href && (made.has(last) || isRight(last))) continue;
      const link = last.cloneNode();
      link.href = href;
      link.onload = () => old.forEach((l) => l.remove());
      link.onerror = () => {
        link.remove();
        heard = ''; // try again when the app says it once more
      };
      made.add(link);
      last.after(link);
    }
  }

  // If the app ends while a stylesheet loads, Firefox has one without rules, and
  // Chrome one that no script may read. There is none as long as it loads.
  function isRight({ sheet }) {
    try {
      return !sheet || sheet.cssRules.length > 0;
    } catch {
      return false;
    }
  }

  // Loads the page again if that gives a page with this script in it. An error
  // would not have it, and could not go away by itself once it is fixed, so
  // it shows in this page instead. Until then the page keeps its stylesheet:
  // the new one may lack what the page still uses.
  async function reload(state) {
    forgetCopies();
    // A file that the app writes for every page would make this one load for
    // ever. Nobody saves ten times in a row that fast. The app can also write it
    // while the page is still coming.
    const isNew = performance.now() - started < (document.readyState === 'loading' ? 10000 : 2000);
    const times = isNew ? (before.times ?? 0) + 1 : 1;
    if (times > 10) {
      files.push(state.file);
      remember('files', files);
    }
    const what = state.file || 'The app or a template';
    let why = '';
    if (answer) {
      why = `${what} changed. This page answers a form, so it did not load again: that would send the form once more.` +
        ' Load it yourself if you want that.';
    } else if (files.includes(state.file)) {
      why = `${what} changes whenever a page loads, so this page did not load again.` +
        ' Put files that the app writes into .gitignore, or with Tailwind 3 take them out of content in its config.' +
        ' After a change of your own, load the page yourself.';
    }
    if (why) {
      failure = why;
      if (state.css) load(at(state.css));
      return;
    }
    let res, text;
    const ask = new AbortController();
    try {
      res = await fetch(location.href, {
        headers: { Accept: 'text/html' }, redirect: 'manual', cache: 'no-store', signal: ask.signal,
      });
      // A page can also go on for ever, such as one with a log. An error does not take that long.
      text = await Promise.race([res.text(), new Promise((done) => setTimeout(done, 2000))]);
      ask.abort();
    } catch {
      page = heard = ''; // try again when the app says it once more
      return;
    }
    if (res.type !== 'opaqueredirect' && text !== undefined && !/live\.\w+\.js"? data-page=/.test(text)) {
      failure = 'This page did not load again, because the app now answers:\n\n' + text.slice(0, 5000);
      show(failure);
    } else if (before.page !== state.page) {
      // The page that someone is waiting for comes first. It can also be a file to
      // save, and then this one stays.
      while (performance.now() < leaving) await new Promise((done) => setTimeout(done, 100));
      remember(location.href, { page: state.page, times });
      isOld = true;
      location.reload();
    } else if (state.css) {
      // It came back with an old mark, so it was cached on the way, and loading
      // it once more would never end.
      load(at(state.css));
    }
  }

  function show(text, parent = document.body ?? document.documentElement) {
    if (notice?.isConnected && notice.firstChild.data === text) return; // someone may be copying it, or closed it
    notice?.remove();
    if (!text) return;
    notice = document.createElement('pre');
    notice.setAttribute('role', 'alert');
    notice.style.cssText = 'all: initial; display: flex; position: fixed; inset: auto 0 0; z-index: 2147483647;' +
      ' max-height: 50vh; overflow: auto; box-sizing: border-box; padding: 16px; white-space: pre-wrap;' +
      ' overflow-wrap: anywhere; font: 14px/1.5 ui-monospace, monospace; color: #fff; background: #991b1b';
    // It can be in front of a button at the end of the page.
    const close = document.createElement('button');
    close.textContent = '×';
    close.title = 'Close';
    close.style.cssText = 'all: initial; position: sticky; top: 0; align-self: flex-start; margin: -8px -8px 0 auto;' +
      ' padding: 4px 12px; font: 20px/1.2 ui-monospace, monospace; color: #fff; cursor: pointer; outline: revert';
    close.onclick = () => (notice.style.display = 'none');
    notice.append(text, close);
    parent.append(notice);
  }

  function connect() {
    disconnect();
    events = new EventSource(at('live'));
    let hears = false;
    events.onmessage = ({ data }) => {
      hears = true;
      wait();
      // Turbo or htmx put another page in the place of this one, and that can also be an old one.
      if (failure && !notice?.isConnected) page = heard = failure = '';
      if (data !== heard) {
        heard = data;
        follow(JSON.parse(data));
      } else if (current) {
        load(current); // if the page has lost it, or never got it
      }
    };
    // The browser reconnects by itself when a connection drops, but gives up on
    // an error page, such as a proxy's while the app restarts. And it takes its
    // time as long as the app has not said how soon.
    events.onerror = () => {
      if (hears && events.readyState !== EventSource.CLOSED) return;
      disconnect();
      retry = setTimeout(connect, 1000);
    };
    wait();
  }

  // A connection can be dead without an error: after a phone changed its
  // network, or when the app is gone and a proxy such as Vite's keeps quiet
  // about it. The app says something every two seconds (see pulse in live.go),
  // so connect again after five without a word.
  function wait() {
    clearTimeout(silence);
    silence = setTimeout(connect, 5000);
  }

  function disconnect() {
    clearTimeout(retry);
    clearTimeout(silence);
    events?.close();
  }

  // Connections are scarce (see maxPages in live.go), so hidden tabs let go of
  // theirs and catch up when they are shown.
  document.addEventListener('visibilitychange', () => (document.hidden ? disconnect() : connect()));
  if (!document.hidden) connect();
})();
