// The checks after each push of one project, as the daemon says them (delivery.Shown, docs/adr/0030 and 0039): which of them one sees, and how one of them is.

/** What waits and runs, and then the newest of each branch. */
export function roundsOf(checks) {
  const seen = new Set(), all = (checks?.rounds || []).filter((r) => r.state !== 'ended');
  return all.filter((r) => ['waits', 'runs'].includes(r.state) || (!seen.has(r.branch) && seen.add(r.branch))).slice(0, 8);
}
/** Why no result stands at the Git server, '' where they do. */
export const muteOf = (checks) => Object.values(checks?.mute || {})[0] || '';
/** It had its turn and still waits: a cluster has no computer for its box. */
export const held = (r) => r.state === 'runs' && r.waiting?.why;
/** All that is red about it is what it changes about the checks (docs/adr/0049). */
export const weaker = (r) => r.step === 'tests' && !!r.changes?.length;
export const waited = (r) => (Date.now() - new Date(r.asked).getTime()) / 1000;
