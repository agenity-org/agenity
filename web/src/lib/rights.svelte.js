// Who is in which project, and what the person may do there (docs/adr/0062). The daemon says it with the list of the projects and
// decides about every call itself. The page asks here only to offer nothing that would be refused.
import { live } from './live.svelte.js';

const of = (project) => live.rights?.[project];

/** Whether they may do that there: 'work.order', 'project.comment', 'people.change'. Where one person uses Agenity nobody is told apart, and a project
 *  that the list does not have yet has just begun. */
export const mayIn = (project, what) => of(project)?.can.includes(what) ?? true;
/** The people of a project: { name, may, you }. None where one person uses Agenity. */
export const inIt = (project) => of(project)?.people ?? [];
/** They are not in this project, and only look into it for an hour. */
export const looksIn = (project) => !!of(project) && !of(project).may && !inIt(project).some((one) => one.you);
