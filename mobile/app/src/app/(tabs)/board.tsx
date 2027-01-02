// Board: the tickets of one project, as the page has them (web/src/components/board/BoardPage.svelte): the backlog in its order, the sprint
// with the columns, the steps of what is on its way, and what has no points yet. Nothing is moved here (docs/adr/0038). Of a moment that
// is over, and from an Agenity that does not give its board to a phone, the columns come out of the course (parts/OldBoard.tsx).
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useMemo, useState } from 'react';
import { RefreshControl, ScrollView, View } from 'react-native';
import { openOf } from '../../../../../web/src/lib/backlog.js';
import b from '../../../../../web/src/words/board.js';
import frame from '../../../../../web/src/words/frame.js';
import { AsOf } from '../../parts/AsOf';
import { askedOf, Backlog, kindsOf } from '../../parts/Backlog';
import { Empty } from '../../parts/Empty';
import { Estimate, unsized } from '../../parts/Estimate';
import { OldBoard } from '../../parts/OldBoard';
import { Pipeline } from '../../parts/Pipeline';
import { Place } from '../../parts/Place';
import { columnsOf, Sprint } from '../../parts/Sprint';
import { Tabs } from '../../parts/Tabs';
import { Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { useCourse } from '../../course';
import { useAsked, type Kind } from '../../filter';
import { useMoment } from '../../moment';
import { useProject } from '../../project';
import { useApp } from '../../store';
import { useTable, type Table } from '../../table';
import { SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';

const useStyles = styles((c) => ({ in: { flex: 1 }, all: { paddingBottom: SPACE[5] }, none: { margin: SIZE.side }, says: { marginHorizontal: SIZE.side, marginBottom: SPACE[3] } }));
const TABS = ['backlog', 'sprint', 'pipeline', 'estimate'] as const, NONE: Kind[] = [];
type Tab = (typeof TABS)[number];
const sumOf = (table: Table) => table.sprint_columns?.reduce((n, c) => n + c.tickets, 0);

export default function Board() {
  const s = useStyles(), router = useRouter(), { team } = useProject(), past = !!useMoment(), asks = useAsked('board'), course = useCourse(team)?.course, gone = useApp((a) => a.line.state === 'away' || a.line.state === 'out');
  const { part } = useLocalSearchParams<{ part?: Tab }>(), [older, askOlder] = useState(false), [pulls, pull] = useState(false);
  const asked = part && TABS.includes(part) ? part : 'backlog', every = asked === 'backlog' ? ['done', 'all'].includes(askedOf(asks).show) : older;
  const got = useTable(past ? '' : team, every), table = got.is, bare = !!table?.repo && !table.cards.length && !table.left_out && !table.epics.length;
  const tabs = bare ? TABS.filter((id) => ['backlog', 'pipeline'].includes(id)) : TABS, tab = tabs.includes(asked) ? asked : 'backlog';
  const old = past || got.status === 404 || (!table && gone && !!course);
  const kinds = useMemo(() => (!table?.repo || old || bare ? NONE : tab === 'backlog' ? kindsOf(table) : tab === 'sprint' ? columnsOf(table) : NONE), [table, old, bare, tab]);
  if (old || !team) return <Place title={w.tabs.board} place="board" one still field>{team ? <OldBoard team={team} /> : null}</Place>;
  const counts: Partial<Record<Tab, number>> = table?.repo && !bare ? { backlog: openOf(table.backlog), sprint: sumOf(table), estimate: unsized(table).length } : {};
  const inside = !table ? <View style={s.none}>{got.trouble || gone ? <Trouble title={b.failed} why={got.trouble} onagain={got.again} /> : <Waiting what={b.theBoard} rows={5} />}</View>
    : !table.repo ? <View style={s.none}>{table.error ? <Trouble title={b.failed} why={table.error} onagain={got.again} /> : <Empty title={frame.noBoard}>{frame.noBoardWhy}</Empty>}</View>
    : bare && tab === 'backlog' ? <View style={s.none}><Empty title={b.noTickets}>{b.noTicketsWhy}</Empty></View>
    : tab === 'backlog' ? <Backlog key={team} team={team} table={table} /> : tab === 'sprint' ? <Sprint key={team} team={team} table={table} every={older} onevery={() => askOlder(true)} /> : tab === 'pipeline' ? <Pipeline team={team} table={table} /> : <Estimate key={team} team={team} table={table} />;
  return (
    <Place title={w.tabs.board} place="board" kinds={kinds} one still field tabs={table?.repo ? <Tabs<Tab> label={frame.board} options={tabs.map((id) => ({ id, label: b.tabs[id], count: counts[id] }))} value={tab} onchange={(id) => router.setParams({ part: id })} /> : undefined}>
      <ScrollView style={s.in} contentInsetAdjustmentBehavior="never" contentContainerStyle={s.all} refreshControl={<RefreshControl refreshing={pulls} tintColor={s.c.ink} onRefresh={async () => { pull(true); await got.again(); pull(false); }} />}>
        {table && got.trouble ? gone ? <AsOf at={got.at} /> : <Text of="small" soft role="status" style={s.says}>{b.notFresh(new Date(got.at))}</Text> : null}
        {table?.repo && table.error ? <Text of="small" soft role="status" style={s.says}>{b.noServer(table.server ?? '', table.as_of ? new Date(table.as_of) : undefined, table.error)}</Text> : null}
        {inside}
      </ScrollView>
    </Place>
  );
}
