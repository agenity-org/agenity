// Every text of the page, in this one folder: a file for each view, and nothing that is written out in a component.
// A sentence with a number or a name in it is a function, because another language puts them somewhere else.
// Another language is another folder with the same names, and `lang` and `dir` go to the page with it.
import board from './board.js';
import chat from './chat.js';
import checks from './checks.js';
import clusters from './clusters.js';
import frame from './frame.js';
import home from './home.js';
import library from './library.js';
import parts from './parts.js';
import people from './people.js';
import state from './state.js';

export const lang = 'en';
export const dir = 'ltr';
export const w = { board, chat, checks, clusters, frame, home, library, parts, people, state };

const number = new Intl.NumberFormat(lang);
export const say = (n) => number.format(n);
