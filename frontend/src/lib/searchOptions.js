// Search helpers for SearchSelect (a select with a search box).

// matchOptions filters options by a search text over their label and
// value (and keywords): every word must appear. Options whose value starts
// with the text come first ("kg" → KGS before others).
export function matchOptions(options, query) {
  const words = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return options;
  const hits = options.filter((o) => {
    const hay = `${o.value} ${o.label} ${o.keywords || ''}`.toLowerCase();
    return words.every((w) => hay.includes(w));
  });
  const q = words[0];
  const rank = (o) => (String(o.value).toLowerCase().startsWith(q) ? 0 : String(o.label).toLowerCase().includes(q) ? 1 : 2);
  return hits.map((o, i) => [o, i]).sort((a, b) => rank(a[0]) - rank(b[0]) || a[1] - b[1]).map(([o]) => o);
}
