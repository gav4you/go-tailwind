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
  let broken = false; // the stylesheet did not build
  let hint = ''; // what could be better in this page, on a phone

  // This tab remembers in sessionStorage:
  //   - by address, what a page leaves for the one that comes after it from
  //     there: { page, times } when it loads itself again, for which mark and
  //     how many times in a row, or { form, from }, when it sent a form there,
  //     and its place in the tab's history;
  //   - by the place in the tab's history, that the page there answers a form,
  //     for when someone goes back to it or loads it again. The browser does not
  //     tell the page;
  //   - the mark of the page that was there last;
  //   - the files that change whenever a page loads;
  //   - the hints that someone closed.
  const key = (name) => `go4wind ${sheets} ${name}`;
  const recall = (name) => JSON.parse(sessionStorage.getItem(key(name)));
  const remember = (name, value) => sessionStorage.setItem(key(name), JSON.stringify(value));
  const forget = (name) => sessionStorage.removeItem(key(name));
  let before = {}; // what the page before left for this one
  let answer = false; // this page answers a form
  let files = [];
  let closed = [];
  // Before version 4, htmx keeps a copy of a page when it puts the next one into it, and shows
  // that when someone goes back. Once templates have changed, it is old.
  const forgetCopies = () => {
    for (const storage of [localStorage, sessionStorage]) storage.removeItem('htmx-history-cache');
  };
  // A script such as htmx or Turbo gave the page an address. Then the browser asks for that when
  // it loads the page again, and does not send the form.
  let isPushed = false;
  try {
    closed = recall('closed') ?? [];
    const { type, redirectCount } = performance.getEntriesByType('navigation')[0];
    const { key: place, index } = window.navigation?.currentEntry ?? {}; // its id is another one in Safari each time
    before = recall(location.href) ?? {};
    forget(location.href);
    if (before.page && type !== 'reload') before = {}; // the page it was for did not come
    if (before.page || recall('mark') !== page) forgetCopies(); // htmx can have made one until this page was there
    remember('mark', page);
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
    broken = Boolean(state.error);
    if (broken) {
      // Next to the body, because scripts such as htmx and Turbo put the next page into this one.
      show('The stylesheet did not build, so this page keeps the last good one:\n\n' + state.error, document.documentElement);
    } else if (failure) {
      show(failure);
    } else {
      show(hint, document.documentElement, true);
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

  // Without this line a phone lays a page out as if its screen were 980 pixels wide, and shows all of it
  // that much smaller.
  const line = '<meta name="viewport" content="width=device-width, initial-scale=1">';
  const shrunk = () => (screen.width < 640 ? Math.max(1, document.scrollingElement?.clientWidth / screen.width || 1) : 1);

  function show(text, parent = document.body ?? document.documentElement, isHint = false) {
    if (notice?.isConnected && notice.firstChild.data === text) return; // someone may be copying it, or closed it
    notice?.remove();
    if (!text) return;
    const size = shrunk();
    const px = (n) => n * size + 'px';
    notice = document.createElement('pre');
    notice.setAttribute('role', isHint ? 'status' : 'alert');
    notice.style.cssText = 'all: initial; display: flex; position: fixed; inset: auto 0 0; z-index: 2147483647;' +
      ` max-height: 50vh; overflow: auto; box-sizing: border-box; padding: ${px(16)}; white-space: pre-wrap;` +
      ` overflow-wrap: anywhere; font: ${px(14)}/1.5 ui-monospace, monospace; color: #fff; background: ${isHint ? '#1e40af' : '#991b1b'}`;
    // It can be in front of a button at the end of the page.
    const close = document.createElement('button');
    close.textContent = '×';
    close.title = 'Close';
    close.style.cssText = `all: initial; position: sticky; top: 0; align-self: flex-start; margin: ${px(-8)} ${px(-8)} 0 auto;` +
      ` padding: ${px(4)} ${px(12)}; font: ${px(20)}/1.2 ui-monospace, monospace; color: #fff; cursor: pointer; outline: revert`;
    close.onclick = () => {
      notice.style.display = 'none';
      if (!isHint) return;
      closed.push(about(text));
      hint = '';
      remember('closed', closed);
    };
    notice.append(text, close);
    parent.append(notice);
  }

  // A hint without its first line, which says how wide the page is: that changes.
  const about = (text) => text.split('\n').slice(1).join('\n');

  const isSafari = /^Apple/.test(navigator.vendor); // or another browser on an iPhone

  // Whoever opens the page on a phone, or in a window as narrow as one, sees which element makes it
  // too wide, or why all of it is so small. The widths have to be the same twice, because a page moves
  // while it loads.
  let last = ''; // what this found when it looked last
  let known = ''; // what the hint is about
  let wide = ''; // the hint itself
  let still, trial; // the stylesheets of whyWide
  function look() {
    if (field && !(field.isConnected && isZoomedTo(field))) {
      field = undefined;
      tell();
    }
    const view = document.scrollingElement;
    const width = view?.clientWidth, over = view?.scrollWidth - width;
    const isSmall = shrunk() > 1.5 && !document.querySelector('meta[name="viewport" i]');
    const now = (isSmall || (over > 1 && width < 640)) && window === top ? [location.href, current, width, over].join() : '';
    const isSame = now === last;
    last = now;
    if (now === known || (now && !isSame)) return;
    // Safari would scroll to the field that someone is writing in, so this waits until they are done.
    if (now && isSafari && document.activeElement?.matches('input, textarea, select')) return;
    known = now;
    if (now && isSmall) {
      wide = `A phone shows this page ${width} pixels wide and very small, because its <head> lacks\n\n${line}`;
    } else {
      const why = now && document.adoptedStyleSheets ? whyWide(view) : undefined;
      wide = why === undefined ? '' : `This page is ${over} pixels wider than the window` + (why && `, because of\n\n${why}`);
    }
    tell();
  }

  // An iPhone makes the whole page larger when someone taps a field to write in with smaller text than
  // 16 pixels, and leaves it so. For 15.9 it doesn't, nor for a list or a date. Other phones don't at
  // all, and neither does a browser that acts as a phone.
  let field; // the last of these that someone tapped
  const sizeOf = (e) => parseFloat(getComputedStyle(e).fontSize);
  function isZoomedTo(e) {
    if (/^(button|checkbox|color|date.*|file|image|month|radio|range|reset|submit|time|week)$/.test(e.type)) return false;
    const { content = '' } = document.querySelector('meta[name="viewport" i]') ?? {};
    return sizeOf(e) < 15.5 && !/user-scalable\s*=\s*(no|0)|maximum-scale\s*=\s*(0|1(\.0*)?\s*(,|;|$))/i.test(content) &&
      (CSS.supports('-webkit-touch-callout', 'none') || ![...document.styleSheets].some((s) => isLargerThere(e, s)));
  }
  // The CSS can have a size only for iPhones, for the field or for what is around it, as that of daisyUI
  // does. It knows them by a property that no other browser has, and so these pass over it.
  function isLargerThere(e, from, isForThem = false) {
    let rules = [];
    try {
      rules = [...(from.cssRules ?? [])];
    } catch {
      // The stylesheet is from elsewhere, and nobody may read it.
    }
    return rules.some((r) => {
      const { selectorText = '&', conditionText = '', style } = r;
      if (!selectorText.includes('&') && !e.closest(selectorText)) return false;
      const isInside = isForThem || conditionText.includes('-webkit-touch-callout');
      return (isInside && /font/.test(style?.cssText)) || isLargerThere(e, r, isInside);
    });
  }
  document.addEventListener('focusin', ({ target }) => {
    if (window !== top || !(document.scrollingElement?.clientWidth < 640) || !matchMedia('(pointer: coarse)').matches) return;
    const e = target.isContentEditable ? target : target.closest('input, textarea');
    if (!e || !isZoomedTo(e)) return;
    field = e;
    tell();
  });

  function aboutField(e) {
    const old = ownClasses(e, 'text-(xs|sm|\\[[\\d.]+(px|r?em)\\])(/.+)?$');
    const large = sizeOf(document.documentElement) < 16 ? 'text-[16px]' : 'text-base';
    const now = [large, ...old.map(forWider)].join(' ');
    return `On an iPhone the page gets larger when someone taps this field, and stays so, because its text has ${+sizeOf(e).toFixed(1)} pixels and not 16:` +
      `\n\n${nameOf(e)}` + (e.classList.contains(large) ? '' : `\n\nWith "${now}"${old.length ? ` in place of "${old.join(' ')}"` : ''} it stays as it is.`);
  }

  // Shows the first hint that nobody closed. What went wrong comes before these.
  function tell() {
    hint = [wide, field && aboutField(field)].find((h) => h && !closed.includes(about(h))) ?? '';
    if (!broken && !failure) show(hint, document.documentElement, true);
  }

  // Finds the element that makes the page too wide, and a class with which it fits. It tries both in
  // the page itself, with rules that count no more when the browser shows it again.
  function whyWide(view) {
    const root = document.documentElement, { body } = document;
    const css = getComputedStyle;
    const { overflow, overflowX, direction } = css(root);
    if (/hidden|clip/.test(overflow === 'visible' ? css(body).overflowX : overflowX)) return; // nobody can move it
    const width = view.clientWidth;
    const start = performance.now();
    const isLate = () => performance.now() - start > 500;

    const places = [[view, view.scrollLeft, view.scrollTop]]; // where someone scrolled to
    const boxes = new Map(); // where each element was
    const reach = new Map(); // how far each element reaches to the side, with all that is in it
    const index = new Map([[body, 0]]); // the place of each element among those next to it
    const loose = []; // what is absolute, and so can get out of a box that scrolls
    const measure = (e) => {
      const s = css(e), box = e.getBoundingClientRect(), { left, right } = box;
      boxes.set(e, box);
      if (s.overflowX !== 'visible' || e.scrollLeft || e.scrollTop) places.push([e, e.scrollLeft, e.scrollTop]);
      const edge = direction === 'rtl' ? width - left - scrollX : right + scrollX;
      let far = edge, i = 0;
      for (const child of e.children) {
        if (isLate()) break;
        index.set(child, ++i);
        far = Math.max(far, measure(child));
      }
      if (s.overflowX !== 'visible') {
        if (s.position !== 'static') far = edge; // otherwise something absolute can still get out
      } else if (isBox(s)) {
        far = Math.max(far, edge - (right - left) + e.clientLeft + e.scrollWidth);
      }
      if (s.position === 'fixed' || s.display === 'none') far = 0;
      if (s.position === 'absolute') loose.push(e);
      reach.set(e, far);
      return far;
    };
    const isBox = (s) => !/inline$|contents/.test(s.display);
    measure(body);
    if (isLate()) return '';

    // Two stylesheets for the time of the look: in one is what always counts, in the other what is tried.
    // After a change of a stylesheet Safari reads all of the page's CSS again, and that takes much longer
    // than the rest. There an attribute of <html> has the numbers of the rules that count.
    const sheets = document.adoptedStyleSheets.filter((s) => s !== still && s !== trial);
    still ??= new CSSStyleSheet();
    trial ??= new CSSStyleSheet();
    const all = (root) => [root, `${root} *`, `${root} ::before`, `${root} ::after`].join();
    still.replaceSync(`${all(isSafari ? ':root[data-go4wind]' : ':root')} { transition: none !important }
      ${all(':root[data-go4wind=anew]')} { align-self: start !important; align-items: start !important }`);
    trial.replaceSync('');
    const mark = (name, value) => (value === undefined ? root.removeAttribute(name) : root.setAttribute(name, value));
    const begin = () => {
      document.adoptedStyleSheets = [...sheets, still, trial];
      if (isSafari) mark('data-go4wind', '');
    };
    begin();
    const numbers = new Map();
    const learn = (rules) => {
      for (const r of rules) {
        if (!isSafari || numbers.has(r)) continue;
        numbers.set(r, numbers.size);
        trial.insertRule(r.replaceAll(':root', `:root[data-go4wind-try~="${numbers.get(r)}"]`), trial.cssRules.length);
      }
    };
    const set = (rules) => {
      learn(rules);
      if (isSafari) mark('data-go4wind-try', rules.map((r) => numbers.get(r)).join(' '));
      else trial.replaceSync(rules.join('\n'));
      return view.scrollWidth - view.clientWidth;
    };
    // Safari keeps some of what it measured in the try before: the height of what is stretched in a row or a
    // grid, and how far something absolute reaches. It measures all of it again when nothing was stretched.
    let isAnew = false;
    const layout = (rules) => {
      if (isAnew) {
        mark('data-go4wind', 'anew');
        set(rules);
        mark('data-go4wind', '');
      }
      return set(rules);
    };
    const pathTo = (e) => (e === body ? ':root > body' : `${pathTo(e.parentElement)} > ${CSS.escape(e.localName)}:nth-child(${index.get(e)})`);
    const rule = (selector, style) => `${selector} { ${style.replace(/;|$/g, ' !important;')} }`;
    // The scrollbar keeps its room when only a part of the page is there. And nothing comes to stand above
    // the page, where it would not count, as a text for screen readers could that has a margin of -1px.
    const frame = rule(':root', `border-top: 2px solid; scrollbar-gutter: ${innerWidth > width ? 'stable' : 'auto'}`);
    const tooMuch = (rules) => layout([frame, ...rules]);
    const fits = (rules) => tooMuch(rules) < 2;
    const partsOf = (e) => [...e.children].flatMap((c) => (css(c).display === 'contents' ? partsOf(c) : c));
    const isAway = (e) => rule(pathTo(e), 'position: fixed; inset: 0 auto auto 0; width: 0; min-width: 0; height: 0;' +
      ' min-height: 0; margin: 0; padding: 0; border-width: 0; overflow: hidden; transform: none; translate: none');
    const hasHeight = (e) => rule(pathTo(e), 'min-height: 1px'); // without a height it would reach nowhere
    // Takes parts out of the page, all or all but one. In a long list these are all the others, and
    // the browser forgets how far their animations are, because everything else takes it seconds.
    const away = (parts, one) => [...new Set(parts.map((c) => c.parentElement))].flatMap((at) => {
      const some = parts.filter((c) => c.parentElement === at && c !== one);
      return some.length > 30
        ? rule(`${pathTo(at)} > :not(:nth-child(${index.get([...at.children].find((c) => c.contains(one))) ?? 0}))`, 'display: none')
        : some.map(isAway);
    });
    const bare = (parts) => [...away(parts), hasHeight(path[0])];
    learn([frame, ...[...index.keys()].filter((e) => reach.get(e) > width + 1).slice(0, 200).flatMap((e) => [isAway(e), hasHeight(e)])]);
    // What the search finds: the way to the smallest part that is too wide, from the inside outwards, what
    // is away while nothing else is looked at, and what helps.
    let path, beside, best;
    const search = () => {
      path = [body];
      beside = [];
      best = undefined;
      let inside = [];
      // Goes down to the smallest part that is too wide while all beside it is away.
      while (path[0].localName !== 'table' && !isLate()) {
        const parts = partsOf(path[0]);
        const wide = parts.filter((c) => reach.get(c) > width + 1).sort((a, b) => reach.get(b) - reach.get(a));
        const next = fits([...beside, ...bare(wide)]) && wide.slice(0, 8).find((c) => !fits([...beside, ...away(wide, c)]));
        if (!next) { // it is so by itself, or only all of them together are too wide
          inside = bare(parts);
          if (fits([...beside, ...inside])) inside = [];
          break;
        }
        beside.push(...away(wide, next));
        path.unshift(next);
      }
      if (isLate()) return;

      // Tries what helps, and takes what helps the whole page most. Only if nothing does, words may
      // break, or this part alone may move to the side.
      const now = tooMuch([]);
      const cures = path.slice(0, 8).flatMap((e, i) => curesFor(e, i, path[0]));
      learn(cures.flatMap((c) => c.rules));
      const isWhole = (e) => css(e).overflowX !== 'visible' || !isBox(css(e)) || e.scrollWidth < e.clientWidth + 2;
      const find = (isLast) => {
        for (const rules of inside.length ? [beside, [...beside, ...inside]] : [beside]) {
          const good = cures.filter((c) => c.isLast === isLast && !isLate() && fits([...rules, ...c.rules]) && (!/width/.test(c.rules) || isWhole(c.e)));
          if (good.length) return good.map((c) => ({ ...c, away: rules, now: tooMuch(c.rules) })).filter((c) => c.now <= now);
        }
        return [];
      };
      const rest = (c) => (c.isFirst ? -1 : c.now >> 1);
      best = find(false).sort((a, b) => rest(a) - rest(b))[0] ?? find(true)[0];
    };
    const isMoved = ([e, was]) => {
      const is = e.getBoundingClientRect();
      return Math.abs(is.x - was.x) + Math.abs(is.y - was.y) + Math.abs(is.width - was.width) + Math.abs(is.height - was.height) > 0.1;
    };
    try {
      if (fits([])) return; // it was wider while it loaded, and Chrome on a phone had not measured it again
      search();
      if (isSafari) { // what it found has to be true once more when it measures all anew
        isAnew = true;
        const isTrue = !best
          ? isLate() && !fits(beside)
          : tooMuch(best.rules) === best.now && (best.now < 2 || (!fits(best.away) && fits([...best.away, ...best.rules])));
        if (!isTrue) search();
      }
      if (best) return `${nameOf(best.e)}\n\n${best.text} ${best.now < 2 ? 'it fits.' : 'this part fits, but others are too wide as well.'}`;
      if (isLate()) return path.length > 1 ? nameOf(path[0]) : '';
      return nameOf(path[0]) + (css(path[0]).position === 'absolute' ? '\n\nNothing makes room for it, because it is absolute.' : '');
    } finally {
      const end = () => {
        if (isSafari) {
          mark('data-go4wind-try');
          mark('data-go4wind');
        } else {
          document.adoptedStyleSheets = sheets;
        }
        for (const [e, left, top] of places) e.scrollTo({ left, top, behavior: 'instant' });
      };
      set([]); // so that all is back in its place before anything moves slowly again
      end();
      if ([...boxes].some(isMoved)) { // by something that the browser still keeps, until it draws the page from nothing
        const running = document.getAnimations().map((a) => [a, a.currentTime]);
        begin();
        set([rule(':root', 'display: none')]);
        end(); // after this no style may change, or Safari moves some of it again
        for (const a of document.getAnimations()) {
          if (running.some(([b]) => a === b)) continue; // it is a script's
          // The others go on. What had ended does not begin again, and nothing fades in once more.
          const old = running.find(([b]) => b.animationName && b.animationName === a.animationName &&
            ['target', 'pseudoElement'].every((k) => a.effect[k] === b.effect[k]));
          if (old) a.currentTime = old[1];
          else a.cancel();
        }
      }
    }

    // What can make an element narrower: some CSS to try, and the class for it. Without a name, that
    // is the class that the element has, for wider windows only.
    function curesFor(e, steps, inner) {
      const s = css(e), around = css(e.parentElement);
      const list = [];
      const add = (style, name, utility, more) => {
        const old = utility ? ownClasses(e, utility) : [];
        const now = name || old.map(forWider).join(' ');
        const text = `With "${now}"${old.length ? ` in place of "${old.join(' ')}"` : ''}`;
        if (now) list.push({ e, rules: [rule(pathTo(e), style)], text, isFirst: false, isLast: false, ...more });
      };
      const isFirst = true, isLast = true;
      const isCode = /^(pre|code)$/.test(e.localName);
      if (s.overflowX !== 'visible' && s.position === 'static') add('position: relative', 'relative', '', { isFirst });
      if (e.localName === 'table') {
        // No box can come into the page for this, so the table is the box, with something in it that is as wide.
        const box = `${loose.some((c) => e.contains(c) && !e.contains(c.offsetParent)) ? 'relative ' : ''}overflow-x-auto`;
        tooMuch(beside);
        add('', box, '', {
          text: `In a box with "${box}"`,
          rules: [
            rule(`${pathTo(e)}::before`, `content: ""; display: block; width: ${e.offsetWidth}px`),
            rule(pathTo(e), 'display: block; overflow-x: auto; position: relative; width: auto; min-width: 0; max-width: none; margin: 0'),
          ],
        });
        tooMuch([]);
      }
      if (e.localName === 'pre') add('overflow-x: auto', 'overflow-x-auto', 'overflow-x-');
      for (const [name, utility] of [['margin', '-?m[xlrse]?-(?!auto)'], ['padding', 'p[xlrse]?-']]) {
        const both = [parseFloat(s[`${name}Left`]), parseFloat(s[`${name}Right`])];
        const isBig = both[0] + both[1] > width / 5; // such as the room for a sidebar that a phone does not show
        if (isBig || Math.min(...both) < 0) add(`${name}-left: 0; ${name}-right: 0`, '', utility, { isFirst: isBig });
      }
      if (/flex/.test(s.display) && /^row/.test(s.flexDirection) && s.flexWrap === 'nowrap') {
        add('flex-wrap: wrap', 'flex-wrap', 'flex-nowrap$');
      }
      if (/flex|grid/.test(around.display) && s.minWidth === 'auto') add('min-width: 0', 'min-w-0');
      if (/grid/.test(s.display) && s.gridTemplateColumns.includes(' ')) add('grid-template-columns: none', '', 'grid-cols-');
      if (isBox(s) && s.position !== 'absolute') {
        if (s.maxWidth !== '100%') add('max-width: 100%', 'max-w-full', 'max-w-');
        if (e.offsetWidth > width / 2 && !/^(img|picture|video|canvas|iframe|object|embed)$/.test(e.localName)) {
          if (!/^(auto|0px)$/.test(s.minWidth)) add('min-width: auto', '', 'min-w-');
          add('width: auto; min-width: auto', '', '(w|size|min-w)-');
        }
      }
      if (!isCode) {
        if (e.classList.contains('truncate')) {
          add('white-space: normal; overflow: visible', '', 'truncate$', { isLast });
        } else if (/nowrap|pre$/.test(s.whiteSpace)) {
          add('white-space: normal', 'whitespace-normal', '(whitespace-|text-nowrap$)', { isLast });
        }
        add('overflow-wrap: break-word', 'break-words', '', { isLast });
        add('overflow-wrap: anywhere', 'wrap-anywhere', '', { isLast, text: 'With "wrap-anywhere", or "[overflow-wrap:anywhere]" in Tailwind 3,' });
      }
      if (isBox(s) && css(inner).position !== 'absolute' && (steps < 3 || /^(table|pre|code)$/.test(inner.localName))) {
        add('overflow-x: auto', 'overflow-x-auto', 'overflow-x-', { isLast });
      }
      return list;
    }
  }

  // Before the last colon of a class that is not in brackets are its variants.
  const variants = /^(?:(?:[^:[\]]|\[[^\]]*\])*:)*/;
  // The classes of an element for something that are for each window. A utility is written as a regular expression.
  function ownClasses(e, utility) {
    const isOne = RegExp(`^!?(?:(?!max|scroll)\\w+-)?(?:${utility})`);
    return [...e.classList].filter((c) => {
      const [before] = c.match(variants);
      return !/(^|:)(sm|md|lg|\d?xl|min|max|hover|focus|print)\b/.test(before) && isOne.test(c.slice(before.length));
    });
  }
  const forWider = (name) => name.replace(variants, '$&md:');

  // An element as it begins in the page, with as many of its classes as it takes to find it.
  function nameOf(e) {
    const names = (e.getAttribute('class') ?? '').trim().replace(/\s+/g, ' ');
    const short = names.length > 100 ? names.slice(0, names.lastIndexOf(' ', 100)) + ' …' : names;
    const by = ['id', 'name'].find((a) => e.getAttribute(a)); // e.id can be a field of a form
    const tag = `<${e.localName}${by ? ` ${by}="${e.getAttribute(by)}"` : ''}${names && ` class="${short}"`}>`;
    if (names || by || e === document.body) return tag;
    const text = e.children.length ? '' : e.textContent.trim().replace(/\s+/g, ' ').slice(0, 40);
    return `${tag}${text && ` "${text}"`} in ${nameOf(e.parentElement)}`;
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
      look();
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
