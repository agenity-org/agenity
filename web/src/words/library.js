// What the page Library says (docs/adr/0036, 0044).
const KINDS = { decision: 'Decision', lesson: 'Lesson', rule: 'Rule for agents', text: 'Document', code: 'Code', commit: 'Commit', ticket: 'Ticket', change: 'Pull request', message: 'Message', name: 'Name', term: 'Term' };
// Two forms each: one, and more than one.
const MANY = { decision: ['decision', 'decisions'], lesson: ['lesson', 'lessons'], rule: ['rule for agents', 'rules for agents'], text: ['document', 'documents'], code: ['file of code', 'files of code'], commit: ['commit', 'commits'], ticket: ['ticket', 'tickets'], change: ['pull request', 'pull requests'] };
// Files that Agenity knows by their names only: how they are called, their number, and why.
const UNREAD = {
  pdf: ['PDF, not read', ['PDF', 'PDFs'], 'Agenity has not read this PDF yet. It knows only its name.'],
  picture: ['Scan or picture', ['scan or picture', 'scans or pictures'], 'This file is a picture, also where it shows a text, and Agenity cannot read pictures yet. It knows only its name.'],
  slides: ['Slides, not read', ['file of slides', 'files of slides'], 'Agenity cannot read slides yet. It knows only the name of this file.'],
  older: ['File, not read', ['file in an old format', 'files in an old format'], 'This is an older format, and Agenity cannot read it. Saved as .docx or .xlsx it can.'],
  password: ['Locked file', ['locked file', 'locked files'], 'This file is locked with a password. Agenity knows only its name.'],
  broken: ['Damaged file', ['damaged file', 'damaged files'], 'This file is damaged, so nothing of it can be read.'],
  large: ['File, not read', ['file that is too large', 'files that are too large'], 'This file is too large to be read. Agenity knows only its name.'],
};
const unread = (kind) => UNREAD[/^unread:(.*)$/.exec(kind)?.[1]];
const some = (n, one, more) => (n === 1 ? `1 ${one}` : `${n} ${more}`);
// What a document has and its text here does not show.
const LEFT = {
  comments: (n) => some(n, 'comment', 'comments'), pictures: (n) => some(n, 'picture', 'pictures'), hidden: (n) => some(n, 'hidden place', 'hidden places'),
  sheets: (n) => some(n, 'hidden sheet', 'hidden sheets'), rows: (n) => some(n, 'row at the end', 'rows at the end'),
  scans: (n) => some(n, 'page that is a picture', 'pages that are pictures'), pages: (n) => some(n, 'page at the end', 'pages at the end'),
};

