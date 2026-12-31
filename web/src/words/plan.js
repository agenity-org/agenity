// The plan of a lead, what stops all agents, and the lines above the page about both.
const money = (n) => '$' + (n || 0).toFixed(2);
const helpers = (n) => `at most ${n} ${n === 1 ? 'helper' : 'helpers'} at the same time`;
const limits = (p) => (p.agents?.length ? helpers(p.together) : 'alone') + (p.usd ? `, and at most ${money(p.usd)} in all` : '');

export default {
  wantsMore: (p) => ` works, and wants more than you have set: ${limits(p)}. Say yes in the conversation, or what should be different.`,
  has: ' has a plan. Say yes in the conversation, or what should be different.',
  begun: ' works by a plan.',
  several: (n) => `${n} leads work by a plan.`,
  read: 'Read the plan',
  readIt: 'Read it',
  readThem: 'Read them',
  plans: 'Their plans',
  limits: (p) => limits(p).replace(/^./, (c) => c.toUpperCase()),
  different: 'If something should be different, say so in the conversation.',
  spent: (most) => ` has used its ${money(most)} and waits.`,
  upTo: 'Up to, in US dollars',
  /** Over a page that is about another project, or about none: one line for all that waits elsewhere. */
  elsewhere: (n, here) => (here ? `${n} agents of other projects need you.` : `${n} agents need you.`),
  needsMoney: ' needs more money.',
  hasPlan: ' has a plan.',
  goThere: 'Show',
  whoNeeds: 'Who needs you',
  goOn: 'Let it go on',

  title: (lead) => `The plan of ${lead}`,
  helps: 'Who helps',
  runs: (a) => [a.runs, a.skills?.length && `with the skills ${a.skills.join(', ')}`].filter(Boolean).join(', '),
  alone: (lead) => `${lead} does it alone.`,
  most: (p) => (p.agents?.length ? `At most ${p.together} ${p.together === 1 ? 'helper' : 'helpers'} at the same time${p.usd ? `, and ${money(p.usd)} in all` : ''}.` : p.usd ? `At most ${money(p.usd)}.` : ''),
  untilYes: (before) => `Until you say yes it works on ${limits(before)}.`,
  used: (usd) => `${money(usd)} are used so far. When the money is used up, all of them stop asking their models.`,
  uncounted: (names) => `${names.join(' and ')} works on your own account there. Agenity cannot count or limit what that costs.`,
  close: 'Close',

  /** `when`: of when what stands on the page is, "at 10:42". */
  silent: (when) => (when ? `Agenity does not answer. This is how it was ${when}, and it goes on by itself.` : 'Agenity does not answer. It goes on by itself.'),
  ended: (maker) => `The ${maker} sign-in has ended.`,
  signIn: 'Sign in again',
};
