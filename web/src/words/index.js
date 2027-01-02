// Every text of the page, in this one folder: a file for each view, and nothing that is written out in a component.
// A sentence with a number or a name in it is a function, because another language puts them somewhere else.
// Another language is another folder with the same names, and `lang` and `dir` go to the page with it.
import accounts from './accounts.js';
import agent from './agent.js';
import agents from './agents.js';
import aloud from './aloud.js';
import artifacts from './artifacts.js';
import begin from './begin.js';
import board from './board.js';
import bring from './bring.js';
import changes from './changes.js';
import chat from './chat.js';
import checks from './checks.js';
import clusters from './clusters.js';
import connectors from './connectors.js';
import documents from './documents.js';
import filter from './filter.js';
import frame from './frame.js';
import home from './home.js';
import inbox from './inbox.js';
import library from './library.js';
import loose from './loose.js';
import me from './me.js';
import mine from './mine.js';
import more from './more.js';
import once from './once.js';
import others from './others.js';
import parts from './parts.js';
import people from './people.js';
import places from './places.js';
import plan from './plan.js';
import records from './records.js';
import room from './room.js';
import rules from './rules.js';
import scores from './scores.js';
import settings from './settings.js';
import setup from './setup.js';
import signin from './signin.js';
import sources from './sources.js';
import sprint from './sprint.js';
import state from './state.js';
import steps from './steps.js';
import team from './team.js';
import there from './there.js';
import users from './users.js';
import visitors from './visitors.js';
import voice from './voice.js';
import waits from './waits.js';
import works from './works.js';
import { lang } from './lang.js';

export { dir, lang } from './lang.js';
export const w = { accounts, agent, agents, aloud, artifacts, begin, board, bring, changes, chat, checks, clusters, connectors, documents, filter, frame, home, inbox, library, loose, me, mine, more, once, others, parts, people, places, plan, records, room, rules, scores, settings, setup, signin, sources, sprint, state, steps, team, there, users, visitors, voice, waits, works };

const number = new Intl.NumberFormat(lang);
export const say = (n) => number.format(n);
