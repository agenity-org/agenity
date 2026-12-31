// The team room: what the agents of a team write each other, and what a person writes among them.
const list = (names) => new Intl.ListFormat('en').format(names);

export default {
  team: 'Project',
  you: 'You',
  with: (names) => `Here are ${list(names)}`,
  more: (n) => `+${n}`,
  to: (names) => `to ${list(names)}`,
  only: 'Only what names',
  showAll: 'Show all messages',
  noneNames: (number) => `Nothing here names #${number}.`,
  empty: 'Nobody has written here yet.',
  whole: 'Show all of it',
  less: 'Show less',
  works: (names) => `${list(names)} ${names.length > 1 ? 'are' : 'is'} working…`,
  kind: { failure: 'Something failed', stuck: 'Stands still', question: 'A question', accomplishment: 'Done' },

  // What became of a message
  nobody: 'reached nobody: no agent was there to get it',
  notTo: (names) => `not delivered to ${names.join(', ')}`,
  failed: (names) => `failed at ${names.join(', ')}`,
  delivered: (names) => `delivered to ${names.join(', ')}`,

  // Writing
  label: 'Message to the team',
  write: (name) => (name ? `Write to ${name}, or @name for somebody else` : 'Write to the team. @name for one agent, @everyone for all'),
  names: 'Whom do you mean?',
  goesTo: (names) => `→ ${names.map((n) => `@${n}`).join(', ')}`,
  noSuch: (name) => `No agent has the name @${name}.`,
  noAgent: 'No agent is in this team yet, so nobody answers.',
  stopped: (names) => `${names.join(', ')} ${names.length > 1 ? 'are stopped. Start them' : 'is stopped. Start it'}, then write again.`,
  notSent: 'This was not sent. Try again.',
  noLine: 'No connection to Agenity. What stands here may be old.',
};
