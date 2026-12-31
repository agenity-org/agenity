// Who does what in a project, in a sentence: a phone is too narrow for the table with its letters.
import { head } from './screens';

const and = (all: string[]) => (all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`);
const many = (all: string[]) => all.length > 1 || all[0] === 'you';

/** called says what an agent is called. parts are the letters of each one: R does it, A has the last word, C is asked before, I is told afterwards. */
export function does(parts: Record<string, string>, called: (name: string) => string) {
  const [r, a, c, i] = ['R', 'A', 'C', 'I'].map((letter) => Object.keys(parts).filter((n) => parts[n].includes(letter)).map((n) => (n === 'person' ? 'you' : called(n) === head.lead ? `the ${head.lead}` : called(n))));
  const both = r.length === 1 && a.length === 1 && r[0] === a[0];
  const says = [
    both ? `${r[0]} ${many(r) ? 'do it and have' : 'does it and has'} the last word` : r.length ? `${and(r)} ${many(r) ? 'do' : 'does'} it` : '',
    !both && a.length ? `${and(a)} ${many(a) ? 'have' : 'has'} the last word` : '',
    c.length ? `asked before: ${and(c)}` : '', i.length ? `told afterwards: ${and(i)}` : '',
  ].filter(Boolean).join(', ');
  return says ? says[0].toUpperCase() + says.slice(1) + '.' : '';
}
