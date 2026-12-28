// Used for everything that is not typed. Picks an answer that differs from the
// one the form starts with, so that a reset can be told from a kept answer.
(index, value) => {
  const el = window.__fields[index];
  if (el.type === 'checkbox' || el.type === 'radio') {
    if (!el.checked) el.click();
    return;
  }
  if (el.tagName === 'SELECT') {
    const other = [...el.options].filter((o) => !o.disabled && o.value !== '' && !o.selected).pop();
    if (!other) return;
    el.value = other.value;
  } else {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, value);
  }
  el.dispatchEvent(new Event('input', { bubbles: true }));
  el.dispatchEvent(new Event('change', { bubbles: true }));
}
