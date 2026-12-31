// Every text of the page, in this one folder: a file for each view, and nothing that is written out in a component.
// A sentence with a number or a name in it is a function, because another language puts them somewhere else.
// Another language is another folder with the same names, and `lang` and `dir` go to the page with it.
import begin from './begin.js';
import board from './board.js';
import chat from './chat.js';
import checks from './checks.js';
import frame from './frame.js';
import home from './home.js';
import library from './library.js';
import others from './others.js';
import parts from './parts.js';
import people from './people.js';
import plan from './plan.js';
import settings from './settings.js';
import state from './state.js';

export const lang = 'en';
export const dir = 'ltr';
export const w = { begin, board, chat, checks, frame, home, library, others, parts, people, plan, settings, state };

const number = new Intl.NumberFormat(lang);
export const say = (n) => number.format(n);
