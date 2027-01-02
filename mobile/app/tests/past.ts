// What agents did, as Agenity keeps it (internal/runtimehttp/history.go): one at work with its steps, one that is gone, one of
// somebody else, one whose program tells nothing, and what came by itself.
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const one = (agent: object, more: object = {}) => ({
  agent: { kind: 'agent', team: 'bookshop', program: 'claude-code', program_name: 'Claude Code', model: 'claude-opus-5-6', account_of: '', began: ago(60 * 26), tickets: [], tokens: 0, steps: 0, raw: true, ...agent } as any,
  steps: [] as any[], made: [] as any[], called: [] as any[], left: 0, ...more,
});
export type Kept = ReturnType<typeof one>;

export const pastOf = (): Record<string, Kept> => Object.fromEntries([
  one({ id: 'id-kim', name: 'kim', by_agent: 'ada', account_of: 'Grace', where: 'This computer', tokens: 2_100_000, steps: 15, from: 'id-old', tickets: [{ number: 9, title: 'Search finds a book by its title' }] }, {
    steps: [
      { n: 1, at: ago(90), kind: 'told', by: 'ada', title: 'Please take the search.' },
      ...Array.from({ length: 11 }, (_, i) => ({ n: 2 + i, at: ago(88 - i), kind: 'read', of: 'file', title: `shelf/page-${i + 1}.go`, ok: true })),
      { n: 13, at: ago(50), kind: 'told', title: 'Please look at the search again' },
      { n: 14, at: ago(49), kind: 'thought', title: 'The index has no letters with accents.' },
      { n: 15, at: ago(48), kind: 'called', of: 'command', title: 'go test ./search', ok: false, why: 'One test is red', took: 12 },
    ],
    made: [{ of: 'file', title: 'search/books.go', at: ago(47), count: 3, added: 40, removed: 6 }, { of: 'ticket', title: 'Letters with accents', ticket: 12, at: ago(46), count: 1 }],
    called: [{ of: 'command', title: 'go', count: 4, failed: 1 }, { of: 'search', title: 'Search', count: 9 }],
  }),
  one({ id: 'id-ada', name: 'ada', by: '', steps: 0 }),
  one({ id: 'id-noor', name: 'noor', team: 'garden-sensors', silent: true }),
  one({ id: 'id-old', name: 'kim', by_agent: 'ada', ended: ago(60 * 20), how: 'handed_over', says: 'The search reads the titles.', next: 'id-kim', steps: 1, raw: false }, { steps: [{ n: 1, at: ago(60 * 21), kind: 'said', title: 'The search reads the titles.' }] }),
  one({ id: 'id-look', name: 'Morning look', kind: 'scheduled', ended: ago(60 * 5), how: 'failed', says: 'The Git server did not answer.', steps: 4, tokens: 12_000 }),
  one({ id: 'id-mia', name: 'mia', team: 'garden-sensors', by: 'Grace', account_of: 'Grace', ended: ago(60 * 30), how: 'removed', theirs: 'What it did is read by Grace alone.' }),
].map((is) => [is.agent.id, is]));

/** The list of those that are gone, as one asks for it: a page at a time. */
export function goneOf(past: Record<string, Kept>, q: URLSearchParams) {
  const kinds = q.get('kind')?.split(','), team = q.get('team'), since = q.get('since'), word = q.get('q')?.toLowerCase(), before = q.get('before'), many = Number(q.get('limit') ?? 50);
  const fit = Object.values(past).map((is) => is.agent).filter((a) => a.ended && (!kinds || kinds.includes(a.kind)) && (!team || a.team === team) && (!since || a.ended >= since) && (!word || `${a.name} ${a.says}`.toLowerCase().includes(word)))
    .sort((a, b) => b.ended.localeCompare(a.ended)), from = before ? fit.findIndex((a) => a.id === before) + 1 : 0, here = fit.slice(from, from + many);
  return { agents: here, ...(from + many < fit.length ? { next: here.at(-1).id } : {}), people: [{ id: 'p1', name: 'Ada', me: true }] };
}
