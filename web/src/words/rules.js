// Rules: by what the agents work (docs/adr/0075). The names of the kinds of work and of the roles come from the daemon.
import { lang } from './lang.js';

const day = new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
const on = (when) => (when ? ` on ${day.format(new Date(when))}` : '');
const capital = (text) => text && text[0].toUpperCase() + text.slice(1);
export default {
  title: 'Rules',
  tabs: { who: 'Who does what', roles: 'Roles', skills: 'Skills', limits: 'Limits', texts: 'Texts', keys: 'Keys' },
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

  /** What is read a second time (docs/adr/0085): two lists, at that line of the table. */
  twice: {
    labels: 'Labels of a ticket', paths: 'Paths of changed files', none: 'none', title: 'Which tickets are read a second time',
    short: (labels, paths) => (labels || paths ? `${labels} ${labels === 1 ? 'label' : 'labels'}, ${paths} ${paths === 1 ? 'path' : 'paths'}` : 'no ticket'),
    what: 'Whoever does this row reads a ticket with one of these labels or paths, and never what they have worked at. Every other ticket goes on without it.',
    eachLine: 'One on each line.', pathWhy: 'One on each line: payments/ is a folder, *.sql are files.',
  },

  role: {
    role: 'Role', name: 'Name', what: 'Answers for', text: 'What its agents are told', skills: 'Its skills',
    nobody: 'nobody', own: 'Your own', noSkill: 'none', more: (n) => `and ${n} more`,
    comes: { true: 'Comes with it', false: 'Does not come with it' },
    save: 'Save', saved: 'Saved', works: 'Its part in each work', copy: 'Copy', remove: 'Remove', keep: 'Keep it',
    new: 'New role', make: 'Make it', from: 'As a copy of', fromNone: 'None',
    removes: (name) => `Remove ${name}`, heir: 'Who takes over?', heirIs: 'Takes over', heirNone: 'Nobody', choose: 'Choose a role',
    heirWhy: 'Agents have this role, or it has the last word in a work.',
    model: 'Thinks with', bySize: 'By the size of the ticket', byBest: 'What leads best', notHere: (model) => `${model}, no subscription has it now`, thinks: (model) => `Thinks with ${model}`,
    modelWhy: 'Holds for each agent that a lead starts with this role from now on.', leadWhy: 'A new lead begins on it, and whoever starts one can choose another.',
    gone: 'Removed', goneTo: (heir) => (heir ? `${heir} took over` : 'Nobody took over'), again: (name) => `Bring back ${name}`,
  },

  /** The names, units and meanings of the limits come from the daemon (docs/adr/0080). */
  limit: {
    area: 'Part', every: 'Every part',
    shipped: 'as shipped', above: (by, when) => `as in all projects${by ? `: ${[by, when].filter(Boolean).join(', ')}` : ''}`, everywhere: 'the same in all projects', somebody: 'Somebody',
    less: (name) => `Less: ${name}`, more: (name) => `More: ${name}`, backTo: (value) => `Back to ${value}`,
    under: (area, name) => capital(name.startsWith(`${area} `) ? name.slice(area.length + 1) : name), // the heading is not said again in each row
    setTo: (value) => `Set it to ${value}`, leave: 'Leave it',
    technical: 'Technical', technicalSays: (n) => `${n} numbers of the program that steer no work, to read`, several: 'several numbers',
  },

  /** The names of the texts and who reads them come from the daemon too. */
  text: {
    house: 'What you wrote for your own Claude Code', houseAt: '~/.claude/CLAUDE.md', houseWhy: 'Only to read here. The agents have instructions of their own.',
    text: 'Text', undo: 'Undo', nobody: 'nothing written', must: 'The text needs it.',
    letters: (n, most) => `${n.toLocaleString('en')} of ${most.toLocaleString('en')} letters`,
    long: (n, most) => `This text has ${n.toLocaleString('en')} letters, and there is room for ${most.toLocaleString('en')}.`,
    lacks: (mark, is) => `This text needs {${mark}} somewhere: ${is}.`,
    back: { shipped: 'Back to the text as shipped', all: 'Back to the text of all projects', none: 'Take it out' },
    before: { shipped: 'The text as shipped', all: 'The text of all projects' },
    holds: {
      ticket: 'Holds from the next ticket on. Who is in the middle of one works on with the text it began with.',
      ...Object.fromEntries(['everybody', 'project', 'lead', 'lead-asks', 'place'].map((id) => [id, 'Holds from the next start of an agent on. Who is at work goes on with the text it began with.'])),
      itself: 'Holds from the next time it begins anew. Until then it goes on with the text it began with.',
    },
    example: 'For example: write tests first. Ask before you change the prices.',
    examplePlace: 'For example: the test server is staging.example.org. Never write to the production database. Never write a password here.',
    ofOne: 'Choose a project above, and it has a text of its own as well.',
    installation: 'What this installation says about itself:',
    tools: (names) => `Every agent has the tools of ${names.join(', ')}.`,
  },

  /** The steps with a key (docs/adr/0059). Their other words are in steps.js. */
  key: {
    step: 'Step', its: 'Its key', starts: 'Who starts it', before: 'Before it runs', last: 'Last time', new: 'New step',
    byRules: (who) => `${capital(who || 'nobody')}, by Who does what`, lead: 'The lead', every: 'Every agent', you: 'Only you', only: (name) => `Only ${name}`,
    asked: 'You are asked', isAsked: (name) => (name ? `${name} is asked` : 'A person is asked'), nobody: 'Nobody is asked', itself: (name) => (name ? `${name} runs it` : 'You run it yourself'), nobodys: 'Nobody answers for it',
    never: 'never', proposes: (agent) => `${capital(agent)} proposes it.`, where: 'In which project?',
    none: 'No step gets a key yet', noneWhy: 'What needs a key: a release, a version on a server.',
    sees: 'An agent never sees a key. Agenity runs the step, the agent sees what came out of it.',
  },

  /** How much of a skill a model is told, and what was measured (docs/adr/0016). */
  skill: {
    skill: 'Skill', changed: 'changed', foundBy: (model) => `Faults found by ${model}`, table: ['It was told', 'Faults found', 'False alarms'],
    new: 'New skill', what: 'When it helps', text: 'Its text', for: 'Comes with',
    leaves: (roles) => (roles.length ? `No agent gets it from then on. It came with ${roles.join(', ')}.` : 'No role has it.'),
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
    byMaker: (when) => `The connector that brings this model says so${on(when)}.`,
    unmeasured: 'Nobody has measured this model yet, so it gets the whole text.',
    noExercise: 'Agenity has no exercise for this skill yet, so a model that it does not know gets the whole text.',
    ownWhy: 'Agenity cannot measure a skill of your own, so every model gets its whole text until you choose.',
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
