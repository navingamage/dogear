/*
 * Keeps a half-finished form, from dogear. MIT licence.
 *
 *   <form data-keep> ... </form>
 *   <script src="/keep.js" defer></script>
 *
 * Answers are saved in this browser as they are typed and put back when the
 * page is opened again, after a refresh, a crash or an expired session.
 *
 * Tell it when the form has really been received. On the page that says so, load
 * this script too and put data-keep-clear on any element:
 *
 *   <h1 data-keep-clear>We have your application</h1>
 *   <script src="/keep.js" defer></script>
 *
 * Without that the answers stay on the computer until they expire.
 *
 * Passwords, card details, files and anything marked data-private are never
 * saved. Drafts expire after 7 days, or data-keep="2" for two. People share
 * computers in libraries and shelters, so a visible notice says that answers
 * were kept and offers to remove them.
 */
(() => {
  const PREFIX = 'keep:';
  const store = (() => {
    try { localStorage.setItem(PREFIX, ''); localStorage.removeItem(PREFIX); return localStorage; } catch { return null; }
  })();
  if (!store) return;

  const drafts = () => Object.keys(store).filter((k) => k.startsWith(PREFIX));
  if (document.querySelector('[data-keep-clear]')) {
    drafts().forEach((k) => store.removeItem(k));
    return;
  }

  const secret = (el) =>
    ['password', 'file', 'hidden', 'submit', 'button', 'reset', 'image'].includes(el.type) ||
    /^(cc-|one-time-code|current-password|new-password)/.test(el.autocomplete || '') ||
    el.closest('[data-private]');

  for (const form of document.querySelectorAll('form[data-keep]')) {
    const key = PREFIX + location.pathname + '#' + (form.id || [...document.forms].indexOf(form));
    const life = (Number(form.dataset.keep) || 7) * 86400000;
    const fields = () => [...form.elements].filter((el) => (el.name || el.id) && !secret(el));
    const nameOf = (el) => (el.name || el.id) + (el.type === 'radio' || el.type === 'checkbox' ? '=' + el.value : '');
    const valueOf = (el) => (el.type === 'radio' || el.type === 'checkbox' ? el.checked : el.value);
    const untouched = (el) => {
      if (el.type === 'radio' || el.type === 'checkbox') return el.checked === el.defaultChecked;
      if (el.tagName === 'SELECT') return [...el.options].every((o) => o.selected === o.defaultSelected) || el.selectedIndex === 0;
      return el.value === '';
    };

    const save = () => {
      const answers = {};
      for (const el of fields()) if (!untouched(el) || el.value !== el.defaultValue) answers[nameOf(el)] = valueOf(el);
      try { store.setItem(key, JSON.stringify({ at: Date.now(), answers })); } catch { /* full: keep the last good copy */ }
    };

    let draft = null;
    try { draft = JSON.parse(store.getItem(key)); } catch { /* unreadable: treat as none */ }
    if (draft && Date.now() - draft.at > life) { store.removeItem(key); draft = null; }

    if (draft) {
      let restored = 0;
      for (const el of fields()) {
        const was = draft.answers[nameOf(el)];
        if (was === undefined || was === valueOf(el) || !untouched(el)) continue;
        if (el.type === 'radio' || el.type === 'checkbox') el.checked = was; else el.value = was;
        el.dispatchEvent(new Event('input', { bubbles: true }));
        el.dispatchEvent(new Event('change', { bubbles: true }));
        restored++;
      }
      if (restored) {
        const note = document.createElement('p');
        note.setAttribute('role', 'status');
        note.textContent = 'Your earlier answers were kept on this computer. ';
        const drop = document.createElement('button');
        drop.type = 'button';
        drop.textContent = 'Remove them and start again';
        drop.addEventListener('click', () => { store.removeItem(key); form.reset(); note.remove(); });
        note.append(drop);
        form.prepend(note);
      }
    }

    // Saved on every keystroke and not on leaving, because a crash does not
    // announce itself.
    form.addEventListener('input', save);
    form.addEventListener('change', save);
  }
})();
