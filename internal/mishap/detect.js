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
  // The box people write in at length is often a rich text editor.
  const editor = (el) => el.isContentEditable && !['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName);
  const usable = (root) => [...root.querySelectorAll('input,select,textarea,[contenteditable]:not([contenteditable=false])')].filter((el) => {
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
  // A form with several steps often puts Back before Next.
  const wayBack = /^\W*(back|prev|previous|cancel|reset|clear|show|atr[aá]s|volver|retour|annuler|zur[uü]ck|abbrechen|voltar|indietro|terug)\b/i;
  const buttons = [...root.querySelectorAll('button,input[type=submit],[role=button]')].filter((el) => {
    const r = el.getBoundingClientRect();
    return r.width > 1 && r.height > 1 && el.type !== 'reset' && !wayBack.test(el.innerText || el.value || el.getAttribute('aria-label') || '');
  });
  window.__submit = buttons.find((el) => el.getAttribute('type') === 'submit') ||
    buttons.find((el) => el.tagName === 'BUTTON' && !el.getAttribute('type')) || buttons.pop() || null;
  const count = {};
  return els.map((el, i) => {
    const toggle = el.type === 'checkbox' || el.type === 'radio';
    // Names survive a reload and positions may not, so match on names.
    const base = (el.name || el.id || labelOf(el) || el.type || 'editor') + (toggle ? `=${el.value}` : '');
    const rich = editor(el);
    count[base] = (count[base] || 0) + 1;
    return {
      index: i,
      key: count[base] > 1 ? `${base}#${count[base]}` : base,
      group: el.type === 'radio' ? el.name : '',
      type: el.tagName === 'SELECT' ? 'select' : el.tagName === 'TEXTAREA' || rich ? 'textarea' : el.type,
      kind: kindOf(el),
      label: labelOf(el),
      required: el.required || el.getAttribute('aria-required') === 'true',
      value: toggle ? String(el.checked) : rich ? el.innerText.replace(/\s+/g, ' ').trim() : el.value,
    };
  });
}
