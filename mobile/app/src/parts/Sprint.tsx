// Sprint: the sprint that runs, what the last ones brought, and the columns of the board (docs/adr/0035, 0067). Where there is none, the
// columns stand alone and hold every ticket. As the page's (web/src/components/board/SprintTab.svelte), and nothing is moved here.
import { useRouter } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { Pressable, View } from 'react-native';
import { openOf, waitsForMe } from '../../../../web/src/lib/backlog.js';
import { unitOf } from '../../../../web/src/lib/course.js';
import { ended, unpackSprints } from '../../../../web/src/lib/sprints.js';
import { whoHas } from '../../../../web/src/lib/whoHas.js';
import b from '../../../../web/src/words/board.js';
import state from '../../../../web/src/words/state.js';
import w from '../../../../web/src/words/sprint.js';
import { useCourse } from '../course';
import { useAsked, type Kind } from '../filter';
import { useCalled } from '../store';
import type { Some, Table, Ticket } from '../table';
import { SIZE, SPACE, styles } from '../theme';
import t from '../words/home.js';
import { w as own } from '../words';
import { Bar } from './Bar';
import { Bars } from './Bars';
import { Button } from './Button';
import { Card } from './Card';
import { KindSign } from './KindSign';
import { Lanes, type Lane } from './Lanes';
import { Panel } from './Panel';
import { B, Text } from './Text';
import { useOpens } from './TicketRow';

/** A sprint as web/src/lib/sprints.js unpacks it. */
export type Sprint = { from: number; until: number; hours: number; promise: number; kept: number; proven: number; goal: number; change: number; reviewed?: boolean; promised: number[]; added: number[]; back: number[]; added_points: number; back_points: number; held: string; held_for: number; over?: boolean };
type Sprints = { off: boolean; hours: number; fits: number; all: Sprint[] };
export const over = ended as unknown as (sprints: Sprints | null | undefined) => Sprint[];
const unpack = unpackSprints as unknown as (s: unknown) => Sprints;
const COLUMNS = ['wishes', 'ready', 'work', 'built', 'proven', 'parked'], FEW = 6, MORE = 20;
const useStyles = styles((c) => ({
  in: { gap: SPACE[2] }, goal: { minHeight: SIZE.tap, paddingVertical: SPACE[2], flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', columnGap: SPACE[1] }, link: { textDecorationLine: 'underline' }, lanes: { marginTop: SPACE[4] }, line: { flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap', gap: SPACE[2] }, mine: { color: c.red },
}));

/** The columns have only what the sprint has, or every ticket. */
export const columnsOf = (table: Table): Kind[] => (table.sprint_columns ? [{ id: 'columns', label: b.itsTickets, usual: 'sprint', options: Object.entries(b.inSprint).map(([id, label]) => ({ id, label: label as string })) }] : []);

