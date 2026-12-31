// What Home says, and the questions and the things to look at that stand in the chat too.
const times = (n) => (n === 1 ? 'once' : `${n} times`);
const many = (n, one) => `${n} ${one}${Number(n) === 1 ? '' : 's'}`;
const some = (n) => `${n < 10 ? Math.round(n * 10) / 10 : Math.round(n)}`;

export default {
  title: 'Home',
  project: 'Project',
  all: 'All projects',
  /** What a project is called. The agents that belong to none are in one that the daemon calls "default". */
  called: (project) => (project && project !== 'default' ? project : 'Without a project'),
  /** What an agent is called. "lead", "lead-2" and "shop-lead" are no names that a person gave: such a lead is called what it is. */
  agent: (name, leads) => (leads && /(^|-)lead(-\d+)?$/.test(name) ? 'Tech Lead' : name),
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
  waited: (days, asked, hours) => `${days === 1 ? 'Today' : `In the last ${days} days`} you were asked ${times(asked)}, and that waited ${hours < 1 ? many(Math.max(1, Math.round(hours * 60)), 'minute') : many(some(hours), 'hour')} in all.`,
  youDecide: 'You decide',
  answer: 'Answer …',
  somethingElse: 'Something else …',
  yourAnswer: 'Your answer',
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

  // What agents say that did not work, since the person was here. It asks nothing of them.
  wrong: 'What went wrong',
  moreWrong: (n) => `And ${n} more`,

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
  what: { ticket: 'Done', finished: 'Finished', decision: 'Decided', question: 'Needs no answer any more' },
  itWas: (what, text) => `${what}: ${text}`,
  takeBack: 'Take back',
  takesBack: 'Taking it back …',
  tookBack: 'Taken back. The agent undoes it where that is possible.',
  decided: (n) => `Decided for you before that: ${n}`,
};
