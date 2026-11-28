// The render audit: clipped text and overlapping controls. Evaluated in the page as (audit)().
() => {
  const name = (el) => {
    const id = el.id ? '#' + el.id : (typeof el.className === 'string' && el.className.trim()
      ? '.' + el.className.trim().split(/\s+/)[0] : '');
    const t = (el.textContent || '').replace(/\s+/g, ' ').trim().slice(0, 26);
    return `${el.tagName.toLowerCase()}${id}${t ? ` "${t}"` : ''}`;
  };
  const vis = (el) => {
    const cs = getComputedStyle(el);
    if (cs.display === 'none' || cs.visibility === 'hidden' || Number(cs.opacity) === 0) return false;
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  };

  /* Screen-reader-only text is clipped ON PURPOSE: the sr-only pattern hides it
     from sight (a 1px box, or clip-path: inset(50%)) while leaving it in the
     accessibility tree. Flagging it would punish correct a11y work. */
  const srOnly = (el) => {
    const cs = getComputedStyle(el);
    const r = el.getBoundingClientRect();
    if (r.width <= 1 || r.height <= 1) return true;
    if (cs.clipPath && cs.clipPath !== 'none' && /inset\(\s*50%/.test(cs.clipPath)) return true;
    if (cs.clip && cs.clip !== 'auto' && /rect\(\s*0(px)?[,\s]/.test(cs.clip)) return true;
    return /(^|\s)(sr-only|visually-hidden|visuallyhidden|screen-reader-only)(\s|$)/i
      .test(typeof el.className === 'string' ? el.className : '');
  };

  // ---- A. silently clipped text
  const clipped = [];
  for (const el of document.querySelectorAll('body *')) {
    if (!vis(el) || srOnly(el)) continue;
    // Only judge elements that own text directly — not layout wrappers.
    const ownsText = [...el.childNodes].some(n => n.nodeType === 3 && n.textContent.trim().length > 2);
    if (!ownsText) continue;
    const cs = getComputedStyle(el);
    const hiddenX = cs.overflowX === 'hidden' || cs.overflowX === 'clip';
    const hiddenY = cs.overflowY === 'hidden' || cs.overflowY === 'clip';
    const ellipsis = cs.textOverflow === 'ellipsis';
    if (hiddenX && !ellipsis && el.scrollWidth > el.clientWidth + 1) {
      clipped.push(`${name(el)} — ${el.scrollWidth - el.clientWidth}px of text cut off horizontally, no ellipsis`);
    } else if (hiddenY && el.scrollHeight > el.clientHeight + 1) {
      clipped.push(`${name(el)} — ${el.scrollHeight - el.clientHeight}px of text cut off vertically`);
    }
  }

  // ---- B. overlapping interactive controls
  const controls = [...document.querySelectorAll('a[href],button,input:not([type="hidden"]),select,textarea,[role="button"],[role="tab"],[role="menuitem"],[role="option"]')]
    .filter(el => vis(el) && !el.disabled)
    .map(el => ({ el, r: el.getBoundingClientRect(), positioned: /absolute|fixed/.test(getComputedStyle(el).position) }));
  const overlaps = [];
  /* A positioned control sitting wholly inside another is a deliberate inline
     affordance — the clear button in a search field, the reveal toggle in a
     password field. Layout collapse produces PARTIAL overlap instead. */
  const layeredAffordance = (a, b) => {
    const [small, big] = a.r.width * a.r.height <= b.r.width * b.r.height ? [a, b] : [b, a];
    const inside = small.r.left >= big.r.left - 1 && small.r.right <= big.r.right + 1
      && small.r.top >= big.r.top - 1 && small.r.bottom <= big.r.bottom + 1;
    return inside && small.positioned;
  };
  /* An inline link that wraps across lines has a bounding box spanning every
     line it touches, so a second link on the next line sits geometrically
     "inside" it and read as a 100% overlap. Compare the per-line boxes instead:
     that is what the reader actually sees. */
  const boxes = (c) => {
    const rects = [...c.el.getClientRects()].filter(r => r.width > 1 && r.height > 1);
    return rects.length ? rects : [c.r];
  };
  const hit = (ra, rb) => {
    const w = Math.min(ra.right, rb.right) - Math.max(ra.left, rb.left);
    const h = Math.min(ra.bottom, rb.bottom) - Math.max(ra.top, rb.top);
    return w > 1 && h > 1 ? w * h : 0;
  };

  for (let i = 0; i < controls.length; i++) {
    for (let j = i + 1; j < controls.length; j++) {
      const a = controls[i], b = controls[j];
      if (a.el.contains(b.el) || b.el.contains(a.el)) continue;   // nesting is not overlap
      if (layeredAffordance(a, b)) continue;
      let area = 0;
      for (const ra of boxes(a)) for (const rb of boxes(b)) area = Math.max(area, hit(ra, rb));
      if (area <= 1) continue;
      const smaller = Math.min(a.r.width * a.r.height, b.r.width * b.r.height);
      if (smaller > 0 && area / smaller > 0.25) {
        overlaps.push(`${name(a.el)} overlaps ${name(b.el)} by ${Math.round((area / smaller) * 100)}%`);
      }
    }
  }
  return { clipped, overlaps };
}
