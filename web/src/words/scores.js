// The scores of a project: the part "How good is it?" of State, the page of each score, and the one line on Home (docs/adr/0047).
import { long, tokens } from './state.js';
const number = new Intl.NumberFormat('en');
const say = (n) => number.format(n);
const many = (n, one) => `${say(n)} ${n === 1 ? one : `${one}s`}`;
const listed = (all) => (all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`);
const percent = (n) => `${say(n)} %`;
const DAY = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short' });
const SHORT = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' });
const DATE = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });

/** How bad what was found is, the worst first. */
const GRADES = [['critical', 'critical'], ['high', 'high'], ['medium', 'medium'], ['low', 'low'], ['unrated', 'without a grade']];
const graded = (by) => listed(GRADES.filter(([grade]) => by?.[grade] > 0).map(([grade, name]) => `${say(by[grade])} ${name}`));
const usual = (is, usually) => `${is}. Usual here: ${usually}`;

/**
 * Each number of which a score is made. name: what it is; is: what was counted; costs: what of it takes something away; behind: the heading of its
 * tickets; unit: of what the rule speaks.
 */
const PARTS = {
  'plan.proof': { name: 'Say when they are proven', is: (p) => `${say(p.n)} of ${many(p.of, 'open ticket')}`, costs: 'tickets that do not say when they are proven', behind: 'Do not say it yet' },
  'plan.size': { name: 'Have a size', is: (p) => `${say(p.n)} of ${many(p.of, 'open ticket')}`, costs: 'tickets without a size', behind: 'Have no size yet' },
  'plan.needs': { name: 'Say what they need', is: (p) => `${say(p.n)} of ${many(p.of, 'open ticket')}`, costs: 'tickets that do not say what they need', behind: 'Do not say it yet' },
  'plan.age': { name: 'Are not old', is: (p, r) => `${say(p.n)} of ${many(p.of, 'open ticket')} came in the last ${r.old} days`, costs: 'old tickets', behind: 'Are older' },
  'plan.dates': { name: 'Dates that held', is: (p) => `${say(p.n)} of the last ${many(p.of, 'foretold date')}`, costs: 'foretold dates that did not hold' },
  'quality.coverage': { name: 'Run by a test', is: (p) => `${say(p.n)} of ${many(p.of, 'line')}`, costs: 'lines that no test runs' },
  'quality.complex': { name: 'Too tangled', is: (p) => `${say(p.n)} of ${many(p.of, 'function')}`, costs: 'functions that are too tangled' },
  'quality.doubled': { name: 'Stand there twice', is: (p) => `${say(p.n)} of ${many(p.of, 'line')}`, costs: 'lines that stand there twice' },
  'quality.lint': { name: 'Break the rules of the project', is: (p) => `${many(p.n, 'place')} in ${many(p.of, 'line')}`, costs: 'places that break the rules of the project' },
  'security.known': { name: 'Known weak spots in libraries', is: (p) => `${p.n ? graded(p.by) || say(p.n) : 'None'}, in ${p.of === 1 ? '1 library' : `${say(p.of)} libraries`}`, costs: 'known weak spots in libraries', holds: 'a critical weak spot in a library', behind: 'Tickets for it' },
  'security.secrets': { name: 'Secrets in the code', is: (p) => `${p.n ? say(p.n) : 'None'}${p.by?.history ? `, and ${say(p.by.history)} in older versions only` : ''}`, costs: 'secrets in the code', holds: 'a secret in the code' },
  'security.code': { name: 'Unsafe code', is: (p) => `${p.n ? graded(p.by) || say(p.n) : 'None'}, in ${many(p.of, 'file')}`, costs: 'unsafe code', holds: 'a critical piece of unsafe code' },
  'pace.points': { name: 'Proven each day', is: (p, r, unit) => usual(many(p.n, unit), say(p.of)), costs: 'how much is proven each day', behind: 'Proven in the last days' },
  'pace.time': { name: 'Time for a ticket', is: (p) => usual(long(p.n * 1000), long(p.of * 1000)), costs: 'the time that a ticket takes', behind: 'Proven in the last days, the slowest first' },
  'tokens.point': { name: 'Tokens for what is proven', is: (p, r, unit) => usual(`${tokens(p.n)} for each ${unit}`, tokens(p.of)), costs: 'the tokens for what is proven', behind: 'Proven in the last days, the dearest first' },
  'tokens.lost': { name: 'Went into dropped tickets', is: (p) => `${tokens(p.n)} of ${tokens(p.of)} tokens`, costs: 'tickets that were dropped', behind: 'Dropped' },
  'tokens.again': { name: 'Only read again', is: (p) => `${tokens(p.n)} of ${tokens(p.of)} tokens, and these cost a tenth or less`, costs: 'too little that is only read again' },
  'proof.first': { name: 'Right at the first try', is: (p) => `${say(p.n)} of ${many(p.of, 'proven ticket')}`, costs: 'work that was not right at the first try', behind: 'Came back' },
  'proof.back': { name: 'Came back after the proof', is: (p) => `${say(p.n)} of ${many(p.of, 'ticket')}`, costs: 'work that came back after its proof', behind: 'Came back' },
  'proof.walks': { name: 'Worked when somebody tried it', is: (p) => `${say(p.n)} of ${p.of === 1 ? '1 time' : `${say(p.of)} times`}`, costs: 'work that failed when somebody tried it', behind: 'Failed at least once' },
  'once.again': { name: 'Done again', is: (p) => `${tokens(p.n)} of ${tokens(p.of)} tokens`, costs: 'work that was done again', behind: 'Done again, the dearest first' },
  'once.red': { name: 'After a red check, or when it came back', is: (p) => `${tokens(p.n)} of ${tokens(p.of)} tokens`, costs: 'work that went on after a red check or came back' },
  'once.repairs': { name: 'For repairs of our own work', is: (p) => `${tokens(p.n)} of ${tokens(p.of)} tokens`, costs: 'repairs of our own work' },
  'once.read': { name: 'Files read again', is: (p) => `${say(p.n)} of ${many(p.of, 'file')} that an agent read whole. Nobody knows their tokens`, costs: 'files that were read again' },
  'once.tickets': { name: 'Finished tickets behind it', is: (p) => `${say(p.n)}. Of fewer than ${say(p.of)} it has no colour`, costs: 'too few finished tickets' },
};
const FEW = { 'plan.dates': 'foretold date', 'proof.walks': 'try' };
const tries = (n, one) => (one === 'try' ? (n === 1 ? '1 try' : `${say(n)} tries`) : many(n, one));

/** Why there is no number, by the word of internal/ledger (scores.go and measure.go). */
const WHY = {
  none_open: () => 'No ticket is open.',
  all_done: () => 'Nothing is left to do.',
  unsaid: () => 'No ticket says yet what it needs.',
  few: (p) => { const one = FEW[p.part] ?? 'proven ticket'; return `It takes ${tries(p.need, one)}. So far: ${say(p.have ?? 0)}.`; },
  young: (p) => `It takes ${many(p.need, 'day')} of work. So far: ${say(p.have ?? 0)}.`,
  no_usual: () => 'Too little was proven before to say what is usual here.',
  idle: (p) => (p.part === 'plan.dates' ? 'Nothing was proven for a while, so there is no date now.' : 'Nothing was proven in the last days.'),
  too_far: () => 'The end is too far away for a date.',
  no_tokens: () => 'No agent has told how many tokens it used.',
  no_cache: () => 'No agent has told what was only read again.',
  not_yet: () => 'No check has measured it yet.',
  nothing_here: () => 'The project has nothing of this kind.',
  no_tests: () => 'The project has no tests that a program can run.',
  no_linter: () => 'The project has no program that knows its rules.',
  no_coverage: () => 'The tests do not say which lines they ran.',
  no_report: () => 'The tests ran in a way in which nobody could count.',
  not_run: () => 'No check of the main branch has come to this yet.',
  no_program: () => 'The program that measures it could not be fetched.',
  no_tool: () => 'Nobody is chosen to look for it. That is set under Connectors.',
  no_data: () => 'The list of known weak spots was never fetched.',
  old_data: () => 'The list of known weak spots is too old.',
  took_too_long: () => 'It took too long and was ended.',
  too_little_space: () => 'There was too little memory or disk for it.',
  broke: () => 'The program that measures it broke off.',
  unread: () => 'Not measured: no agent here has told which files it reads.',
};
// In the course the days have only the word.
const SHORT_WHY = { few: 'Too few yet.', young: 'Too early.', no_usual: 'Nothing to compare with.', idle: 'Nothing was proven.', not_yet: 'Not measured yet.' };

const PER_CENT = (rule, what = '') => {
  const up = rule.full > rule.zero, end = (n, more) => (n === 0 ? 'none' : n === 100 && !what ? percent(n) : `${percent(n)}${what} or ${more ? 'more' : 'less'}`);
  return `${end(rule.full, up)} is 100, ${end(rule.zero, !up)} is 0`;
};

export default {
  title: 'How good is it?',
  lede: 'Each score goes from 0 to 100. Fixed rules make them from what happened here, and there is no number over all of them.',
  then: (day) => `As it was when ${DAY.format(day)} ended.`,
  early: 'No day was over by then, so there is no score of it.',
  tooOld: (weeks) => `The scores go back ${weeks} weeks, and this moment is older.`,
  none: 'There is no score yet.',
  noSuch: 'There is no score of this name. Home has all of them, under Quality.',

  axis: { plan: 'Plan', code: 'Code', security: 'Security', pace: 'Pace', tokens: 'Tokens', proof: 'Proof', once: 'In one go' },
  list: 'The scores. Each one leads to what it is made of',
  /** The picture, for who does not see it: it says nothing that the list does not. */
  noScore: 'no score',
  /** Beside a number that is made of too little for a colour. */
  few: (tickets) => `of ${many(tickets, 'ticket')}`,
  weeks: 'The last weeks',
  score: (n) => `${n} of 100`,
  row: (name, n, says, few = null) => `${name}: ${n === null ? 'no score' : `${n} of 100`}${few === null ? '' : `, ${many(few, 'ticket')} finished`}.${says ? ` ${says.replace(/\.$/, '')}.` : ''}`,
  ofAll: 'of 100',

  /** What stands at a score: what takes the most away. */
  low: (part) => `Loses most through ${PARTS[part]?.costs ?? 'something else'}`,
  full: 'Nothing takes anything away',
  held: (part, hold) => `Not over ${hold} because of ${PARTS[part]?.holds ?? 'something critical'}`,
  why: (p, short = false) => (short && SHORT_WHY[p.why]) || (WHY[p.why] ?? (() => 'Nobody has measured it.'))(p),

  table: 'The numbers as a table',
  day: 'Day', now: 'Now', dayIs: (at) => DAY.format(at), date: (at) => SHORT.format(at),

  // The page of one score
  of: (project) => `${project}: how good is it?`,
  /** The rule in one sentence, and what the score does not say. */
  rule: {
    plan: 'Plan counts how complete the open tickets are, how old they are, and how many of the foretold dates held.',
    code: 'Code counts how much of it the tests run, and what is too tangled, stands there twice or breaks the rules of the project.',
    security: 'Security begins at 100, and each weak spot, secret and piece of unsafe code takes something away.',
    pace: 'Pace compares the last days with what is usual in this project. As fast as usual is 75, a third faster is 100, standing still is 0.',
    tokens: 'Tokens compares what a proven piece of work costs with what is usual in this project, and counts what was wasted.',
    proof: 'Proof counts how often work was right at the first try, came back later, and worked when somebody tried it.',
    once: 'In one go says how many of 100 tokens did not go into work that was done before: not after a red check, not when it came back, and not for a repair of our own work. It looks at the last days, and at all of them when nothing was used in these.',
  },
  not: {
    plan: 'It says whether the plan is complete and keeps its word. It does not say whether the plan is wise.',
    code: 'It does not say whether the program does the right thing. That is Proof.',
    security: 'It knows what programs can find. 100 does not mean that nobody can break in.',
    pace: 'It compares the project only with itself, and says nothing of a person or an agent.',
    tokens: 'It compares the project only with itself, and says nothing of a person or an agent.',
    proof: 'It counts from the first day on, so it moves slowly.',
    once: 'Looking at work is not doing it again. It says nothing of a person or an agent.',
  },
  hold: (n) => `One that is critical, or any secret, holds it at ${n} or below.`,
  gap: 'No score',
  gapWhy: (name, why, enough) => `${name}: ${why} ${!enough ? '' : enough === 100 ? 'All parts have to be measured before there is a score.' : `Parts with a weight of ${enough} in 100 have to be measured before there is a score.`}`.trim(),
  wasWeek: (n, days) => `${days === 7 ? 'A week' : many(days, 'day')} before: ${n === null ? 'no score' : n}.`,

  course: 'How it went',
  courseLabel: (name, from, to) => `${name} on each day from ${DAY.format(from)} to ${DAY.format(to)}, from 0 to 100. The arrow keys go from one day to the next.`,
  oneDay: 'The way of this score begins when the first day is over.',
  changed: (c) => `${SHORT.format(c.at)}: ${c.all ? 'new rules for the scores' : `${listed(c.parts.map((p) => `“${PARTS[p]?.name ?? p}”`))} ${c.parts.length === 1 ? 'is' : 'are'} counted in another way`}. What was before stays as it was.`,

  made: 'What it is made of',
  part: (id) => PARTS[id]?.name ?? id,
  is: (p, rule, unit) => PARTS[p.part]?.is(p, rule, unit) ?? `${say(p.n)} of ${say(p.of)}`,
  weight: (n) => (n ? `Weight ${n} of 100` : 'It explains the number and does not count itself'),
  /** From where to where the number of a part goes. */
  scale: (r) => {
    if (r.each) return `Takes away ${listed([...GRADES.filter(([grade]) => r.each[grade]).map(([grade, name]) => `${r.each[grade]} for each ${name === 'without a grade' ? 'one without a grade' : `${name} one`}`), ...(r.each.found ? [`${r.each.found} for each`] : [])])}.`;
    if (r.per === 1000) return `None is 100, ${say(r.zero)} in 1,000 lines or more is 0.`;
    const says = PER_CENT(r, /^pace|tokens\.point/.test(r.part) ? ' of the usual' : '');
    return `${says[0].toUpperCase()}${says.slice(1)}.`;
  },
  counted: (tool, at) => `Counted ${DATE.format(at)}${tool ? ` with ${tool}` : ''}.`,
  data: (day) => `The list of weak spots is of ${DAY.format(new Date(`${day}T00:00`))}.`,
  behind: (part) => PARTS[part]?.behind ?? 'Behind it',
  works: 'in work',
  ticket: (n) => `Ticket ${n}`,
  all: (n) => `Show all ${say(n)}`,
  andMore: (n) => `And ${say(n)} more.`,
  onlyNow: 'Which tickets are behind a number is said only for now.',
  noFiles: 'In which files it is, the checks of the project say, not this page.',
  // What is not safe, on the page of Security
  found: 'What was found',
  looked: (at) => `In the main branch, the worst first. Programs looked last on ${DATE.format(at)}.`,
  foundNone: (gaps) => (gaps ? 'Nothing was found where a program has looked.' : 'Nothing was found.'),
  foundNot: 'What was found cannot be shown now',
  grade: (level) => { const name = GRADES.find(([grade]) => grade === level)?.[1] ?? level; return name[0].toUpperCase() + name.slice(1); },
  aside: (day) => `set aside until ${DAY.format(new Date(`${day}T00:00`))}`,
  rules: (n) => `Made by version ${n} of the rules. The rules are the same for each project, and nobody can change a score by hand.`,

  // The line on Home
  fell: (f, name) => `${name} fell from ${f.from} to ${f.to} ${f.days === 1 ? 'since yesterday' : `in ${many(f.days, 'day')}`}, because of ${PARTS[f.part]?.costs ?? 'several things'}.`,
  /** What is being done about it. `p` is the part of now that pulled the score down. */
  done: (p) => {
    const at = (all) => listed(all.slice(0, 3).map((n) => `#${n}`).concat(all.length > 3 ? [`${say(all.length - 3)} more`] : []));
    if (p?.doing.length) return `In work for it: ${at(p.doing)}.`;
    if (/^(plan|security|pace)/.test(p?.part) && p.many) return p.part === 'pace.points' ? 'Nothing is in work now.' : `Nobody works yet on ${p.many === 1 ? `#${p.tickets[0]}` : many(p.many, 'ticket')} behind it.`;
    if (/^(security|quality)/.test(p?.part)) return 'There is no ticket for it yet.';
    return '';
  },
  see: 'See why',
};
