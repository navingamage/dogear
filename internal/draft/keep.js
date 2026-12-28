/*
 * Keeps a half-finished form, from dogear. MIT licence.
 *
 * Mark the form with data-keep and load this file with defer:
 *
 *   <form data-keep> ... </form>
 *
 * Answers are saved in this browser as they are typed and put back when the
 * page is opened again, after a refresh, a crash or an expired session. Forms
 * and questions that a script adds later are covered too.
 *
 * Tell it when the form has really been received. On the page that says so,
 * load this file too and put data-keep-clear on any element:
 *
 *   <h1 data-keep-clear>We have your application</h1>
 *
 * Without that the answers stay on the computer until they expire.
 *
 * Passwords, card details, files and anything marked data-private are never
 * saved. People share computers in libraries and shelters, so a visible notice
 * says that answers were kept and offers to remove them.
 *
 * On the form:
 *   data-keep="2"             days to keep a draft, 7 when left empty
 *   data-keep-id="housing"    share one draft between addresses, such as the
 *                             same form in two languages
 *   data-keep-words="..."     the notice in your own words, four parts
 *                             separated by |
 */
(() => {
  const PREFIX = 'keep:';
  const DAY = 86400000;
  const WORDS = 'Your earlier answers were kept on this computer.|Remove them and start again|' +
    'Your answers were cleared.|Bring them back';
  const store = (() => {
    try { localStorage.setItem(PREFIX, ''); localStorage.removeItem(PREFIX); return localStorage; } catch { return null; }
  })();
  if (!store) return;

  const read = (key) => { try { return JSON.parse(store.getItem(key)); } catch { return null; } };
  const drafts = () => Object.keys(store).filter((k) => k.startsWith(PREFIX));
  const forgetAll = () => drafts().forEach((k) => store.removeItem(k));

  // Expired drafts go whichever page is open, not only the one they came from.
  for (const k of drafts()) if (!(read(k)?.until > Date.now())) store.removeItem(k);

  const secret = (el) =>
    ['password', 'file', 'hidden', 'submit', 'button', 'reset', 'image'].includes(el.type) ||
    /(^|\s)(cc-|one-time-code|current-password|new-password)/.test(el.getAttribute('autocomplete') || '') ||
    el.closest('[data-private]');
  const toggle = (el) => el.type === 'radio' || el.type === 'checkbox';
  const valueOf = (el) => {
    if (toggle(el)) return el.checked;
    return el.type === 'select-multiple' ? [...el.selectedOptions].map((o) => o.value) : el.value;
  };
  const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  const untouched = (el) => {
    if (toggle(el)) return el.checked === el.defaultChecked;
    if (el.tagName === 'SELECT') {
      // With nothing marked as chosen, a menu starts on its first option.
      const options = [...el.options];
      if (el.multiple || options.some((o) => o.defaultSelected)) return options.every((o) => o.selected === o.defaultSelected);
      return el.selectedIndex <= 0;
    }
    return el.value === '';
  };
  const put = (el, value) => {
    // A click and the built-in setter are what page frameworks listen for.
    if (toggle(el)) { if (el.checked !== value) el.click(); return; }
    if (el.type === 'select-multiple') {
      for (const o of el.options) o.selected = value.includes(o.value);
    } else {
      const kind = { SELECT: HTMLSelectElement, TEXTAREA: HTMLTextAreaElement }[el.tagName] || HTMLInputElement;
      Object.getOwnPropertyDescriptor(kind.prototype, 'value').set.call(el, value);
    }
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  };

  // Rows of the same question share a name, so they are numbered in order.
  const named = (form) => {
    const seen = {};
    return [...form.elements].filter((el) => (el.name || el.id) && !secret(el)).map((el) => {
      const base = (el.name || el.id) + (toggle(el) ? `=${el.value}` : '');
      seen[base] = (seen[base] || 0) + 1;
      return [seen[base] > 1 ? `${base}#${seen[base]}` : base, el];
    });
  };

  const keep = (form) => {
    const key = PREFIX + (form.dataset.keepId || `${location.pathname}#${form.id || [...document.forms].indexOf(form)}`);
    const words = (form.dataset.keepWords || WORDS).split('|');
    let answers = read(key)?.answers || {};
    let quiet = false; // while answers are being put back
    let note = null;
    const offered = new Set();

    const save = () => {
      if (quiet) return;
      // Questions that are not on the page just now keep what they had.
      for (const [name, el] of named(form)) {
        if (!untouched(el) || (el.tagName !== 'SELECT' && !toggle(el) && el.value !== el.defaultValue)) answers[name] = valueOf(el);
        else delete answers[name];
      }
      const until = Date.now() + (Number(form.dataset.keep) || 7) * DAY;
      try { store.setItem(key, JSON.stringify({ until, answers })); } catch { /* full: keep the last good copy */ }
    };
    const say = (text, action, then) => {
      note?.remove();
      note = document.createElement('p');
      note.setAttribute('role', 'status');
      const button = document.createElement('button');
      button.type = 'button';
      button.textContent = action;
      button.addEventListener('click', () => { note.remove(); then(); });
      note.append(`${text} `, button);
      form.prepend(note);
    };
    const restore = (from, again) => {
      let count = 0;
      quiet = true;
      for (const [name, el] of named(form)) {
        if (offered.has(el) && !again) continue; // each question is filled in once
        offered.add(el);
        if (!(name in from) || same(from[name], valueOf(el)) || !untouched(el)) continue;
        put(el, from[name]);
        count++;
      }
      quiet = false;
      return count;
    };
    const startAgain = () => {
      store.removeItem(key);
      answers = {};
      quiet = true;
      form.reset();
      quiet = false;
    };
    const fillIn = () => { if (restore(answers)) say(words[0], words[1], startAgain); };

    // Saved on every keystroke and not on leaving, because a crash does not
    // announce itself.
    form.addEventListener('input', save);
    form.addEventListener('change', save);
    form.addEventListener('reset', () => {
      if (quiet) return;
      save();
      const before = answers;
      // Somebody who clears a form may want it gone, so the copy goes too. The
      // offer below only lasts as long as the page.
      store.removeItem(key);
      answers = {};
      if (Object.keys(before).length) say(words[2], words[3], () => { restore(before, true); save(); });
    });
    fillIn();
    return fillIn;
  };

  const kept = new Map();
  const look = () => {
    if (document.querySelector('[data-keep-clear]')) { forgetAll(); return; }
    for (const form of document.querySelectorAll('form[data-keep]')) {
      if (kept.has(form)) kept.get(form)(); else kept.set(form, keep(form));
    }
  };
  let due = false;
  new MutationObserver(() => {
    if (due) return;
    due = true;
    queueMicrotask(() => { due = false; look(); });
  }).observe(document.documentElement, { childList: true, subtree: true });
  look();
})();
