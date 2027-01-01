// Records: who did what, and when (docs/adr/0069). What somebody did comes from the daemon as "has started ada".
const you = (does) => does.replace(/^has /, 'have ').replace(/^goes /, 'go ').replace(/^trusts /, 'trust ');
export default {
  title: 'Records',
  why: 'Who did what, and when: people and agents in one log.',
  whys: { storage: 'What is kept of all the work, where it lies, and how long.' },
  tabs: { audit: 'Audit', storage: 'Storage' },
  find: 'Find in what was done',
  who: 'Who',
  everybody: 'Everybody',
  people: 'All people',
  you: 'You',
  me: 'Me',
  agents: 'All agents',
  somebody: 'Somebody',
  itself: 'Agenity',
  what: 'What',
  everything: 'Everything',
  kinds: { work: 'Work on tickets', agents: 'Agents', answers: 'Answers and decisions', people: 'People and access', automations: 'Automations', settings: 'Settings', raw: 'Raw records', outside: 'Calls from outside' },
  since: 'Since',
  sinces: { day: 'Today', week: '7 days', month: '30 days', all: 'All that is kept' },
  the: 'the records',
  failed: 'The records cannot be read now',
  none: 'Nothing is written down yet',
  noneWhy: 'What people and agents do stands here from now on.',
  noneFound: 'Nothing fits what you look for',
  line: (name, does, isYou) => (/^\p{Lu}/u.test(does) ? does : `${name} ${isYou ? you(does) : does}`), // one that begins with a capital is a whole sentence
  more: 'Show earlier ones',
  out: 'Export',
  outFailed: 'The table could not be made',

  // Where it lies
  lies: {
    the: 'how much is kept',
    not: 'How much is kept cannot be read now',
    notYours: 'Only somebody who sees all projects sees this',
    notYoursWhy: 'It is counted over all of them.',
    steps: { title: 'Steps of the agents', where: 'What each agent did, called and made. It lies in the database of Agenity.', stays: 'It stays when the agent is gone.', of: (n, said) => (n === 1 ? '1 agent' : `${said} agents`) },
    raw: { title: 'Raw records', where: 'What the programs themselves wrote down. It lies where each agent runs.', stays: 'It stays as long as the program keeps it.', of: (n, said) => (n === 1 ? '1 agent' : `${said} agents`) },
    acts: { title: 'Who did what', where: 'What people have done. It lies in the database. What happened to a ticket stands with the ticket.', stays: 'It stays, and nobody can change it.', of: (n) => (n === 1 ? 'entry' : 'entries') },
  },
};
