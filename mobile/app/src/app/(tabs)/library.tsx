// Library: what agents made for a person, the files of the project, what was learned, and where all of it comes from, as the page has it
// (web/src/components/library/LibraryPage.svelte, docs/adr/0068). Whose it is stands in the filter: mine, of a project, of the organization.
// Here one reads. The part and whose it is are in the address.
import { useLocalSearchParams, useNavigation } from 'expo-router';
import { useEffect, useMemo, useState } from 'react';
import t from '../../../../../web/src/words/artifacts.js';
import library from '../../../../../web/src/words/library.js';
import { about } from '../../../../../web/src/lib/library.js';
import { LEVELS, list, partsOf, programName, usual, type Level, type List, type Part } from '../../artifacts';
import { Artifacts } from '../../parts/Artifacts';
import { Files } from '../../parts/Files';
import { Lessons } from '../../parts/Lessons';
import { Mine } from '../../parts/Mine';
import { Place } from '../../parts/Place';
import { Sources } from '../../parts/Sources';
import { Tabs } from '../../parts/Tabs';
import { sift, useAsked, type Kind } from '../../filter';
import { useLibrary, type Shelf } from '../../library';
import { useProject } from '../../project';
import { useReads } from '../../reads';
import { w } from '../../words';

const MANY = 24, FILES = 30, FILES_MOST = 200; // so many artifacts at a time, so many files at first, and no more than this
const EVERY = Object.keys(LEVELS) as Level[], NONE = { q: '', kind: '', program: '' };

export default function Library() {
  const nav = useNavigation<{ setParams(to: object): void }>(), { part: asked = 'artifacts', whose } = useLocalSearchParams<{ part?: Part; whose?: Level }>(), { team, project } = useProject();
  const [older, isOlder] = useState(false), levels = older ? EVERY.filter((l) => l !== 'organization') : EVERY, level = whose && levels.includes(whose) ? whose : usual(asked);
  const has = (l: Level) => partsOf(l).filter((p) => !(older && p === 'artifacts')), parts = has(level), part = parts.includes(asked) ? asked : parts[0], one = level === 'project' && part !== 'artifacts', place = `library ${part}`, asks = useAsked(place);
  const looks = { q: asks.q, kind: asks.kind, program: asks.program }, made = { level: LEVELS[level], team: level === 'organization' ? '' : project, ...looks, limit: MANY };
  // An Agenity that has no artifacts for a phone begins with the files. It is asked on, so that they are there as soon as it has them.
  const got = useReads<List>(part === 'artifacts' || older ? list(made) : '');
  useEffect(() => { if (got.status === 404) isOlder(true); else if (got.is) isOlder(false); }, [got.status, got.is]);
  const known = useLibrary(one ? team : ''), names = part === 'files' && one && team ? about(team, 'files', { q: asks.q, kind: asks.kind }) : '';
  const [far, goFar] = useState({ of: '', limit: FILES }), limit = far.of === names ? far.limit : FILES, at = (n: number) => names && `${names}${names.includes('?') ? '&' : '?'}limit=${n}`;
  const shelf = useReads<Shelf>(at(limit), 10_000, limit > FILES ? at(limit / 2) : '');

  const shows = (l: Level, p: Part) => nav.setParams({ part: p, whose: l === usual(p) ? undefined : l });
  const kinds = useMemo<Kind[]>(() => {
    const files = part === 'files', is = files ? shelf.is : got.is, every = is?.kinds ?? [], word: Kind = { id: 'q', label: files ? t.filesFind : t.find, word: true };
    const programs = got.is?.programs ?? [], any = !!is?.total || !!asks.q || !!asks.kind || !!asks.program;
    return [
      { id: 'of', label: t.levels, usual: 'project', value: level, options: levels.map((l) => ({ id: l, label: t.level[l] })), onchange: (l) => { const all = has(l as Level); shows(l as Level, all.includes(part) ? part : all[0]); }, first: true },
      ...(part === 'artifacts' || files ? [
        ...(every.length > 1 || asks.kind ? [{ id: 'kind', label: t.kindLabel, every: t.everyKind, options: every.map((k) => ({ id: k, label: !files ? t.kind(k) : k === 'unread' ? t.unread : library.kind(k) })) }] : []),
        ...(!files && (programs.length > 1 || asks.program) ? [{ id: 'program', label: t.programLabel, every: t.everyProgram, options: programs.map((p) => ({ id: p.id, label: programName(p) })) }] : []),
        ...(any ? [word] : []),
      ] : []),
    ];
  }, [part, level, older, got.is, shelf.is, asks]);
  const some = !!(asks.q || asks.kind || asks.program), all = () => sift(place, NONE), total = part === 'artifacts' ? got.is?.total : part === 'files' ? shelf.is?.total : 0;
  return (
    <Place title={w.tabs.library} says={total ? (part === 'files' ? library.counted('text', total, total.toLocaleString()) : t.list(total)) : undefined} place={place} kinds={kinds} one={one} past={w.places.libraryNow} field
      tabs={parts.length > 1 ? <Tabs<Part> label={t.title} options={parts.map((id) => ({ id, label: t.tabs[id] }))} value={part} onchange={(p) => shows(level, p)} /> : undefined}>
      {part === 'artifacts' ? <Artifacts got={got} asked={made} level={level} shown={project} some={some} onall={all} />
        : level === 'mine' ? <Mine />
        : !team ? null
        : part === 'memory' ? <Lessons key={team} team={team} known={known} />
        : part === 'sources' ? <Sources key={team} team={team} known={known} />
        : <Files key={team} team={team} known={known} shelf={shelf} some={some} onall={all} onmore={limit < FILES_MOST ? () => goFar({ of: names, limit: limit * 2 }) : undefined} />}
    </Place>
  );
}
