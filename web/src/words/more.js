// The person's own devices, the checks, clusters and costs, and the page of a project.
import { lang } from './lang.js';

const day = new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' });
const hour = new Intl.DateTimeFormat(lang, { weekday: 'short', hour: '2-digit', minute: '2-digit', hour12: false });
const on = (when) => (when ? ` on ${day.format(new Date(when))}` : '');
const lasts = (minutes) => (minutes >= 90 ? `${Math.round(minutes / 60)} hours` : `${minutes} minutes`);

export default {
  again: 'Try again',
  loading: 'Loading…',

  // The list
  groups: { browser: 'This browser', yours: 'What you have', agents: 'Your agents' },
  places: {
    appearance: 'Appearance', voice: 'Voice', accounts: 'Accounts', phones: 'Phones', people: 'People', clusters: 'Clusters', costs: 'Costs and limits',
    runtime: 'All agents', roles: 'Roles', skills: 'Skills', rules: 'Project rules', checks: 'Checks', about: 'About',
  },

  appearance: { why: 'It holds in this browser only.' },
  voice: { why: 'Speak with Agenity and with your agents, and let their answers be read to you.' },
  accounts: { why: 'Your subscriptions, your Git accounts and the places where agents run.' },

  // What holds for all agents
  runtime: {
    together: 'Helpers of one lead at the same time, at most',
    togetherWhy: 'A lead never goes over this number, also not after your yes to its plan.',
    togetherSaved: 'Saved. It holds from the next start of a helper on.',
    asks: 'Ask me before bigger work',
    asksWhy: 'Without it a lead begins at once and tells you its plan and what it has decided. You change that at any time with a word. It asks only when it wants more than you have set: helpers, the money of a day of a source of models, or a sum that you have named. With it, a lead waits for your yes when it needs more than three helpers or more money than it has.',
    asksOn: 'Saved. A lead asks you before its next plan.',
    asksOff: 'Saved. The next plan of a lead holds at once.',
    about: 'What every agent has to know about this place',
    aboutWhy: 'Every agent reads it, whatever its model is. Never write a password here.',
    aboutSaved: 'Saved. An agent hears it from its next start on.',
    aboutExample: 'For example: the test server is staging.example.org. Never write to the production database.',
    hears: (tools) => `What they hear from this installation${tools?.length ? `, with the tools of ${tools.join(', ')}` : ''}`,
    house: 'What you wrote for your own Claude Code',
    houseWhy: 'Only to read here. The agents have instructions of their own.',
  },

  about: {
    why: 'Agenity runs your agents as a team: you say what you want, they share the work, and you stay the one who decides.',
    version: 'Version',
    source: 'Source and guide',
    news: 'What is new',
    releases: 'All releases',
    keys: 'Keys',
    to: 'to',
    andArrow: 'and an arrow',
    next: 'Side by side: the next arrangement',
    beside: 'Side by side: the pane beside',
    out: 'In a terminal: out of it.',
    in: 'leads in again',
    close: 'Close what is open',
  },

  phones: {
    why: 'Talk to Agenity from anywhere: the app shows your chats and how far your projects are. Nothing has to be opened in your network, and nobody on the way can read along.',
    trouble: (why) => `Phones may not reach Agenity now: ${why}.`,
    isConnected: (name) => `“${name}” is connected.`,
    code: 'The code for the phone',
    open: 'Open the Agenity app on your phone.',
    get: 'Get the app',
    point: 'Point its camera at this code.',
    once: (seconds) => `It works once, for ${seconds >= 60 ? `${Math.ceil(seconds / 60)} more minutes` : `${seconds} more seconds`}. Show it to nobody: whoever has it can talk in your name.`,
    openHere: 'Open in the app',
    copy: 'Copy the link',
    copied: 'Copied',
    close: 'Close',
    connect: 'Connect a phone',
    connecting: 'One moment…',
    noHub: ['A phone finds this Agenity over a hub, and it has none. Start it with', 'and the address of one, or with', 'when phones reach it itself.'],
    list: 'Your phones',
    anew: 'It has to be connected anew after that.',
    remove: 'Remove',
    removeOf: (name) => `Remove ${name}`,
    keep: 'Keep',
    here: 'Connected now',
    used: (days) => (days < 1 ? 'Last used today' : days === 1 ? 'Last used yesterday' : `Last used ${days} days ago`),
  },

  roles: {
    why: 'A role is a duty, not an agent. In a small project one agent carries all of them; in a bigger one the lead shares them out.',
    areas: { leadership: 'Who leads', methodology: 'How the work goes', engineering: 'Who builds', operations: 'Who runs it', quality: 'Who checks' },
    noSkill: 'No skill of its own',
    skills: 'Skills it comes with',
    waits: 'the roles',
  },

  skills: {
    differs: 'How much more a model has to be told differs: Agenity measures it, and measures again when a new model comes.',
    levels: { none: 'Nothing more', light: 'Light', full: 'Whole text' },
    chosen: (when) => `You chose this${on(when)}.`,
    here: (when) => `Measured here${on(when)}.`,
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
    texts: 'The texts',
    textsAndCounts: 'The texts and what was measured',
    table: ['It was told', 'Faults found', 'False alarms'],
    found: (n, of) => `${n} of ${of}`,
    wrong: (n, tried) => `${n} in ${tried}`,
    shortest: 'The shortest text that does about as well as the best one stays.',
    everyModel: 'For every model',
    everyModelWhy: 'No model can know these: they are about Agenity, or you wrote them.',
    text: 'The text',
    byItself: 'Measure a new model by itself, one skill after the other, when that costs less than ten cents each or a subscription has room',
    waits: 'the skills',
  },

  costs: {
    subscriptions: 'Your subscriptions',
    signedOut: 'signed out',
    nobody: 'nobody works on it',
    next: 'takes over next',
    fiveHours: '5 hours',
    week: 'Week',
    used: (percent) => `${percent} % used`,
    /** When it is fresh again and how long it lasts, as far as each is known. */
    when: (fresh, minutes) => [fresh && `Fresh ${hour.format(new Date(fresh))}`, minutes && `${fresh ? 'lasts' : 'Lasts'} about ${lasts(minutes)} at this speed`].filter(Boolean).join(', '),
    unknown: 'You see how full it is once an agent works on it.',
    none: 'There is no subscription here.',
    handsOver: 'Agents on one that is nearly full hand over to the next one by themselves.',
    stays: 'Agents stay on their subscription. You can change that under “My subscriptions”.',
    agents: 'Your agents',
    agentsHere: 'The agents of this project',
    agent: 'Agent',
    answers: 'Answers for',
    runs: 'Runs on',
    paid: 'Paid',
    worth: 'Worth',
    of: (used, most) => `${used} of ${most}`,
    worthWhy: '“Worth” is the price of the same work where each word is paid. On a subscription you do not pay it: it shows who uses how much.',
    nobodyWorks: 'Nobody works yet.',
    waits: 'the costs',
    failed: 'The costs could not be shown',
  },

  rules: {
    none: 'There is no project yet',
    noneWhy: 'With your first work comes the first project, and its rules stand here.',
    project: 'Project',
    of: (project) => `Rules of ${project}`,
    example: 'Nothing is written yet. For example: write tests first. Ask before you change the prices.',
    save: 'Save',
    saving: 'Saving…',
    undo: 'Undo',
    saved: 'Saved. The agents of this project read it from now on.',
  },

  // The page of a project
  project: {
    undone: { ticket: 'Work without a ticket', sent: 'Not sent yet', saved: 'Not saved yet' },
    who: 'Who does what',
    noRoles: 'Nobody here has a role yet. The Tech Lead of a project carries all of them until it gives some away.',
    costs: 'Costs',
  },
};
