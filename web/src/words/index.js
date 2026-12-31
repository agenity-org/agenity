// Every text of the page, in this one folder: a file for each view, and nothing that is written out in a component.
// A sentence with a number or a name in it is a function, because another language puts them somewhere else.
// Another language is another folder with the same names, and `lang` and `dir` go to the page with it.
import agent from './agent.js';
import aloud from './aloud.js';
import begin from './begin.js';
import board from './board.js';
import changes from './changes.js';
import chat from './chat.js';
import checks from './checks.js';
import clusters from './clusters.js';
import frame from './frame.js';
import home from './home.js';
import { lang } from './lang.js';
import library from './library.js';
import mine from './mine.js';
import more from './more.js';
import others from './others.js';
import parts from './parts.js';
import people from './people.js';
import plan from './plan.js';
import roles from './roles.js';
import room from './room.js';
import scores from './scores.js';
import settings from './settings.js';
import setup from './setup.js';
import sprint from './sprint.js';
import state from './state.js';
import visitors from './visitors.js';
import voice from './voice.js';
import waits from './waits.js';
import works from './works.js';

export { dir, lang } from './lang.js';
export const w = { agent, aloud, begin, board, changes, chat, checks, clusters, frame, home, library, mine, more, others, parts, people, plan, roles, room, scores, settings, setup, sprint, state, visitors, voice, waits, works };

const number = new Intl.NumberFormat(lang);
export const say = (n) => number.format(n);
