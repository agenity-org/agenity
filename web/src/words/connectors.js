// Connectors: what the agents can reach outside of Agenity, told apart by kind.
export default {
  title: 'Connectors',
  git: 'Git',
  gitWhy: 'The code and the tickets of a project lie there.',
  models: 'Models and voice',
  modelsWhy: 'What your agents think with, and what listens and speaks.',
  subscriptions: 'Subscriptions',
  subscriptionsOf: (n) => (n === 0 ? 'None is connected' : n === 1 ? '1 is connected' : `${n} are connected`),
  voice: 'Voice',
  voiceWhy: 'What hears you, and what reads to you',
  documents: 'Documents',
  documentsWhy: 'What your agents may read, project by project',
  files: 'Files of a project',
  filesWhy: 'Pages, folders and mail that belong to it',
  tools: 'Tools and keys',
  toolsWhy: 'What a program of your agents needs to reach something.',
  here: 'This installation brings',
};
