// The one filter above every page (docs/adr/0074).
export default {
  name: 'Filter',
  every: 'All projects',
  /** What one can choose here, by the names of the kinds: "Filter by project, kind, program". */
  by: (kinds) => `Filter by ${kinds.join(', ').toLowerCase()}`,
  more: 'Filter by more',
  out: (name) => `Take ${name} out of the filter`,
  find: 'Find what to filter by',
  findIn: (kind) => `Find in ${kind.toLowerCase()}`,
  none: 'Nothing here has this name',
  lastUsed: 'Last used',
  filterBy: 'Filter by',
  order: 'In which order',
  clear: 'Clear the filter',
  back: 'Back to the filter',
  agent: 'Agent', everyAgent: 'Every agent',
  word: 'Word in it',
  says: (text) => `“${text}”`,
  inIt: (text) => `“${text}” in it`,
};
