// What the page Library says (docs/adr/0036).
const KINDS = { decision: 'Decision', lesson: 'Lesson', rule: 'Rule for agents', text: 'Document', code: 'Code', commit: 'Commit', ticket: 'Ticket', change: 'Pull request' };
// Two forms each: one, and more than one.
const MANY = { decision: ['decision', 'decisions'], lesson: ['lesson', 'lessons'], rule: ['rule for agents', 'rules for agents'], text: ['document', 'documents'], code: ['file of code', 'files of code'], commit: ['commit', 'commits'], ticket: ['ticket', 'tickets'], change: ['pull request', 'pull requests'] };

export default {
  title: 'Library',
  ask: 'Ask the library',
  placeholder: 'Why did we do it this way?',
  answer: 'Answer',
  looking: 'what the project knows',
  kind: (kind) => KINDS[kind] || 'Source',
  counted: (kind, n, number) => `${number} ${(MANY[kind] || ['source', 'sources'])[n === 1 ? 0 : 1]}`,

  nothing: 'I find nothing about this',
  nothingWhy: 'No text, ticket or commit of this project answers it, so there is no guess either.',
  unknown: (words) => (words.length === 1 ? `“${words[0]}” stands nowhere in this project.` : `${words.map((w) => `“${w}”`).join(', ')} stand nowhere in this project.`),
  near: 'Show what comes near',
  nearIs: 'This does not answer it, but it comes near',
  more: 'Show more',
  failed: 'The library could not answer',
  notAsked: (source, why) => `Not looked in: ${source === 'tickets' ? 'the tickets' : 'the repository'}. ${why}`,

  replaced: 'Does not hold any more.',
  replacedBy: 'Replaced by',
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
  line: (word, quote) => `${word}: “${quote}”`,
  // From the one in the middle to the other one: what the middle one says itself, and what others say about it.
  says: { replaces: 'replaces', 'replaced-by': 'is replaced by', repeals: 'takes back', 'based-on': 'rests on', implements: 'carries out', refers: 'names', changes: 'changed' },
  isSaid: { replaces: 'is replaced by', 'replaced-by': 'replaces', repeals: 'is taken back by', 'based-on': 'is the ground for', implements: 'is carried out by', refers: 'is named in', changes: 'was changed by' },

  sources: 'Sources',
  from: { repository: 'Repository', tickets: 'Tickets' },
  read: (when) => `Read ${when}`,
  notRead: 'Not read yet',
  failedToRead: (why) => `The last try failed. ${why}`,
  empty: 'nothing in it yet',
  noRepository: 'This project has no library yet',
  noRepositoryWhy: 'The library reads the repository and the tickets of a project. This one has no repository at a Git server.',
  first: 'Agenity reads the repository',
  firstWhy: 'What is found stands here in a moment. A large repository takes a few minutes, once.',
  failedAll: 'The library could not be shown',

  open: (server) => `Open at ${server}`,
  opened: 'the text',
  openFailed: 'This could not be opened',
  belongs: 'How it belongs together',
  older: 'This is how it stood then. It has changed since.',
  now: 'Show it as it is now',
  cut: 'Only the beginning stands here. All of it is at the Git server.',
  partOf: 'These are the lines around the place.',
  whole: 'Show all of it',
  comment: (when) => `Comment, ${when}`,
};
