// Backlog: every ticket of a project in the order in which they come (docs/adr/0067): in this sprint, in the next one, after that,
// without points, done; or the same tickets by their epic, or by kind. What of them stands here is chosen in the filter at the top.
// As the page's (web/src/components/board), and nothing is moved here (docs/adr/0038).
import { useDeferredValue, useMemo, useState } from 'react';
import { Linking, Pressable, View } from 'react-native';
import { partOf, SHOWN, WHEN } from '../../../../web/src/lib/backlog.js';
import words from '../../../../web/src/words/parts.js';
import w from '../../../../web/src/words/board.js';
import { sift, useAsked, type Kind } from '../filter';
import { chosen, under, wayOf, type Epic, type Table, type Ticket } from '../table';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { Button } from './Button';
import { Empty } from './Empty';
import { Icon } from './Icon';
import { KindSign } from './KindSign';
import { Part } from './Part';
import { Text } from './Text';
import { TicketRow } from './TicketRow';
import { WholeBar } from './WholeBar';

type Asks = Record<string, string>;
const called = words.kinds as Record<string, string>, KINDS = Object.keys(called).filter((k) => k !== 'epic'), SHOW = w.show as Record<string, string>, ORDERS = w.orders as Record<string, string>;
export const FEW = 12, MORE = 50;

/** What is chosen of it. What somebody has chosen in another project, or an older app, is no choice here. */
export const askedOf = (asks: Asks) => ({
  by: ORDERS[asks.by] ? asks.by : 'order', show: (SHOWN as string[]).includes(asks.show) ? asks.show : 'open', kind: KINDS.includes(asks.kind) ? asks.kind : '',
  q: asks.q ?? '', epic: asks.in ?? '', label: asks.label ?? '', who: asks.who ?? '',
});
const counted = (names: string[]) => [...names.reduce((all, name) => all.set(name, (all.get(name) ?? 0) + 1), new Map<string, number>())].sort(([a], [b]) => a.localeCompare(b)).map(([id, count]) => ({ id, label: id, count }));
/** What one can filter it by. */
export function kindsOf(table: Table): Kind[] {
  const labels = counted(table.cards.flatMap((c) => (c.labels ?? []).map((l) => l.name))), people = counted(table.cards.flatMap((c) => c.assignees ?? []));
  return [
    { id: 'show', label: w.shows, usual: 'open', options: (SHOWN as string[]).map((id) => ({ id, label: SHOW[id] })) },
    { id: 'kind', label: w.kind, every: w.everyKind, options: KINDS.filter((k) => table.backlog.kinds[k]).map((k) => ({ id: k, label: called[k], count: table.backlog.kinds[k].open })) },
    ...(table.epics.length ? [{ id: 'in', label: w.epicOf, every: w.everyEpic, ofProject: true, options: [...table.epics.map((e) => ({ id: String(e.number), label: e.name })), { id: '0', label: w.noEpic }] }] : []),
    ...(labels.length ? [{ id: 'label', label: w.label, every: w.everyLabel, ofProject: true, options: labels }] : []),
    ...(people.length ? [{ id: 'who', label: w.assigned, every: w.anybody, ofProject: true, options: people }] : []),
    { id: 'by', label: w.order, order: true, usual: 'order', options: Object.entries(ORDERS).map(([id, label]) => ({ id, label })) },
    { id: 'q', label: w.search(table.backlog.tickets), word: true },
  ];
}

