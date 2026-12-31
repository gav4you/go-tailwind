// Lets people choose a light page, a dark one or another theme. It remembers the choice, and sets
// it before the page shows. So it has to be in the <head>, without defer and async.
// https://github.com/gav4you/go4wind/blob/main/docs/themes.md#a-switch-for-the-theme
(() => {
  const root = document.documentElement;
  if (root.dataset.themeChoice) return; // the page has this script twice
  const { lightTheme = 'light', darkTheme = 'dark', themeKey = 'theme' } = root.dataset;
  const system = matchMedia('(prefers-color-scheme: dark)');

  // A theme is 'light', 'dark' or 'system', or it has a name, as in 'ocean' or 'dracula dark'.
  const read = (text) => {
    let [name, mode = ''] = text.trim().split(/\s+/);
    if (!mode && name === lightTheme) name = 'light';
    if (!mode && name === darkTheme) name = 'dark';
    if (!mode && /^(light|dark|system|auto)$/.test(name)) [name, mode] = ['', name];
    return { name, mode: /^(light|dark|\*)$/.test(mode) ? mode : '' };
  };
  const isDark = ({ mode }) => (mode ? mode === 'dark' : system.matches);

  // own is what the page has by itself, as in <html class="dark">.
  const own = read(`${root.dataset.theme ?? ''} ${/(^|\s)(light|dark)(?!\S)/.exec(root.className)?.[2] ?? ''}`);
  let choice = '';
  const now = () => (choice ? read(choice) : own);
  const recall = () => {
    try {
      choice = localStorage.getItem(themeKey) ?? '';
    } catch {
      // This browser keeps nothing. The choice is for as long as the page is open.
    }
    if (!/^[\w-]+( (light|dark))?$/.test(choice)) choice = '';
  };
  const choose = (text) => {
    let { name, mode } = read(text);
    if (name === '*') name = now().name;
    if (mode === '*') mode = now().mode;
    choice = `${name} ${mode}`.trim() || (own.name || own.mode ? 'system' : '');
    if (!text) choice = '';
    try {
      if (choice) localStorage.setItem(themeKey, choice);
      else localStorage.removeItem(themeKey);
    } catch {}
    show();
  };
  // turn does so for a control that knows nothing of the system. If the page is like that by
  // itself, nothing is chosen any more, so that it goes on with day and night.
  const turn = (text) => {
    const { name, mode } = read(text);
    const isOwn = (name === '*' ? now().name : name) === own.name && isDark({ mode }) === isDark(own);
    choose(isOwn ? '' : text);
  };

  // The names of elements are not in full here, because some of them are classes too, and Tailwind
  // reads this file as well.
  const all = '[data-set-theme]';
  const isBox = ({ type }) => /^check/.test(type);
  const isOneOf = ({ type }) => /^radi/.test(type);
  const themesOf = (control) => {
    if (control.options) return [...control.options].map((option) => option.value);
    return (isBox(control) || isOneOf(control) ? control.value : control.dataset.setTheme).split(',');
  };
  const isSystem = (text) => /^\s*(|system|auto)\s*$/.test(text);
  // isOn reports whether the page has this theme. If people can choose the system's, a page that is
  // dark because of it has that one, and not the dark one.
  const isOn = (text, canBeSystem) => {
    const { name, mode } = read(text);
    const theme = now();
    if (name !== '*' && name !== theme.name) return false;
    if (mode === '*' || (name && name !== '*' && !mode)) return true;
    return canBeSystem ? mode === theme.mode : isDark({ mode }) === isDark(theme);
  };
  const mark = () => {
    const controls = [...document.querySelectorAll(all)];
    const canBeSystem = controls.some((control) => themesOf(control).some(isSystem));
    for (const control of controls) {
      const themes = themesOf(control);
      const isThis = (text) => isOn(text, themes.length > 1 ? themes.some(isSystem) : canBeSystem);
      if (control.options) {
        const at = themes.findIndex(isThis);
        if (at >= 0) control.selectedIndex = at;
      } else if (isBox(control)) {
        control.checked = isOn(control.value);
      } else if (themes.length < 3) {
        const is = isThis(themes.find((text) => read(text).mode === 'dark') ?? themes.at(-1));
        if (isOneOf(control)) control.checked = is;
        else if (/radi|check|switch/.test(control.getAttribute('role'))) control.setAttribute('aria-checked', is);
        else if (control.matches('button, [role=button]')) control.setAttribute('aria-pressed', is);
      }
    }
  };

  let shown;
  const show = () => {
    const theme = now();
    const dark = isDark(theme);
    const name = theme.name || (dark ? darkTheme : lightTheme);
    root.classList.remove(dark ? 'light' : 'dark');
    root.classList.add(dark ? 'dark' : 'light');
    root.dataset.theme = name;
    root.dataset.themeChoice = theme.name || theme.mode || 'system';
    // For what the browser draws, such as scroll bars. The CSS of a theme with a name can say it too.
    root.style.colorScheme = theme.name && !theme.mode ? '' : dark ? 'dark' : 'light';
    mark();
    if (shown && shown !== name + dark) document.dispatchEvent(new CustomEvent('themechange', { detail: { theme: name, dark } }));
    shown = name + dark;
  };
  const again = () => {
    recall();
    show();
  };
  again();

  document.addEventListener('click', (event) => {
    const control = event.target.closest?.(all);
    if (!control || control.options || control.checked !== undefined) return; // it has an event of its own
    event.preventDefault(); // it can be in a form
    const themes = themesOf(control);
    if (themes.length < 2) return choose(themes[0]);
    const canBeSystem = themes.some(isSystem);
    const next = themes[(themes.findIndex((text) => isOn(text, canBeSystem)) + 1) % themes.length];
    if (canBeSystem) choose(next);
    else turn(next);
  }, true);
  document.addEventListener('change', ({ target }) => {
    if (!target.matches?.(all)) return;
    if (!isBox(target)) return choose(target.value);
    const other = /^(\* )?(light|dark)$/.test(target.value) ? target.value.replace(/\w+/, (mode) => (mode === 'dark' ? 'light' : 'dark')) : '';
    turn(target.checked ? target.value : other);
  }, true);
  system.addEventListener('change', show);
  addEventListener('storage', ({ key }) => (key === themeKey || key === null) && again()); // from another window
  addEventListener('pageshow', again); // someone came back
  // The controls come after this script.
  new MutationObserver((changes) => {
    if (changes.some(({ addedNodes }) => [...addedNodes].some((node) => node.closest?.(all) || node.querySelector?.(all)))) mark();
  }).observe(root, { childList: true, subtree: true });
})();
