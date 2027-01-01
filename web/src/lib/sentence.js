// What becomes of a sentence under New work (docs/adr/0083). Plain rules over its words, on the page and at once: no model, no waiting. They are wrong at
// times, so the page says what it takes it for, and one tap makes something else of it.

export const WEEK = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];
const DAY = '(?:mon|tues|wednes|thurs|fri|satur|sun)days?', COUNTS = { one: 1, two: 2, three: 3, four: 4, six: 6, eight: 8, twelve: 12 }, HOURS = [12, 8, 6, 4, 3, 2, 1];
const ON = `${DAY}(?:(?:\\s*,\\s*|\\s*,?\\s+(?:and|to|until|through)\\s+)${DAY})*`; // "Monday, Tuesday and Friday", "Monday to Thursday"
const HOUR = '\\s+(?:at|around|from)\\s+(?:noon|midnight|\\d{1,2}(?:[:.]\\d{2})?\\s*(?:am|pm|o.clock)?)', AT = `(?:${HOUR})?`;
// The words of a time that comes back, with the hour behind them. A date, "by Friday", is none.
const COMES = new RegExp([
  `\\b(?:every|each)\\s+(?:${ON}|(?:(?:\\d+|${Object.keys(COUNTS).join('|')})\\s+)?hours?|day|night|morning|afternoon|evening|week(?:day|end)?|working\\s+day|work\\s?day)\\b${AT}`,
  `\\bon\\s+(?:weekdays|weekends|working\\s+days|(?:mon|tues|wednes|thurs|fri|satur|sun)days)\\b${AT}`,
  `^(?:daily|nightly|weekly|hourly)\\b${AT}[,:]?`, `\\b(?:daily|nightly|weekly|hourly)\\b(?:${HOUR}|(?=[.!]?$))`, // "the daily menu" is no routine
].join('|'), 'i');
const PLEASE = /^(?:(?:please|hey|hi|hello|ok|agenity)[\s,]+|(?:can|could|would|will) you\s+|(?:i|we)(?:\s+want|\s+need|\s+would like|['’]d like)\s+(?:you\s+)?(?:to\s+)?)+/i;
const PROJECT = /\bnew (?:project|repository|repo)\b/i;
const BUILDS = /\b(?:an?|my own|our own|new)\s+(?:[\w-]+\s+){0,3}(?:app|application|website|web\s?site|web\s?shop|shop|store|game|bot|tool|extension|platform|portal|blog)\b/i;
const QUESTION = /^(?:who|what|which|why|how)\b/i;
const SMALL = /^(?:(?:compare|translate|summari[sz]e|sum up|add up|explain|find|look up|search|list|name|count|calculate|convert|proofread|rewrite|shorten|suggest|recommend|tell me|show me|give me)\b|(?:write|draft)\s+(?:me\s+|us\s+)?(?:an?|the)\s+(?:[\w-]+\s+){0,2}(?:letter|mail|e-?mail|message|note|poem|text|summary|list|table)\b)/i;

/** 'task', 'project', 'routine', or '' where the words do not say it. `chosen`: the page is about one project, and what one says there is for it, unless it is a question. */
export function becomes(text, chosen = false) {
  const said = text.trim(), order = said.replace(PLEASE, ''), builds = BUILDS.test(order);
  if (!said) return '';
  if (PROJECT.test(order)) return 'project';
  if (COMES.test(order) && !builds) return 'routine';
  if (QUESTION.test(order) || (order === said && said.endsWith('?'))) return 'task';
  if (chosen) return '';
  return builds ? 'project' : SMALL.test(order) ? 'task' : '';
}

/** When it comes back, as the form of a routine has it: { at, every, days }, every working day at 08:00 where the words say nothing. */
export function timesIn(text) {
  const words = (COMES.exec(text.trim().replace(PLEASE, ''))?.[0] ?? '').toLowerCase(), hours = /(?:(\d+|[a-z]+)\s+)?hours?\b/.exec(words), says = (re) => re.test(words);
  const count = hours ? COUNTS[hours[1]] ?? (Number(hours[1]) || 1) : says(/hourly/) ? 1 : 0;
  return { at: clockIn(words) || clockIn(text.toLowerCase()) || (says(/night/) ? '02:00' : says(/afternoon/) ? '14:00' : says(/evening/) ? '18:00' : '08:00'), every: count && HOURS.find((h) => h <= count), days: daysIn(words, count) };
}
function daysIn(words, hours) {
  const named = [...words.matchAll(new RegExp(DAY, 'g'))].map(([day]) => day.slice(0, 3)).filter((day) => WEEK.includes(day));
  const through = named.length === 2 && /day\s+(?:to|until|through)\s/.test(words) ? WEEK.indexOf(named[0]) : -1;
  if (through >= 0) { const until = WEEK.indexOf(named[1]); return WEEK.filter((_, i) => (through <= until ? i >= through && i <= until : i >= through || i <= until)); }
  if (named.length) return WEEK.filter((day) => named.includes(day));
  if (/weekend/.test(words)) return WEEK.slice(5);
  if (!words || /weekday|work/.test(words)) return WEEK.slice(0, 5);
  return !hours && /week/.test(words) ? ['mon'] : [...WEEK];
}
function clockIn(words) {
  if (/\bnoon\b/.test(words)) return '12:00';
  if (/\bmidnight\b/.test(words)) return '00:00';
  const is = /\b(?:at|around|from)\s+(\d{1,2})(?:[:.](\d{2}))?\s*(am|pm)?\b/.exec(words) ?? /\b(\d{1,2})(?::(\d{2}))?\s*(am|pm)\b/.exec(words) ?? /\b(\d{1,2}):(\d{2})\b/.exec(words);
  const hour = is && (is[3] ? (Number(is[1]) % 12) + (is[3] === 'pm' ? 12 : 0) : Number(is[1])), minute = is?.[2] ?? '00';
  return is && hour < 24 && minute < 60 ? `${String(hour).padStart(2, '0')}:${minute}` : '';
}

/** A name for a routine: what it does, without when. */
export function nameIn(text) {
  const does = text.replace(PLEASE, '').replace(COMES, ' ').replace(/\s+/g, ' ').replace(/\s+([.,!?])/g, '$1').replace(/^[\s,.:]+|[\s,.:!?]+$/g, '') || text.trim();
  return begins(upTo(does, 48));
}

const BUG = /\b(?:bugs?|broken|breaks|crash(?:es|ed)?|fails?|failed|errors?|wrong|fix|repair|(?:does|do|is|are)(?:\s+not|n['’]t)\s+(?:work|working|open|load|show))\b/i;
const WRITES = /^(?:write|draft|translate|proofread|rewrite|shorten)\b(?!.*\b(?:script|tests?|code|function|program)\b)/i, LOOKS = /^(?:find out|research|look into|investigate|compare|explore)\b/i, TESTS = /^(?:test|try out)\b/i;
/** The ticket that a wish in a project becomes: { title, text, kind }. The title is its beginning, and all of it stands in the text where that is more. */
export function ticketOf(text) {
  const said = text.trim(), order = said.replace(PLEASE, ''), line = said.split('\n')[0].trim(), first = /^.{12,}?[.!?](?=\s)/.exec(line)?.[0] ?? line;
  const title = upTo(first, 100).replace(/[.:]$/, '');
  return { title, text: title === said.replace(/[.:]$/, '') ? '' : said, kind: BUG.test(order) ? 'bug' : TESTS.test(order) ? 'test' : LOOKS.test(order) ? 'research' : WRITES.test(order) ? 'text' : 'story' };
}
const begins = (words) => words.slice(0, 1).toUpperCase() + words.slice(1);
/** As much of it as fits, in whole words. */
function upTo(words, most) {
  if (words.length <= most) return words;
  const cut = words.slice(0, most), end = cut.lastIndexOf(' ');
  return `${cut.slice(0, end > most / 2 ? end : most).replace(/[\s,;:.]+$/, '')}…`;
}