export function Sprint({ team, table, every, onevery }: { team: string; table: Table; every: boolean; onevery(): void }) {
  const s = useStyles(), router = useRouter(), called = useCalled(), opens = useOpens(team), known = useCourse(team), course = known?.course, is = course?.sprints as Sprints | null | undefined, unit = course ? (unitOf(course) as string) : 'point';
  const one = table.sprint ? unpack({ all: [table.sprint] }).all[0] : null, past = over(is), [many, showAll] = useState(false), title = (n: number) => table.cards.find((c) => c.number === n)?.title || (course?.byNumber.get(n)?.title as string | undefined) || b.ticket(n);
  const inSprint = useAsked('board').columns !== 'every' && !!table.sprint_columns, cards = inSprint ? table.cards.filter((c) => c.sprint) : table.cards, sums = new Map((inSprint ? table.sprint_columns! : table.columns).map((c) => [c.id, c]));
  const between = one ? [w.cameIn(one, unit), w.cameBack(one, unit)].filter(Boolean).join(' ') : '';
  const lanes: Lane[] = COLUMNS.map((id) => {
    const its = cards.filter((c) => c.column === id).sort((x, y) => Number(waitsForMe(y)) - Number(waitsForMe(x)) || (id === 'proven' ? y.updated.localeCompare(x.updated) : 0)), sum: Some = sums.get(id) ?? { id, tickets: 0, points: 0 };
    return {
      id, title: b.column(id) as string, says: b.sum(sum.points, sum.unsized ?? 0) as string, heard: `${b.column(id)}, ${b.sums(sum.points, sum.tickets, sum.unsized)}`, work: id === 'work', some: its.length > 0,
      inside: <Cards cards={its} called={called} opens={opens} more={id === 'proven' && !!table.left_out && !inSprint ? <><Text of="small" soft>{b.older(table.left_out!)}</Text><Button busy={every} onPress={onevery}>{b.showAll}</Button></> : undefined} />,
    };
  }).filter((lane) => lane.id !== 'parked' || lane.some);
  return (
    <View testID="sprint">
      {one || is ? (
        <Panel title={(one ? b.when_('now', one.until) : w.now) as string} testID="sprint-now">
          <View style={s.in}>
            {one?.promise ? <Bar label={w.promised} part={one.kept / one.promise} says={own.parts.of(b.say(one.kept), w.promises(one.promise, unit))} /> : <Text>{one ? w.first(one, unit) : is!.off ? w.off : w.none(openOf(table.backlog))}</Text>}
            {one?.goal ? <Pressable role="button" style={s.goal} onPress={() => opens(one.goal)}><Text of="strong">{`${w.goal}:`}</Text><Text style={s.link}>{title(one.goal)}</Text></Pressable> : null}
            {between ? <Text>{between}</Text> : null}
            {one ? <Text of="small" soft>{w.nothingWaits}</Text> : null}
            {is?.fits && is.fits !== is.hours ? <Text of="small" soft>{w.fits(is.fits)}</Text> : null}
          </View>
        </Panel>
      ) : null}
      {past.length ? (
        <Panel title={w.past} testID="sprints-past">
          <Bars slim label={w.past} bars={(many ? past : past.slice(0, FEW)).map((p) => ({ id: p.from, name: w.span(p, Date.now()), value: p.proven, says: w.brought(p, unit), more: w.result(p, unit), onPress: () => router.push({ pathname: '/sprint', params: { team, from: p.from } }) }))} />
          {!many && past.length > FEW ? <Button onPress={() => showAll(true)}>{w.more(past.length)}</Button> : null}
        </Panel>
      ) : null}
      <View style={s.lanes}><Lanes key={inSprint ? 'sprint' : 'every'} lanes={lanes} /></View>
    </View>
  );
}

/** The cards of one column: a few, and more when somebody asks for them. */
function Cards({ cards, called, opens, more }: { cards: Ticket[]; called(name: string): string; opens(n: number): void; more?: ReactNode }) {
  const s = useStyles(), [n, show] = useState(FEW), kinds = own.parts.kinds as Record<string, string>;
  return (
    <>
      {cards.length ? cards.slice(0, n).map((c) => {
        const mine = waitsForMe(c) as boolean, who = mine ? '' : (whoHas(c, called, t.called) as string);
        return (
          <Card key={c.number} title={c.title || b.ticket(c.number)} needs={mine} testID="ticket" onPress={() => opens(c.number)}>
            <View style={s.line}><KindSign kind={c.kind} /><Text of="small" soft>{[`${kinds[c.kind] ?? ''} #${c.number}`.trim(), c.own ? state.own : c.guessed ? b.noSize : b.points(c.points)].join(' · ')}</Text></View>
            {mine ? <Text of="small" style={s.mine}>{b.waitsForYou}</Text> : who ? <Text of="small" soft>{who}</Text> : null}
          </Card>
        );
      }) : <Text of="small" soft>{b.empty}</Text>}
      {cards.length > n ? <Button onPress={() => show(n + MORE)}>{b.moreOf(Math.min(MORE, cards.length - n), cards.length)}</Button> : null}
      {more}
    </>
  );
}
