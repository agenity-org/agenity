// Places: where each part of the work runs.
/** The places that Agenity has by itself (delivery.Site). A cluster of the person has the name that they gave it. */
const HERE = { computer: 'The computer of Agenity', cluster: 'The cluster of Agenity', building: 'A cluster of yours', beside: 'Beside Agenity, without a box' };
const firstOf = (names) => (names.length > 1 ? `${names[0]} and ${names.length - 1} more` : names[0] ?? '');

export default {
  title: 'Places',
  looks: 'where each part runs',
  tabs: { all: 'Where it runs', about: 'About Agenity' },
  part: 'Part', now: 'Now', orElse: 'Choose',
  parts: { git: 'Code', agents: 'Agents', checks: 'Builds and checks', tests: 'Test place', release: 'Released to', models: 'Models', voice: 'Voice', clusters: 'Your clusters' },
  about: {
    git: 'With tickets and pull requests', agents: 'Where each of them works', checks: 'After each push', tests: 'Where the work is tried before it goes out',
    release: 'Where people use it', models: 'What the agents think with', voice: 'What hears you and reads to you', clusters: 'More room of your own',
  },
  none: { git: 'no Git server yet', agents: 'no place yet', checks: 'no checks here', tests: 'no test place yet', release: 'no release yet', models: 'no subscription yet', voice: 'No voice', clusters: 'none yet' },
  unread: 'Not known now',

  runsAt: (checks) => checks.clusters?.find((c) => c.id === checks.settings?.at)?.name ?? HERE[checks.where?.place === 'box' ? checks.where.kind : 'beside'] ?? HERE.cluster,
  /** Where Agenity runs them as long as nobody chooses a cluster. */
  itself: (checks) => HERE[checks.own] ?? HERE.beside,
  /** Where the commands of agents run, away from them: nowhere without boxes. */
  testsAt(checks) { return checks.off || checks.where?.place !== 'box' ? '' : this.runsAt(checks); },
  /** Where a release of a project goes: the places of its steps with a key, else what its tags say. '' while there is none. */
  releasesTo: (keyed, steps) => firstOf([...new Set((keyed.steps ?? []).filter((s) => s.accepted && !s.undoes).map((s) => s.place || s.name))]) || (steps.includes('rolled_out') ? 'Tags of the repository' : ''),

  named: (names) => (names.length === 2 ? names.join(' and ') : firstOf(names)),
  times: (name, n) => (n > 1 ? `${name} (${n})` : name),
  twoVoices: (listens, speaks) => `${listens} listens, ${speaks} speaks`,
  eachItself: 'Each project has its own',
  notReady: 'not ready yet',
  notAllowed: 'not allowed here',
  silent: (name) => `${name} does not run.`,
  signsIn: (name) => `${name} needs a new sign-in.`,
  away: (name) => `${name} has no line now.`,
  ended: (n) => (n === 1 ? 'One sign-in has ended.' : `${n} sign-ins have ended.`),

  connectGit: 'Connect another one',
  connectModels: 'Connect another one',
  connectCluster: 'Connect a cluster',
  withChecks: 'It goes with builds and checks',
  atPipeline: 'Set it at the pipeline',
  more: (n) => `${n} more`,
};
