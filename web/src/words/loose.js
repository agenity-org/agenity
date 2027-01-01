// What belongs to no project, sorted, with one yes for each of them (docs/adr/0083).
const some = (n, one = 'thing', more = 'things') => (n === 1 ? `1 ${one}` : `${n} ${more}`);

export default {
  sort: 'Sort what has no project',
  looking: 'what has no project',
  failed: 'What has no project could not be shown',
  none: 'All of it is sorted',
  noneWhy: 'What an agent makes for you in no project comes here by itself.',
  list: 'What has no project',
  of: (all) => `of ${all}`,
  /** What the things of one row have in common, and what Agenity took that from. `project` and `person` are names. */
  title: {
    name: ({ project }) => `About ${project}`,
    tickets: ({ project }) => `Like the tickets of ${project}`,
    gone: ({ person }) => `Left behind by ${person}`,
    old: () => 'Not changed for a long time',
    together: ({ word }) => `All about ${word}`,
    waits: () => 'You were asked where it stays',
    rest: () => 'Nothing says where it belongs',
  },
  why: {
    name: 'The name of the project stands in it.',
    tickets: 'It has the words of one of its tickets.',
    gone: 'You see how many there are, and not what they are.',
    old: 'A search still finds what you put away.',
    together: 'The word stands in each of them, and in no project.',
    waits: 'It stays with you until you say.',
    rest: 'It stays with you.',
  },
  yes: {
    name: (project) => `To ${project}`,
    tickets: (project) => `To ${project}`,
    gone: () => 'Take over',
    old: () => 'Put away',
    together: () => 'New project',
  },
  other: 'Somewhere else',
  where: 'Say where to',
  /** The whole name of a button, for who hears the page. */
  about: (does, title, n) => `${does}: ${title}, ${some(n)}`,
  more: (n) => `And ${n} more`,

  // Where they go
  whereTo: (n) => (n === 1 ? 'Where does it belong?' : `Where do these ${n} belong?`),
  toProject: 'Everybody in the project sees it, and its agents read it.',
  toPerson: 'From then on it is theirs alone.',
  toMe: 'Take over',
  toMeWhy: 'From then on it is yours.',
  newProject: 'A new project',
  newProjectWhy: 'You say what shall come of it, and these go along.',
  away: 'Put away',
  awayWhy: 'It is not deleted. A search finds it.',

  // What was said
  sorted: 'Sorted',
  said: ({ n, project, person, away }) => (away ? `${some(n)} put away` : project ? `${some(n)} to ${project}` : person ? `${some(n)} to ${person}` : `${some(n)} taken over`),
  back: 'Take back',
  isBack: (n) => `${n === 1 ? 'It is' : `${n} are`} back where ${n === 1 ? 'it was' : 'they were'}.`,
  someBack: (n, all) => `${n} of ${all} ${n === 1 ? 'is' : 'are'} back. Somebody has changed the others since.`,

  // Agents in no project
  agents: 'Agents with nothing to do',
  agentsWhy: 'In no project, and quiet for more than an hour.',
  stop: 'Stop them',
  stopOne: 'Stop it',
  stopped: (n) => `${some(n, 'agent', 'agents')} without a project ${n === 1 ? 'is' : 'are'} stopped`,
  again: 'Start again',

  // New work with them
  begins: (word, titles, n) => `Go on with what is there about ${word}: ${titles.join(', ')}${n ? ` and ${n} more` : ''}.`,
  along: (n) => `${some(n)} without a project ${n === 1 ? 'goes' : 'go'} along.`,
  leave: 'Leave them out',
  notAlong: (why) => `The project has begun, and what should go along did not: ${why}`,
};
