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
  slow: 'This takes longer than usual. Agenity has not answered yet, and this page goes on asking.',
};
