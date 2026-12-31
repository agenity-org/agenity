// What is different between a step with a key and another one that is to come instead of it (docs/adr/0059, 1).

/** The lines that went and those that came, in the order of the text: [{ gone } | { new }]. Two that are the same give []. */
export function lines(was = '', is = '') {
  const a = was.split('\n'), b = is.split('\n');
  let from = 0, end = 0;
  while (from < Math.min(a.length, b.length) && a[from] === b[from]) from++;
  while (end < Math.min(a.length, b.length) - from && a[a.length - 1 - end] === b[b.length - 1 - end]) end++;
  const x = a.slice(from, a.length - end), y = b.slice(from, b.length - end), gone = (l) => ({ gone: l }), came = (l) => ({ new: l });
  if (x.length * y.length > 4e6) return [...x.map(gone), ...y.map(came)]; // too much to find what stayed in between
  const same = Array.from({ length: x.length + 1 }, () => new Uint32Array(y.length + 1)); // how many lines both still have in common
  for (let i = x.length - 1; i >= 0; i--) for (let j = y.length - 1; j >= 0; j--) same[i][j] = x[i] === y[j] ? same[i + 1][j + 1] + 1 : Math.max(same[i + 1][j], same[i][j + 1]);
  const all = [];
  for (let i = 0, j = 0; i < x.length || j < y.length;) {
    if (i < x.length && j < y.length && x[i] === y[j]) { i++; j++; }
    else if (j === y.length || (i < x.length && same[i + 1][j] >= same[i][j + 1])) all.push(gone(x[i++]));
    else all.push(came(y[j++]));
  }
  return all;
}

/** Everything else, each as { what, was, is }, with '' for nothing. t are the words of the steps, from says where a key comes from. */
export function others(was, is, t, from) {
  const list = (all) => [...(all || [])].sort().join(', ');
  const value = (v) => [v.about, v.kind === 'list' ? (v.of || []).join(', ') : v.kind === 'number' ? `${v.least || 0}–${v.most || 0}` : t.kinds[v.kind]].filter(Boolean).join(': ');
  const place = (s) => (s.at ? s.cluster || s.at : t.runsHere), work = (s) => [list(s.work?.files), s.work?.make].filter(Boolean).join(' · ');
  const all = [[t.does, was.does, is.does], [t.changes, was.place, is.place], [t.runsIn, place(was), place(is)], [t.hosts, list(was.hosts), list(is.hosts)], [t.tools, list(was.tools), list(is.tools)],
    [t.work, work(was), work(is)], [t.minutes, String(was.minutes || ''), String(is.minutes || '')], [t.back, was.back, is.back], [t.undoes, was.undoes, is.undoes]];
  const named = (of, shows) => {
    for (const name of new Set([...(was[of] || []), ...(is[of] || [])].map((o) => o.name))) {
      const one = (s) => { const o = (s[of] || []).find((x) => x.name === name); return o ? shows(o) || t.isThere : ''; };
      all.push([name, one(was), one(is)]);
    }
  };
  named('values', value);
  named('settings', (s) => [s.about, s.text].filter(Boolean).join(': '));
  named('keys', (k) => [k.about, from(k), k.file && t.asFile].filter(Boolean).join(', '));
  return all.map(([what, a, b]) => ({ what, was: a || '', is: b || '' })).filter((o) => o.was !== o.is);
}
