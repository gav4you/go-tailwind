// Keeps a page up to date while the app runs in development. The server sends
// its state when this script connects and after every change: which stylesheet
// is current, why the last build failed, and a mark that changes whenever
// pages have to load again (the app restarted, or a template changed).
(() => {
  const script = document.currentScript;
  const at = (file) => new URL(file, script.src).href;
  const sheets = at('app.');
  const reloaded = 'go4wind reloaded ' + sheets; // in sessionStorage: the last mark this tab loaded again for
  let page = script.dataset.page;
  let failure = ''; // what the app answers instead of this page
  let events, retry, notice;

  function follow(state) {
    if (state.page !== page) {
      page = state.page;
      reload(state);
    } else if (state.css) {
      load(at(state.css));
    }
    show(state.error ? 'The stylesheet did not build, so this page keeps the last good one:\n\n' + state.error : failure);
  }

  // The old stylesheet stays until the new one is in, so nothing flashes.
  function load(href) {
    const old = [...document.querySelectorAll('link[rel="stylesheet"]')].filter((l) => l.href.startsWith(sheets));
    const last = old.at(-1);
    if (!last || last.href === href) return;
    const link = last.cloneNode();
    link.href = href;
    link.onload = () => old.forEach((l) => l.remove());
    link.onerror = () => link.remove();
    last.after(link);
  }

  // Loads the page again if that gives a page with this script in it. An error
  // would not have it, and could not go away by itself once it is fixed, so
  // it shows in this page instead. Until then the page keeps its stylesheet:
  // the new one may lack what the page still uses.
  async function reload(state) {
    const res = await fetch(location.href, { headers: { Accept: 'text/html' }, redirect: 'manual' });
    const text = await res.text();
    if (res.type !== 'opaqueredirect' && !/live\.js"? data-page=/.test(text)) {
      failure = 'This page did not load again, because the app now answers:\n\n' + text.slice(0, 5000);
      show(failure);
    } else if (sessionStorage.getItem(reloaded) !== state.page) {
      sessionStorage.setItem(reloaded, state.page);
      location.reload();
    } else if (state.css) {
      // It came back with an old mark, so it was cached on the way, and loading
      // it once more would never end.
      load(at(state.css));
    }
  }

  function show(text) {
    if (notice?.isConnected && notice.textContent === text) return; // someone may be copying it
    notice?.remove();
    if (!text) return;
    notice = document.createElement('pre');
    notice.setAttribute('role', 'alert');
    notice.textContent = text;
    notice.style.cssText = 'all: initial; position: fixed; inset: auto 0 0; z-index: 2147483647; max-height: 50vh;' +
      ' overflow: auto; box-sizing: border-box; padding: 16px; white-space: pre-wrap; overflow-wrap: anywhere;' +
      ' font: 14px/1.5 ui-monospace, monospace; color: #fff; background: #991b1b';
    document.body.append(notice);
  }

  function connect() {
    disconnect();
    events = new EventSource(at('live'));
    events.onmessage = (e) => follow(JSON.parse(e.data));
    // The browser reconnects by itself when a connection drops, but gives up on
    // an error page, such as a proxy's while the app restarts.
    events.onerror = () => {
      if (events.readyState === EventSource.CLOSED) retry = setTimeout(connect, 1000);
    };
  }

  function disconnect() {
    clearTimeout(retry);
    events?.close();
  }

  // Connections are scarce (see maxPages in live.go), so hidden tabs let go of
  // theirs and catch up when they are shown.
  document.addEventListener('visibilitychange', () => (document.hidden ? disconnect() : connect()));
  if (!document.hidden) connect();
})();
