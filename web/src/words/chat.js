// What the chat says about the kinds of messages (docs/adr/0031). The rest of the chat still has its texts in itself.
export default {
  kinds: {
    question: 'A question for you', decision: 'Decided for you', look: 'To look at', finished: 'Finished', problem: 'A problem, and they are on it',
    failure: 'A problem', stuck: 'It is stuck',
  },
  goTo: 'Go to it',
  onHome: 'Answer it on Home',
  lookOnHome: 'Look at it on Home',
  notThere: 'This message does not stand here any more.',
  over: 'It needs no answer any more.',
  tookBack: 'You have taken this back.',
  atOnce: 'Agenity, for now',
  later: (who) => `${who} answers here when its step is over.`,
  answers: (question) => `Answers: ${question}`,
  answersNot: 'It does not answer this',
  answersWhich: 'Does it answer a question?',
};
