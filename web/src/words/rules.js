// Rules: by what the agents work (docs/adr/0075). The names of the kinds of work and of the roles come from the daemon.
import { lang } from './lang.js';

const day = new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
const on = (when) => (when ? ` on ${day.format(new Date(when))}` : '');
const capital = (text) => text && text[0].toUpperCase() + text.slice(1);
export default {
  title: 'Rules',
  tabs: { who: 'Who does what', roles: 'Roles', skills: 'Skills' },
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

  role: {
    role: 'Role', name: 'Name', what: 'Answers for', text: 'What its agents are told', skills: 'Its skills',
    nobody: 'nobody', own: 'Your own', noSkill: 'none', more: (n) => `and ${n} more`,
    comes: { true: 'Comes with it', false: 'Does not come with it' },
    save: 'Save', saved: 'Saved', works: 'Its part in each work', copy: 'Copy', remove: 'Remove', keep: 'Keep it',
    new: 'New role', make: 'Make it', from: 'As a copy of', fromNone: 'None',
    removes: (name) => `Remove ${name}`, heir: 'Who takes over?', heirIs: 'Takes over', heirNone: 'Nobody', choose: 'Choose a role',
    heirWhy: 'Agents have this role, or it has the last word in a work.',
    gone: 'Removed', goneTo: (heir) => (heir ? `${heir} took over` : 'Nobody took over'), again: (name) => `Bring back ${name}`,
  },

  /** How much of a skill a model is told, and what was measured (docs/adr/0016). */
  skill: {
    skill: 'Skill', changed: 'changed', foundBy: (model) => `Faults found by ${model}`, table: ['It was told', 'Faults found', 'False alarms'],
    life: 'The life of a skill',
    states: { tried: 'Tried', use: 'In use', rests: 'Rests', retired: 'Retired' },
    steps: { more: ['helps in', 'more of 100'], rests: 'as good without it', retired: 'no role has it' },
    numbers: { more: 'In how many more of 100 a skill has to help', days: 'After how many days a skill is measured again', cents: 'For how many cents a skill is measured by itself' },
    everybody: 'the same for every model', always: 'every agent has it',
    everybodyWhy: 'No model can know this: it is about Agenity, or you wrote it.',
    counted: (found, without, of) => `${found} of ${of} with it, ${without} without`,
    levels: { none: 'Nothing more', light: 'Light', full: 'Whole text' },
    chosen: (when) => `You chose this${on(when)}.`,
    here: (when) => `Measured here${on(when)}.`,
    again: (days) => `That is more than ${days} ${days === 1 ? 'day' : 'days'} ago, so it is measured again.`,
    byAgenity: (when) => `Measured by Agenity${on(when)}.`,
    unmeasured: 'Nobody has measured this model yet, so it gets the whole text.',
    noExercise: 'Agenity has no exercise for this skill yet, so a model that it does not know gets the whole text.',
    model: 'Model',
    modelOn: (model, program) => `${model} on ${program}`,
    measure: 'Measure now',
    measuring: 'Measuring…',
    failed: (model, why) => `${model} was not measured: ${why}`,
    trial: (model, step, of) => `${model} is measured now${of ? `, part ${Math.max(step ?? 0, 1)} of ${of}` : ''}. Three agents at a time do the same exercise, each with another text. It takes a few minutes.`,
    noModel: 'Once an agent works here, you see for its model how much it is told.',
    told: (skill, model) => `${skill}: what ${model} is told`,
    back: 'Take it back',
    found: (n, of) => `${n} of ${of}`,
    wrong: (n, tried) => `${n} in ${tried}`,
    shortest: 'The shortest text that does about as well as the best one stays.',
    byItself: 'Measure a new model by itself', after: ['and again after', 'days,'], cheap: ['when a skill costs at most', 'cents or a subscription has room'],
  },

  inGit: (path, when) => `In the repository as ${path}, written ${when}`,
  soonInGit: (path) => `In a minute in the repository as ${path}`,
  notInGit: (path, why) => `Not in the repository as ${path}: ${why}`,
  now: 'The page shows an earlier moment. These are the rules of now.',
};
