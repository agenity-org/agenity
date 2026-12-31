// What Home says, and the questions and the things to look at that stand in the chat too.
const times = (n) => (n === 1 ? 'once' : `${n} times`);
const some = (n) => `${n < 10 ? Math.round(n * 10) / 10 : Math.round(n)}`;

const dollars = (n) => `$${(n || 0).toFixed(2)}`;

export default {
  title: 'Home',
  project: 'Project',
  all: 'All projects',
  noProject: 'Without a project',
  lead: 'Tech Lead',
  of: (who, project) => `${who} · ${project}`,
  the: 'your project',
  theAll: 'your projects',

  // When something was.
  now: 'just now',
  minutesAgo: (n) => (n === 1 ? '1 minute ago' : `${n} minutes ago`),
  yesterday: (clock) => `yesterday, ${clock}`,
  day: (day, clock) => `${day}, ${clock}`,
  since: (when) => `since ${when}`,

  // The head.
  wasSo: (when) => `How it was: ${when}`,
  points: 'Points proven',
  tickets: 'Tickets proven', // while nobody has sized one
  pointsOf: (proven, of) => `${proven} of ${of}`,
  guessed: (n) => (n === 1 ? 'One point is a guess: that ticket has no size yet.' : `${n} points are a guess: their tickets have no size yet.`),
  oldTickets: (when) => `The Git server does not answer. The tickets are as they were ${when}.`,
  noServer: 'The Git server does not answer. The tickets are as Agenity knew them last.',
  notShown: 'Your project cannot be shown now',
  notNew: (when) => `This is how it was ${when}`,
  none: 'There is no project yet',
  noneWhy: 'Say what you want to get done. Agenity makes the project and finds who does it.',
  begin: 'Say what you want',

  // For you.
  forYou: 'For you',
  forYouThen: 'Waited for you then',
  only: 'Only what nobody else can answer.',
  nothing: 'Nothing waits for you.',
  goesOn: 'Nothing waits for you. The team goes on.',
  nothingThen: 'Nothing.',
  waited: (days, asked, hours) => `In the last ${days} days you were asked ${times(asked)}, and that waited ${hours < 1 ? `${Math.max(1, Math.round(hours * 60))} minutes` : `${some(hours)} hours`} in all.`,
  youDecide: 'You decide',
  answer: 'Answer …',
  somethingElse: 'Something else …',
  yourAnswer: 'Your answer',
  readPlan: 'Read the plan',
  plan: {
    of: (lead) => `The plan of ${lead}`,
    helps: 'Who helps',
    runs: (program, model, skills) => [program, model, skills.length && `with the skills ${skills.join(', ')}`].filter(Boolean).join(', '),
    alone: (lead) => `${lead} does it alone.`,
    /** How much it takes: so many helpers at the same time, 0 for none, and so many dollars. */
    size: (helpers, usd) => [helpers && `At most ${helpers} ${helpers === 1 ? 'helper' : 'helpers'} at the same time`, usd && `${helpers ? 'and at' : 'At'} most ${dollars(usd)} in all`].filter(Boolean).join(', '),
    untilYes: (size) => `Until you say yes the work goes on with less: ${size ? size[0].toLowerCase() + size.slice(1) : 'without a helper'}.`,
    used: (usd) => `${dollars(usd)} are used so far. When the money is used up, all of them stop asking their models.`,
    uncounted: (programs) => `${programs.join(' and ')} works on your own account there. Agenity cannot count or limit what that costs.`,
  },
  answered: (text) => `Your answer: ${text}`,
  untilThen: 'Until then:',

  // To look at.
  look: 'To look at',
  nothingNew: 'Nothing new.',
  large: (name) => `See it large: ${name}`,
  files: (n) => (n === 1 ? '1 file' : `${n} files`),
  download: (name, size) => `Download ${name}, ${size}`,
  bytes: (n) => (n < 1000 ? `${n} bytes` : n < 1e6 ? `${Math.round(n / 1000)} KB` : `${(n / 1e6).toFixed(1)} MB`),
  keepProject: 'Keep for the project',
  keepMe: 'Keep for me',
  keepNo: 'No',
  keeping: 'Keeping it …',
  keptProject: 'Kept for the project:',
  inRepo: 'in its repository.',
  keptMe: (where) => `Kept for you ${where}.`,
  notKept: 'Not kept.',
  mine: 'Kept for you',
  mineCount: (n) => `Kept for you: ${n}`,
  mineAt: (folder) => `It lies in the folder ${folder}, on the computer where Agenity runs. Nobody else sees it here.`,
  mineWhat: 'what you have kept',
  mineTrouble: 'What you have kept cannot be shown now',
  mineNone: 'Nothing is kept here any more',
  keptAt: (when) => `kept ${when}`,
  drop: 'Delete',
  dropSure: 'Press again to delete it',

  // The rest of the page.
  projects: 'Your projects',
  work: 'At work',
  workThen: 'In work then',
  nobody: 'Nobody is at work now.',
  ticket: (n) => `#${n}`,
  newFirst: 'New in the last day',
  newSince: (when) => `New since ${when}`,
  newThen: 'What was new then',
  unchanged: 'Nothing has changed.',
  same: (when) => `Nothing has changed since ${when}.`,
  sameFirst: 'Nothing is new in the last day.',
  sameThen: 'Nothing was new then.',
  more: (n) => `And ${n} more. They stand in the chats and on the board.`,
  // What happened, in one word each.
  what: { ticket: 'Done', finished: 'Finished', decision: 'Decided', problem: 'A problem', question: 'Needs no answer any more' },
  itWas: (what, text) => `${what}: ${text}`,
  takeBack: 'Take back',
  takesBack: 'Taking it back …',
  tookBack: 'Taken back. The agent undoes it where that is possible.',
  decided: (n) => `Decided for you before that: ${n}`,
};
