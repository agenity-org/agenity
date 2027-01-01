// Rules: by what the agents work (docs/adr/0075). The names of the kinds of work and of the roles come from the daemon.
const capital = (text) => text && text[0].toUpperCase() + text.slice(1);
export default {
  title: 'Rules',
  tabs: { who: 'Who does what' },
  you: 'You',
  people: 'People',
  /** A part in a work, by its letters. */
  parts: { R: 'Does it', A: 'Has the last word', AR: 'Does it and has the last word', C: 'Is asked before', I: 'Hears of it after', '': 'Nothing to do with it' },
  /** A role by its ID, where its name is long for a column. */
  short: { 'finance-manager': 'Finance', 'frontend-developer': 'Frontend', 'backend-developer': 'Backend', 'devops-sre': 'DevOps', 'qa-engineer': 'QA', 'security-engineer': 'Security', 'code-reviewer': 'Reviewer' },
  holds: (project) => (project ? `Only in ${project}` : 'In all projects'),
  carries: (roles, leads) => capital([leads ? 'leads' : '', !roles.length ? (leads ? '' : 'no role') : roles.length > 2 ? `${roles.length} roles` : roles.join(', ')].filter(Boolean).join(', ')),
  cell: (work, who, part, changed) => `${work}, ${who}: ${part}${changed ? ', changed' : ''}`,
  ofCell: (work, who) => `${work}: ${who}`,
  yours: 'Nothing goes live without your yes',
  whoThen: 'Who has the last word then?',
  the: 'the rules',
  failed: 'The rules cannot be read now',

  changed: (n) => `${n} changed`,
  whatChanged: 'What was changed here',
  log: 'Who changed what, and when',
  was: (part) => `Without the change: ${part}`,
  by: (name, when) => [name, when].filter(Boolean).join(', '),
  back: 'Back to what it was',
  allBack: 'All back to what it was',
  is: (who, part) => `${who}: ${part}`,

  inGit: (path, when) => `In the repository as ${path}, written ${when}`,
  soonInGit: (path) => `In a minute in the repository as ${path}`,
  notInGit: (path, why) => `Not in the repository as ${path}: ${why}`,
  now: 'The page shows an earlier moment. These are the rules of now.',
};
