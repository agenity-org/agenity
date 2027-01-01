// What the parts of src/parts say themselves.
export default {
  close: 'Close',
  cancel: 'Cancel',
  send: 'Send',
  offers: 'What you could say',
  stop: 'Stop',
  tryAgain: 'Try again',
  trying: 'Trying …',
  /** For who listens: the badge itself shows only the number. */
  forYou: (n) => (n === 1 ? '1 thing waits for you' : `${n} things wait for you`),
  /** The strip of what waits, and where all of it is. */
  waitForYou: (n) => (n === 1 ? '1 waits for you' : `${n} wait for you`),
  allInInbox: 'All in the Inbox',
  /** A number of progress never stands without its whole: `unit` says the whole, "44 points". */
  of: (n, unitOfAll) => `${n} of ${unitOfAll}`,
  ofUnknown: (unitOfN) => `${unitOfN}, and nobody knows of how many`,
  /** What a ticket is, and what a message is. */
  kinds: { story: 'Story', bug: 'Bug', test: 'Test', text: 'Text', research: 'Research', epic: 'Epic' },
  messages: { question: 'Question', approval: 'Approval', task: 'Task', reply: 'Answer', answer: 'Answer', look: 'To look at', news: 'News' },
  loading: (what) => `Looking up ${what} …`,
  comes: 'Not here yet. It comes by itself.',
  asOf: (when) => `This is how it was ${when}.`,
  newComes: 'What is new comes in a moment.',
  slow: 'This takes longer than usual. Agenity has not answered yet, and this page goes on asking.',
};
