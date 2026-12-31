// Board: the tickets of the project in their columns, now or at the moment that the app shows. It comes out of the same course
// as the numbers (web/src/lib/course.js), so both say the same. Nothing is moved here (docs/adr/0038).
import { useFocusEffect, useRouter } from 'expo-router';
import { useCallback, useDeferredValue, useMemo, useRef, type ComponentRef } from 'react';
import { FlatList, ScrollView, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { momentAt, sinceWhen, ticketsAt } from '../../../../../web/src/lib/course.js';
import t from '../../../../../web/src/words/state.js';
import { Card } from '../../parts/Card';
import { Empty } from '../../parts/Empty';
import { Place } from '../../parts/Place';
import { Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { useProject } from '../../parts/Which';
import { askAgain, useCourse, type Course } from '../../course';
import { useHome } from '../../home';
import { useMoment } from '../../moment';
import { loadProgress, useApp, useCalled } from '../../store';
import { SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';
import { COLUMNS, isIn, size } from '../../work';

type One = { number: number; title: string; more(): string; needs?: boolean }; // more: written when the card is seen
type Column = { name: string; work: boolean; cards: One[] }; // work: here lies what is in work
const useStyles = styles((c) => ({
  all: { paddingHorizontal: SIZE.side, gap: SPACE[3] }, column: { backgroundColor: c.tint, padding: SPACE[3], paddingBottom: 0 }, head: { flexDirection: 'row', justifyContent: 'space-between', gap: SPACE[2], marginBottom: SPACE[2] },
  cards: { gap: SPACE[2], paddingBottom: SPACE[4] }, none: { margin: SIZE.side }, needs: { color: c.red },
}));

export default function Board() {
  const s = useStyles(), { team } = useProject(), known = useCourse(team);
  const course = known?.course;
  const inside = !team ? null : known?.old ? <Old team={team} /> : course?.many ? <Now team={team} course={course} />
    : <View style={s.none}>{course ? <Empty title={(course.repo ? t.noTickets : t.noRepo)[0]}>{(course.repo ? t.noTickets : t.noRepo)[1]}</Empty> : known?.failed ? <Trouble title={t.failed} why={known.failed} onagain={() => askAgain(team)} /> : <Waiting what={t.what} rows={4} />}</View>;
  return <Place title={w.tabs.board} which still>{inside}</Place>;
}

function Now({ team, course }: { team: string; course: Course }) {
  const at = useMoment(), called = useCalled(), { home, then } = useHome(), place = momentAt(course, at), until = at || Date.now();
  const asked = new Set((then === at ? home?.questions ?? [] : []).filter((q) => q.team === team).map((q) => q.ticket));
  const columns = useMemo(() => {
    const all = (t.columns as [string, string[]][]).map(([name, places]) => ({ name, places, work: places.includes('work'), cards: [] as (One & { from: number })[] }));
    for (const x of ticketsAt(course, place) as any[]) {
      const who = [called(x.name), x.model].filter(Boolean).join(', '), works = !['wishes', 'ready', 'parked'].includes(x.place);
      all.find((c) => c.places.includes(x.place))?.cards.push({
        number: x.number, title: x.title || `Ticket ${x.number}`, from: x.from, needs: asked.has(x.number),
        more: () => [[`#${x.number}`, t.size(x), x.place === 'review' && t.handedIn, x.back && t.cameBack(x.back)].filter(Boolean).join(' · '), works && t.since(who, until - sinceWhen(course, course.byNumber.get(x.number)!, place))].filter(Boolean).join('\n'),
      });
    }
    for (const c of all) c.cards.sort((a, b) => Number(!!b.needs) - Number(!!a.needs) || b.from - a.from || b.number - a.number); // what waits for the person stands first
    return all;
  }, [course, place, Math.floor(until / 60_000), home?.questions, then, called]);
  return <Columns team={team} columns={columns} />;
}

/** From an Agenity of before every moment was kept: the tickets as they stand now. */
function Old({ team }: { team: string }) {
  const s = useStyles(), data = useApp((a) => a.progress[team]), up = useApp((a) => a.line.state === 'up');
  useFocusEffect(useCallback(() => { loadProgress(team); }, [team, up]));
  const columns = useMemo(() => COLUMNS.map(([id, name]) => ({ name, work: id === 'in-progress', cards: (data?.tickets ?? []).filter((x) => isIn(x, id)).map((x) => ({ number: x.number, title: x.title, more: () => [`#${x.number}`, size(x.points)].filter(Boolean).join(' · ') })) })), [data]);
  if (data?.tickets?.length) return <Columns team={team} columns={columns} />;
  return <View style={s.none}>{data?.error ? <Trouble title={w.projects.unread} why={data.error} onagain={() => loadProgress(team)} /> : data ? <Empty title={w.projects.noTickets}>{w.project.noTickets}</Empty> : <Waiting what={w.projects.what} />}</View>;
}

function Columns({ team, columns }: { team: string; columns: Column[] }) {
  const s = useStyles(), router = useRouter(), screen = useWindowDimensions().width, edge = useSafeAreaInsets(), wide = Math.min(340, Math.round(screen * 0.78));
  const row = useRef<ComponentRef<typeof ScrollView>>(null), first = useRef(true);
  // One comes here to see what is in work, or else where the tickets are. The column before it stays in sight.
  const some = columns.findIndex((c) => c.cards.length), work = columns.findIndex((c) => c.work), begin = columns[work].cards.length || some < 0 ? work : some;
  const shown = useDeferredValue(columns, columns.slice(0, begin + 2)); // those that one sees first stand first
  const begins = () => { if (first.current) { first.current = false; row.current?.scrollTo({ x: Math.max(0, begin * (wide + SPACE[3]) - (screen - wide) / 2 + SIZE.side), animated: false }); } };
  return (
    <ScrollView ref={row} horizontal onContentSizeChange={begins} snapToInterval={wide + SPACE[3]} decelerationRate="fast" contentContainerStyle={[s.all, { paddingBottom: edge.bottom + SPACE[3] }]} testID="board">
      {shown.map((c) => (
        <View key={c.name} role="region" aria-label={c.name} style={[s.column, { width: wide }]}>
          <View style={s.head}><Text of="name" role="heading">{c.name}</Text><Text of="name">{t.number(c.cards.length)}</Text></View>
          <FlatList data={c.cards} keyExtractor={(x) => String(x.number)} contentContainerStyle={s.cards} initialNumToRender={6} windowSize={5} removeClippedSubviews
            ListEmptyComponent={<Text of="small" soft>{t.nothingHere}</Text>}
            renderItem={({ item }) => (
              <Card title={item.title} needs={item.needs} testID="ticket" onPress={() => router.push({ pathname: '/ticket', params: { team, number: item.number } })}>
                <Text of="small" soft>{item.more()}</Text>{item.needs ? <Text of="small" style={s.needs}>{w.places.waitsForYou}</Text> : null}
              </Card>
            )} />
        </View>
      ))}
    </ScrollView>
  );
}
