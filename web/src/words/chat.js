// What the chat says, and about the kinds of messages in it (docs/adr/0031).
import { long } from './state.js';

export default {
  // The list
  yours: 'Your conversations',
  writing: 'writing …',
  working: 'working on it …',
  cannot: 'cannot answer now',
  aboutAll: 'Speak with me about all your projects',
  noMessages: 'No messages yet',
  you: 'You',
  fresh: (n) => `${n} new`,
  today: 'Today',
  yesterday: 'Yesterday',

  // One conversation
  with: (who, lead) => `Your conversation with ${lead ? `the Tech Lead of ${lead}` : who}`,
  above: 'Above all your projects',
  seeWork: 'See its work',
  messages: 'Messages',
  hello: 'What shall we do?',
  helloWhy: 'I know how far your projects are. What is for a lead, I pass on, and I tell you the answer.',
  hellos: [{ name: 'How far are my projects?' }, { name: 'Start a new project', says: 'Start a new project: ' }, { name: 'I want to speak with a lead myself' }],
  empty: (who) => `Say what you need. ${who} answers here.`,
  theLead: 'Your Tech Lead',
  to: (who) => `Message to ${who}`,
  write: 'Say what you want', // to whom stands in the head: a long name would be cut off here
  // Sentences to tap above the box. Each goes out as it stands.
  offers: { ticket: 'Make it a ticket', how: 'How is it going?', next: 'What comes next?', fresh: 'What is new since yesterday?' },
  newer: 'New message',
  works: 'Working on it',
  kept: 'Your message is kept and waits.', // the agent rests; why stands under it
  writes: 'Agenity writes',
  helpers: (n) => (n > 1 ? `${n} helpers are working on it.` : 'A helper is working on it.'),
  seeWhat: 'See what it does',
  readAloud: 'Read answers aloud',
  stopReading: 'Stop reading',
  stopReadingKey: 'Stop reading (Esc)',

  // What became of a message
  notSent: (why) => `Not sent. ${why}`,
  again: 'Send it again',
  send: 'Send it',
  drop: 'Delete',
  waitsForLine: 'It waits for the line',
  soonAsItRuns: 'It gets this message as soon as it runs again.',
  missed: 'It did not get this message.',

  // Above the box
  starts: 'Agenity is starting. You can write already.',
  off: (why) => `Agenity cannot answer now: ${why}`,
  startAgain: 'Start it again',
  stopped: (who) => `${who} is stopped and gets no messages.`,
  start: 'Start it',
  starting: 'Starting it …',
  speaksWith: (who) => `You are speaking with ${who}.`,
  speakHere: 'Speak here instead',
  notSentTo: (who) => `What you said to ${who} was not sent.`,
  notTaken: (who, why) => (who ? `What you wrote to ${who} was not sent. ${why}` : `Your answer was not sent. ${why}`),
  look: 'Look at it',

  // An answer that came when more had been written since
  late: (who, ms) => `${who}, ${ms < 60_000 ? 'a moment' : long(ms)} later`,
  answeredAbove: (who, question) => `${who} has answered “${question}”`,

  kinds: {
    question: 'A question for you', decision: 'Decided for you', look: 'To look at', finished: 'Finished', problem: 'A problem, and they are on it',
    failure: 'A problem', stuck: 'It is stuck',
  },
  goTo: 'Go to it',
  onHome: 'Answer it in the Inbox',
  lookOnHome: 'Look at it in the Inbox',
  notThere: 'This message does not stand here any more.',
  over: 'It needs no answer any more.',
  tookBack: 'You have taken this back.',
  atOnce: 'Agenity, for now',
  later: (who) => `${who} answers here when its step is over.`,
  answers: (question) => `Answers: ${question}`,
  answersNot: 'It does not answer this',
  answersWhich: 'Does it answer a question?',
};