const useStyles = styles((c) => ({
  whole: { marginHorizontal: SIZE.side, marginTop: SPACE[2] }, epics: { marginTop: SPACE[4], marginHorizontal: SIZE.side, gap: SPACE[2] }, epic: { borderRadius: ROUND.round, borderWidth: 1, borderColor: c.line, overflow: 'hidden' },
  head: { minHeight: SIZE.tap, padding: SPACE[3], gap: SPACE[2] }, pressed: { backgroundColor: c.tint }, line: { flexDirection: 'row', alignItems: 'flex-start', gap: SPACE[2] }, name: { flex: 1, minWidth: 0 }, in: { paddingHorizontal: SPACE[3], paddingBottom: SPACE[3], gap: SPACE[2] },
  turned: { transform: [{ rotate: '180deg' }] }, none: { margin: SIZE.side, marginTop: SPACE[5] },
}));
type Head = { id: string | number; title: string; cards: Ticket[]; says: string; kind?: string; epic?: Epic };
const opened = (url = '') => (/^https?:\/\//.test(url) ? () => { Linking.openURL(url).catch(() => {}); } : undefined);

export function Backlog({ team, table }: { team: string; table: Table }) {
  const s = useStyles(), asks = useAsked('board'), is = useMemo(() => askedOf(asks), [asks]), { by, show } = is, whole = table.backlog, sprint = !!table.sprint;
  const sifted = !!(is.q || is.kind || is.epic || is.label || is.who), asIs = !sifted && ['open', 'all'].includes(show); // then a part is whole, and its numbers are the daemon's
  const names = useMemo(() => new Map(table.epics.map((e) => [e.number, e.name])), [table]), epicOf = (n?: number) => names.get(n ?? 0) ?? '';
  const { fits, parts } = useMemo(() => {
    const fits = chosen(table.cards, is, epicOf), heads = under(fits, by), of = (id: string | number) => heads.get(id) ?? [], until = table.sprint?.until ?? table.next;
    let parts: Head[];
    if (by === 'order') parts = (WHEN as string[]).filter((id) => heads.has(id)).map((id) => { const p = partOf(whole, id) as { tickets: number; points: number }; return { id, title: (w.when_(id, until) as string), cards: of(id), says: asIs ? w.many(p.tickets, id === 'unsized' ? 0 : p.points) : w.found(of(id).length) }; });
    else if (by === 'kind') parts = KINDS.filter((k) => heads.has(k)).map((k) => ({ id: k, kind: k, title: called[k], cards: of(k), says: asIs ? w.openOf(whole.kinds[k].open, whole.kinds[k].all) : w.found(of(k).length) }));
    else {
      const epics = table.epics.filter((e) => heads.has(e.number) || (!sifted && ((show === 'open' && !e.done && !e.closed) || show === 'all')));
      parts = [...epics, ...(heads.has(0) ? [{ number: 0, name: w.noEpic, ...table.no_epic }] : [])].map((e) => ({ id: e.number, epic: e, title: e.name, cards: of(e.number), says: asIs ? '' : w.found(of(e.number).length) }));
    }
    return { fits, parts };
  }, [table, is]);
  const [epic, open] = useState<number | null>(null), first = epic ?? parts[0]?.id; // one epic at a time, at first the one that comes next
  const below = useDeferredValue(parts, parts.slice(0, 2)), shown = by === 'epic' ? parts : below; // what fills a screen stands first
  const elsewhere = fits.length || show === 'all' ? 0 : chosen(table.cards, { ...is, show: 'all' }, epicOf).length;
  const comes = (c: Ticket) => ((sprint ? w.comes : w.comesAlone) as Record<string, string>)[c.when] ?? '', all = <Button onPress={() => sift('board', { show: 'all' })}>{w.lookAll}</Button>;
  return (
    <View testID="backlog">
      <View style={s.whole}><WholeBar whole={whole} sprint={sprint} /></View>
      {by === 'epic' && parts.length ? (
        <View style={s.epics}>{parts.map(({ id, epic: e, cards, says }) => {
          const on = first === id, way = wayOf(e!), leads = opened(e!.url);
          return (
            <View key={id} style={s.epic} role="region" aria-label={e!.name} testID="epic">
              <Pressable role="button" aria-expanded={on} onPress={() => open(on ? -1 : e!.number)} style={({ pressed }) => [s.head, pressed && s.pressed]}>
                <View style={s.line}>
                  {id ? <KindSign kind="epic" /> : null}
                  <View style={s.name}><Text of="strong">{e!.name}</Text><Text of="small" soft>{[w.tickets(e!.tickets), e!.closed ? w.isClosed : '', says, w.doneOf(way.done, way.all, way.unit)].filter(Boolean).join(', ')}</Text></View>
                  <View style={on && s.turned}><Icon name="down" size={20} color={s.c.ink} /></View>
                </View>
                <WholeBar whole={e!} small />
              </Pressable>
              {on ? <View style={s.in}>
                {e!.text ? <Text of="small">{e!.text}</Text> : null}{leads && id ? <Button onPress={leads}>{w.atServer(table.server)}</Button> : null}
                {cards.length ? <List key={JSON.stringify(is)} team={team} cards={cards} comes={comes} /> : <Text of="small" soft>{e!.tickets ? w.noneOpenEpic : w.empty}</Text>}
              </View> : null}
            </View>
          );
        })}</View>
      ) : by !== 'epic' ? shown.map((p) => <Part key={p.id} title={p.title} count={p.says} lead={p.kind ? <KindSign kind={p.kind} /> : undefined} testID="backlog-part"><List key={JSON.stringify(is)} team={team} cards={p.cards} comes={by === 'order' ? undefined : comes} /></Part>) : null}
      {!fits.length && !(by === 'epic' && parts.length) ? <View style={s.none}>{
        show === 'open' && asIs ? <Empty title={w.noneOpen} action={all}>{w.noneOpenWhy}</Empty> : elsewhere ? <Empty title={w.noneFits} action={all}>{w.fitsElsewhere(elsewhere)}</Empty> : <Empty title={w.noneFits}>{w.noneFitsWhy}</Empty>
      }</View> : null}
    </View>
  );
}

/** A few rows, and more of them when somebody asks for them. */
export function List({ team, cards, comes, few = FEW }: { team: string; cards: Ticket[]; comes?(c: Ticket): string; few?: number }) {
  const [n, more] = useState(few);
  return (
    <>
      <View role="list">{cards.slice(0, n).map((c) => <View key={c.number} role="listitem"><TicketRow team={team} card={c} comes={comes?.(c)} /></View>)}</View>
      {cards.length > n ? <Button onPress={() => more(n + MORE)}>{w.moreOf(Math.min(MORE, cards.length - n), cards.length)}</Button> : null}
    </>
  );
}
