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
  loading: (what) => `Looking up ${what} …`,
  comes: 'Not here yet. It comes by itself.',
  asOf: (when) => `This is how it was ${when}.`,
  newComes: 'What is new comes in a moment.',
  slow: 'This takes longer than usual. Agenity has not answered yet, and this page goes on asking.',
};
