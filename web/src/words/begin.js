// New work, one more agent, what an agent runs on, and the first steps of a person.
import { lang, within } from './lang.js';

/** "every Monday, Thursday at 08:00", as the daemon says it of a routine that is there: { at, every, days } */
function comesAt({ at, every, days }) {
  const WEEK = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'], name = (day) => new Date(Date.UTC(2024, 0, 1 + WEEK.indexOf(day))).toLocaleDateString(lang, { weekday: 'long', timeZone: 'UTC' });
  const on = days.length === 7 ? 'every day' : days.join() === WEEK.slice(0, 5).join() ? 'every working day' : `every ${days.map(name).join(', ')}`;
  return every ? `every ${every === 1 ? 'hour' : `${every} hours`}, counted from ${at}${days.length === 7 ? '' : `, ${on}`}` : `${on} at ${at}`;
}

export default {
  /** One button does two things after another, or the page waits for one. */
  whatIsThere: 'what is there',
  notSaid: (why) => `Agenity did not say what is there: ${why}`,
  trust: 'Trust this folder and start',
  anyway: 'Start it anyway',
  change: 'Change',
  done: 'Done',

  // New work
  lead: {
    ask: 'What do you want to get done?',
    why: 'Your lead asks what it needs to know and begins. It starts more agents when the work needs them.',
    // What becomes of what somebody has written
    becomes: 'What it becomes',
    kinds: { task: 'Small task', ticket: 'Ticket', project: 'New project', routine: 'Routine' },
    asTask: 'Agenity itself does it now and answers in its chat. It belongs to no project.',
    asTicket: (kind) => `It is on the Board at once, as a ticket of the kind ${kind}.`,
    asRoutine: (when) => `It comes back by itself: ${comesAt(when)}. You see its form before it begins.`,
    ticket: (number, words) => `Ticket #${number}: ${words}`,
    isTicket: (number) => `Ticket #${number} is on the Board.`,
    noTicket: (why) => `No ticket was made, and the lead has it as a message: ${why}`,
    further: 'Go on',
    example: 'For example: a website for my coffee shop, with the menu and the opening hours',
    send: 'Send',
    starting: 'Your lead is starting…',
    sending: 'Sending…',
    held: 'There is no line to Agenity. This goes out by itself when there is one again, as long as you stay here. Your words are kept in any case.',
    notYet: 'Do not send it yet',
    // The project has a lead already. `name` is empty where nobody gave it one.
    goesTo: (name, team) => `It goes to ${name ? `${name}, the lead` : 'the Tech Lead'} of ${team}, who works on this project already.`,
    startsAgain: (name) => `${name || 'The Tech Lead'} does not run. It starts again when you send this.`,
    readsLater: (name) => `${name || 'The Tech Lead'} does not run at this moment. It reads this as soon as it runs again.`,
    second: (team) => `A second project begins beside ${team}, with a lead of its own.`,
    changeWho: 'Change who does it',
    doneWho: 'Done with who does it',
    who: 'Who does it?',
    leadOf: (name, team) => `${name ? `${name}, the lead` : 'Tech Lead'} of ${team}`,
    asSecond: 'A new lead, in a second project on the same code',
    whatSecond: (team) => `It has a conversation and a plan of its own, and the code and the tickets are the same as in ${team}. Neither lead hears what you say to the other one.`,
    gone: (name) => `${name || 'The Tech Lead'} is not there any more. Look once more at who does it, then send it again.`,
    orGoOn: 'Or go on with a lead that is there',
    goOn: (name, team) => (name ? `Go on with ${name} in ${team}` : `Go on with the Tech Lead of ${team}`),
    speak: 'Speak instead of typing',
    stopListening: 'Stop listening',
    hears: 'You are speaking.',
    writes: 'Writing down what you said.',
    listens: 'Listening.',
    gitUnknown: (why) => `Your Git accounts are not known: ${why}`,
    changeProject: 'Change the project',
    /** The line under the box: which project it is for. `name` is bold. */
    newProject: 'A new project',
    onAccount: (account) => `on ${within(account)}`,
    project: 'Project',
    leadSpoken: (team) => `the lead of ${team}`,
    doneProject: 'Done with the project',
    nameFault: 'The name of a project has 3 to 40 letters, digits or hyphens.',
    isTaken: (name) => `There is a project ${name} already. Choose it in the list, or take another name.`,
    is: 'Your lead is',
    what: 'the lead',
  },

  // One more agent
  add: {
    nobody: 'Nobody works in this team, so it has no project yet. Begin with “New work”: the lead that you get there starts the others.',
    beside: (name, leads) => `It works on the same project as ${name}.${leads ? ` You do not have to do this: ${name} starts the agents that the work needs. If you add one yourself, tell ${name} about it.` : ''}`,
    forWhat: 'What does it answer for?',
    name: 'Its name',
    start: 'Start it',
    starting: 'It is starting…',
    first: 'Choose what it answers for first.',
    who: 'this agent',
    is: 'It is',
    what: 'the program and the model',
    roles: 'what an agent can answer for',
  },

  // The program, the model and the account of a new agent
  runs: {
    line: (says, program, model) => `${says} ${program}${model ? ` with ${model}` : ''}.`,
    changeOf: (what) => `Change ${what}`,
    doneWith: (what) => `Done with ${what}`,
    first: 'First connect your account. You need to do that only once.',
    program: 'Program',
    programOf: (who) => `Program for ${who}`,
    model: 'Model',
    modelOf: (who) => `Model for ${who}`,
    itsOwn: 'its own choice',
    account: 'Account',
    accountOf: (who) => `Account for ${who}`,
    ofComputer: 'the sign-in of this computer',
    pick: 'Choose an account',
    ended: (label) => `${label} (sign-in ended)`,
    signInAgain: (maker) => `The ${maker} sign-in has ended. Sign in again`,
    connect: (maker) => `Connect ${maker} account`,
    addKey: 'Add a key',
    keyFor: (name) => `The key for ${name}`,
    getKey: 'Get a key',
    saveKey: 'Save key',
    saving: 'Saving…',
    login: ['It can also use the sign-in of this computer: run', 'there once. Then no account is needed here.'],
  },

  // The window of a sign-in to a subscription
  signIn: {
    title: (maker, again, there) => `Sign in to ${maker}${there ? ' in your cluster' : again ? ' again' : ''}`,
    same: (who) => `Sign in to the same account: ${who}`,
    how: (program, how, first, there) => [`This is ${program} itself.`, how, 'Agenity keeps no copy of your sign-in.', first, there && 'This window runs in a small container of your cluster and opens in a moment. The first time that can take some minutes.'].filter(Boolean).join(' '),
    starting: (program) => `Starting ${program}…`,
    fails: (why) => `The sign-in does not start: ${why}`,
    nobody: 'Nobody is signed in. The window says why.',
    left: 'This sign-in ended when you left the page.',
    name: 'Name (optional)',
    example: 'for example Work',
    paste: 'Paste the code',
    // For an account that nobody has signed in to in the cluster; its name stands between the two. Nobody has to: it only makes something better,
    // so only the settings say it.
    share: 'Agents on',
    shareWhat: (maker) => `share one container and its memory. Give each its own: that needs one more sign-in with ${maker}, once.`,
    /** Here somebody has to, and Home says it too: these do nothing before it. It stands behind the name of the account. */
    waits: (names, maker) => `: ${names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names.at(-1)} wait` : `${names[0]} waits`} until you sign in with ${maker} in your cluster, once.`,
    here: (maker) => `Sign in with ${maker}`,
    hereFor: (who, maker) => `Sign in with ${maker} for ${who}`,
  },

  // Instead of them, before what the daemon says of it
  notYet: 'You cannot begin yet',
  // The first steps
  first: {
    title: 'Set up Agenity',
    why: 'Four short steps. Then you tell your lead what you want to get done. You can change all of this later.',
    toDo: 'to do',
    back: 'Back',
    next: 'Next',
    begin: 'Begin',
  },
};