export default {
  title: 'Library',
  ask: 'Ask the library',
  placeholder: 'Why did we do it this way?',
  answer: 'Answer',
  looking: 'what the project knows',
  kind: (kind) => KINDS[kind] || unread(kind)?.[0] || 'Source',
  counted: (kind, n, number) => `${number} ${(MANY[kind] || ['source', 'sources'])[n === 1 ? 0 : 1]}`,

  unread: (counts) => `Not read: ${counts.map(([kind, n, number]) => `${number} ${(unread(kind)?.[1] || ['file', 'files'])[n === 1 ? 0 : 1]}`).join(', ')}`,
  cannot: (why) => unread(`unread:${why}`)?.[2] || 'Agenity cannot read this file. It knows only its name.',
  left: (left) => Object.keys(LEFT).filter((k) => left[k]).map((k) => LEFT[k](left[k])),
  leftOut: (all) => `Not shown here: ${all.join(', ')}.`,
  scanned: (n) => (n === 1 ? 'One page of it was' : `${n} pages of it were`) + ' read by a scanner. Letters and numbers can be wrong there, so look at the file before you rely on them.',
  notAccepted: (n) => (n === 1 ? 'One change in it is not accepted yet.' : `${n} changes in it are not accepted yet.`) + ' What was added stands here, what was deleted does not.',

  nothing: 'I find nothing about this',
  nothingWhy: 'No text, ticket or commit of this project answers it, so there is no guess either.',
  unknown: (words) => (words.length === 1 ? `“${words[0]}” stands nowhere in this project.` : `${words.map((w) => `“${w}”`).join(', ')} stand nowhere in this project.`),
  near: 'Show what comes near',
  nearIs: 'This does not answer it, but it comes near',
  more: 'Show more',
  failed: 'The library could not answer',
  nothingInRest: 'I find nothing about this in what I could read',
  nothingInRestWhy: 'Not all of the project could be read, so it may still stand somewhere.',
  soon: 'The answer comes in a moment',
  soonStarts: 'Agenity is still starting. Your question is asked again by itself.',
  soonReads: 'Agenity still reads the project. Your question is asked again by itself.',
  asOf: (when) => `From what was read ${when}.`,
  other: 'This answer is new.',
  notAsked: (source, why) => `Not everything was looked through: ${source === 'tickets' ? 'the tickets' : 'the repository'}. ${why}`,

  replaced: 'Does not hold any more.',
  replacedBy: 'Replaced by',
  changedBy: 'Changed by',
  clauseChangedBy: 'This clause was changed by',
  moved: 'What it speaks of has changed since.',
  movedLines: (names) => `Changed since this was written: ${names.join(', ')}`,
  why: 'It is here because of this sentence:',

  newest: 'Decided last',
  together: 'How things belong together',
  togetherHow: 'Tap one to go there. Each line was found in a text and shows its sentence.',
  alone: 'No text speaks of it, and it names nothing else.',
  all: (n) => `Show all ${n}`,
  fewer: 'Show fewer',
  over: (n) => (n === 1 ? 'And 1 more' : `And ${n} more`),
  back: (title) => `Back to ${title}`,
  notHere: 'Is named, but is not here',
  mapFailed: 'The relations could not be shown',
  relations: 'how things belong together',
  sentence: 'Open the sentence',
  alike: 'Speaks of the same',
  alikeHow: 'No text says so. These words stand in both, and hardly anywhere else here.',
  both: (words) => words.join(', '),
  same: (n, of) => (n === of ? 'Every paragraph is the same' : `${n} of ${of} paragraphs are the same`),
  line: (word, quote) => `${word}: “${quote}”`,
  // From the one in the middle to the other one: what the middle one says itself, and what others say about it.
  says: { replaces: 'replaces', 'replaced-by': 'is replaced by', repeals: 'takes back', 'based-on': 'rests on', implements: 'carries out', refers: 'points to', amends: 'amends', names: 'names', defines: 'explains', changes: 'changed', 'shown-in': 'was shown in' },
  isSaid: { replaces: 'is replaced by', 'replaced-by': 'replaces', repeals: 'is taken back by', 'based-on': 'is the ground for', implements: 'is carried out by', refers: 'is mentioned in', amends: 'is amended by', names: 'is named in', defines: 'is explained in', changes: 'was changed by', 'shown-in': 'was kept by' },

  sources: 'Sources',
  from: { repository: 'Repository', tickets: 'Tickets' },
  read: (when) => `Read ${when}`,
  notRead: 'Not read yet',
  empty: 'nothing in it yet',
  noRepository: 'This project has no library yet',
  noRepositoryWhy: 'The library reads the repository and the tickets of a project. This one has no repository at a Git server.',
  starts: 'Agenity is starting',
  startsWhy: 'Its Git server is not there yet. What the project knows stands here in a moment, by itself.',
  startsBefore: 'Its Git server is not there yet. Here stands what was read before. What is new comes by itself.',
  first: 'Agenity reads the repository',
  firstWhy: 'What is found stands here in a moment. A large repository takes a few minutes, once.',
  failedAll: 'The library could not be shown',

  open: (server) => `Open at ${server}`,
  toTicket: 'Open the ticket',
  opened: 'the text',
  openFailed: 'This could not be opened',
  belongs: 'How it belongs together',
  older: 'This is how it stood then. It has changed since.',
  now: 'Show it as it is now',
  cut: 'Only the beginning stands here. All of it is at the Git server.',
  partOf: 'This is the part around the place.',
  whole: 'Show all of it',
  toMessage: 'Go to the message',
  comment: (when) => `Comment, ${when}`,
};
