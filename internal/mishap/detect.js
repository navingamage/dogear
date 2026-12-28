(formSelector) => {
  const KINDS = [
    ['email', ['email'], /e-?mail/i],
    ['phone', ['tel', 'tel-national'], /phone|mobile|\btel\b|cell/i],
    ['postcode', ['postal-code'], /post(al)?[\s_-]*code|\bzip\b/i],
    ['date', ['bday'], /birth|\bdob\b|\bdate\b/i],
    ['address', ['street-address', 'address-line1'], /street|address/i],
    ['city', ['address-level2'], /\bcity\b|town/i],
    ['name', ['name', 'given-name', 'family-name'], /name/i],
  ];
  const usable = (root) => [...root.querySelectorAll('input,select,textarea')].filter((el) => {
    if (['hidden', 'submit', 'button', 'reset', 'image', 'file', 'search'].includes(el.type)) return false;
    if (el.disabled || el.readOnly) return false;
    const r = el.getBoundingClientRect();
    return r.width > 1 && r.height > 1 && getComputedStyle(el).visibility !== 'hidden';
  });
  const labelOf = (el) => {
    const wrap = el.labels && el.labels[0] ? el.labels[0].cloneNode(true) : null;
    if (wrap) for (const inner of wrap.querySelectorAll('select,input,textarea,button')) inner.remove();
    return ((wrap ? wrap.textContent : '') || el.getAttribute('aria-label') || el.placeholder || el.name || el.id || '')
      .replace(/\s+/g, ' ').replace(/\s*\*\s*$/, '').trim();
  };
  const kindOf = (el) => {
    const auto = (el.getAttribute('autocomplete') || '').split(/\s+/);
    for (const [kind, tokens] of KINDS) if (tokens.some((t) => auto.includes(t))) return kind;
    for (const text of [labelOf(el), el.name, el.id]) for (const [kind, , re] of KINDS) if (text && re.test(text)) return kind;
    return '';
  };

  let root = null;
  if (formSelector) {
    root = document.querySelector(formSelector);
  } else {
    let most = 0;
    for (const f of [...document.forms, document.body]) {
      const n = f ? usable(f).length : 0;
      if (n > most) { most = n; root = f; }
    }
  }
  if (!root) return null;
  const els = usable(root);
  window.__form = root;
  window.__fields = els;
  window.__submit = root.querySelector('button[type=submit],input[type=submit],button:not([type])') ||
    [...root.querySelectorAll('button,[role=button]')].pop() || null;
  const count = {};
  return els.map((el, i) => {
    const toggle = el.type === 'checkbox' || el.type === 'radio';
    // Names survive a reload and positions may not, so match on names.
    const base = (el.name || el.id || labelOf(el) || el.type) + (toggle ? `=${el.value}` : '');
    count[base] = (count[base] || 0) + 1;
    return {
      index: i,
      key: count[base] > 1 ? `${base}#${count[base]}` : base,
      group: el.type === 'radio' ? el.name : '',
      type: el.tagName === 'SELECT' ? 'select' : el.tagName === 'TEXTAREA' ? 'textarea' : el.type,
      kind: kindOf(el),
      label: labelOf(el),
      required: el.required || el.getAttribute('aria-required') === 'true',
      value: toggle ? String(el.checked) : el.value,
    };
  });
}
