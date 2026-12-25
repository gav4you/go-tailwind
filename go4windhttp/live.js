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
  const started = performance.now();
  let page = script.dataset.page;
  let failure = ''; // why this page did not load again
  let heard = ''; // the state that this page follows
  let events, retry, silence, notice;

  // This tab remembers in sessionStorage:
  //   - by address, what a page leaves for the one that comes after it from
  //     there: { page, times } when it loads itself again, for which mark and
  //     how many times in a row, or { form }, when it sent a form there;
  //   - by the id of an entry in the tab's history, that this page answers a
  //     form, for when someone goes back to it or loads it again. The browser
  //     does not tell the page;
  //   - the files that change whenever a page loads.
  const key = (name) => `go4wind ${sheets} ${name}`;
  const recall = (name) => JSON.parse(sessionStorage.getItem(key(name)));
  const remember = (name, value) => sessionStorage.setItem(key(name), JSON.stringify(value));
  const forget = (name) => sessionStorage.removeItem(key(name));
  let before = {}; // what the page before left for this one
  let answer = false; // this page answers a form
  let files = [];
  try {
    const { type, redirectCount } = performance.getEntriesByType('navigation')[0];
    const entry = window.navigation?.currentEntry?.id;
    before = recall(location.href) ?? {};
    forget(location.href);
    // The note is an old one if the answer had no script, such as an error. Then
    // someone went back, or opened the page once more.
    const asked = Date.now() - started;
    if (type === 'navigate' ? Math.abs(asked - before.form) < 1000 : type === 'reload' && before.form) remember(entry, true);
    if (redirectCount) forget(entry); // the answer led to this page, which has a request of its own
    answer = recall(entry) ?? false;
    if (type === 'reload' && !before.page) forget('files'); // someone loads the page again
    files = recall('files') ?? [];
  } catch {
    // The browser keeps nothing for this page. New styles show all the same.
  }
  window.navigation?.addEventListener('navigate', ({ destination, formData }) => {
    if (formData) remember(destination.url, { form: Date.now() });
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

  // The old stylesheet stays until the new one is in, so nothing flashes.
  function load(href) {
    const old = [...document.querySelectorAll('link[rel="stylesheet"]')].filter((l) => l.href.startsWith(sheets));
    const last = old.at(-1);
    if (!last || last.href === href) return;
    const link = last.cloneNode();
    link.href = href;
    link.onload = () => old.forEach((l) => l.remove());
    link.onerror = () => {
      link.remove();
      heard = ''; // try again when the app says it once more
    };
    last.after(link);
  }

  // Loads the page again if that gives a page with this script in it. An error
  // would not have it, and could not go away by itself once it is fixed, so
  // it shows in this page instead. Until then the page keeps its stylesheet:
  // the new one may lack what the page still uses.
  async function reload(state) {
    // Before version 4, htmx shows a copy of its own when someone goes back to a page. That is old now.
    for (const storage of [localStorage, sessionStorage]) storage.removeItem('htmx-history-cache');
    // A file that the app writes for every page would make this one load for
    // ever. Nobody saves ten times in a row that fast.
    const times = performance.now() - started < 2000 ? (before.times ?? 0) + 1 : 1;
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
    const res = await fetch(location.href, { headers: { Accept: 'text/html' }, redirect: 'manual' });
    const text = await res.text();
    if (res.type !== 'opaqueredirect' && !/live\.js"? data-page=/.test(text)) {
      failure = 'This page did not load again, because the app now answers:\n\n' + text.slice(0, 5000);
      show(failure);
    } else if (before.page !== state.page) {
      remember(location.href, { page: state.page, times });
      location.reload();
    } else if (state.css) {
      // It came back with an old mark, so it was cached on the way, and loading
      // it once more would never end.
      load(at(state.css));
    }
  }

  function show(text, parent = document.body) {
    if (notice?.isConnected && notice.textContent === text) return; // someone may be copying it
    notice?.remove();
    if (!text) return;
    notice = document.createElement('pre');
    notice.setAttribute('role', 'alert');
    notice.textContent = text;
    notice.style.cssText = 'all: initial; position: fixed; inset: auto 0 0; z-index: 2147483647; max-height: 50vh;' +
      ' overflow: auto; box-sizing: border-box; padding: 16px; white-space: pre-wrap; overflow-wrap: anywhere;' +
      ' font: 14px/1.5 ui-monospace, monospace; color: #fff; background: #991b1b';
    parent.append(notice);
  }

  function connect() {
    disconnect();
    events = new EventSource(at('live'));
    events.onmessage = ({ data }) => {
      wait();
      if (data === heard) return;
      heard = data;
      follow(JSON.parse(data));
    };
    // The browser reconnects by itself when a connection drops, but gives up on
    // an error page, such as a proxy's while the app restarts.
    events.onerror = () => {
      if (events.readyState === EventSource.CLOSED) retry = setTimeout(connect, 1000);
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
