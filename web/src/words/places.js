// Where the parts of a push run: on the page Connectors, above the Pipeline, and on the phone.
/** The places that Agenity has by itself (delivery.Site). A cluster of the person has the name that they gave it. */
const HERE = { computer: 'The computer of Agenity', cluster: 'The cluster of Agenity', building: 'A cluster of yours', beside: 'Beside Agenity, without a box' };
const firstOf = (names) => (names.length > 1 ? `${names[0]} and ${names.length - 1} more` : names[0] ?? '');

export default {
  parts: { git: 'Code', checks: 'Checks run on', tests: 'Test place', release: 'Released to' },

  runsAt: (checks) => checks.clusters?.find((c) => c.id === checks.settings?.at)?.name ?? HERE[checks.where?.place === 'box' ? checks.where.kind : 'beside'] ?? HERE.cluster,
  /** Where the commands of agents run, away from them: nowhere without boxes. */
  testsAt(checks) { return checks.off || checks.where?.place !== 'box' ? '' : this.runsAt(checks); },
  /** Where a release of a project goes: the places of its steps with a key, else what its tags say. '' while there is none. */
  releasesTo: (keyed, steps) => firstOf([...new Set((keyed.steps ?? []).filter((s) => s.accepted && !s.undoes).map((s) => s.place || s.name))]) || (steps.includes('rolled_out') ? 'Tags of the repository' : ''),

  twoVoices: (listens, speaks) => `${listens} listens, ${speaks} speaks`,
  eachItself: 'Each project has its own',
  silent: (name) => `${name} does not run.`,
  signsIn: (name) => `${name} needs a new sign-in.`,
  away: (name) => `${name} has no line now.`,
  ended: (n) => (n === 1 ? 'One sign-in has ended.' : `${n} sign-ins have ended.`),
};
