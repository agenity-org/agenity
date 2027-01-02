// Questions: the state of a project as answers to what a person asks, one under the other: a sentence, its picture, and the way
// to the tickets behind it. How far it is stands above it (Hero). What is in work while nobody works on it comes first. As
// the page's (web/src/components/state/Questions.svelte), of the moment that the app shows.
import { useRouter } from 'expo-router';
import { memo, useDeferredValue, useEffect, useMemo, useState, type ReactNode } from 'react';
import { Pressable, View } from 'react-native';
import { daysAt, lanesOf, linesAt, momentAt, provenOf, tallyAt, ticketsAt, unitOf } from '../../../../web/src/lib/course.js';
import { costOf, named, provedOf, stillOf, tookOf } from '../../../../web/src/lib/questions.js';
import board from '../../../../web/src/words/board.js';
import home from '../words/home.js';
import t from '../../../../web/src/words/state.js';
import { useCourse, type Course } from '../course';
import { useFocused } from '../focus';
import { useMoment } from '../moment';
import { ask, useApp, useCalled } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { Bars, type One } from './Bars';
import { Button } from './Button';
import { Days, Ends, Flow, Lanes, type Lane } from './Course';
import { Text } from './Text';

const FEW = 6, SQUARES = 40, HOUR = 3_600_000, WEEK = 168 * HOUR;
const useStyles = styles((c) => ({
  one: { marginHorizontal: SIZE.side, paddingVertical: SPACE[5], borderTopWidth: 1, borderTopColor: c.line, gap: SPACE[3] }, title: { marginBottom: -SPACE[2] }, more: { alignItems: 'flex-start' },
  squares: { flexDirection: 'row', flexWrap: 'wrap', marginHorizontal: -5 }, square: { width: SIZE.tap, height: SIZE.tap, alignItems: 'center', justifyContent: 'center' }, in: { width: 34, height: 34, backgroundColor: c.ink, borderWidth: 3, borderColor: c.ink }, back: { backgroundColor: 'transparent' }, pressed: { opacity: 0.5 },
}));
type Lines = Record<string, number>;
type Ticket = { number: number; title: string; place: string; name: string; points: number; guessed: boolean; back: number; age: number; alone?: { why: string; who: string; for: string; halt: string; of?: string; most?: number; needs: boolean; since: number; until: number } };
type Waited = { open: number; days: { day: string; asked: number; hours: number }[] };

/** How much the person was needed. Asked when something may have changed, and where the finger has come to rest. */
function useWaited(team: string, at: number, course?: Course) {
  const forYou = useApp((a) => a.forYou), up = useApp((a) => a.line.state === 'up'), seen = useFocused(), [got, set] = useState<(Waited & { of: string }) | null>(null), of = `${at} ${team}`;
  useEffect(() => {
    if (!up || !seen || !course) return;
    let over = false;
    const soon = setTimeout(() => { ask<Waited>('GET', `/teams/${encodeURIComponent(team)}/waited${at ? `?at=${encodeURIComponent(new Date(at).toISOString())}` : ''}`).then((is) => { if (!over) set({ ...is, of }); }, () => {}); }, 200); // without it the other answers stand
    return () => { over = true; clearTimeout(soon); };
  }, [team, at, forYou, up, seen, course]);
  return got?.of === of ? got : null;
}

/** What of it belongs to each part of Home. */
const PARTS = { progress: ['still', 'when', 'daily', 'me', 'pile', 'who'], quality: ['good'], cost: ['cost', 'long'] };
export type Part = keyof typeof PARTS;
/** part: only what belongs to this one. */
export function Questions({ team, part }: { team: string; part?: Part }) {
  const course = useCourse(team)?.course, at = useDeferredValue(useMoment()), waited = useWaited(team, at, course), [now, tick] = useState(Date.now);
  useEffect(() => { const clock = setInterval(() => tick(Date.now()), 60_000); return () => clearInterval(clock); }, []);
  return course?.many && momentAt(course, at) >= 0 ? <Answers team={team} part={part} course={course} at={at} now={Math.max(now, course.at[course.many - 1])} waited={waited} /> : null;
}

function One({ id, title, children }: { id: string; title: string; children: ReactNode }) {
  const s = useStyles();
  return <View style={s.one} testID={`q-${id}`}><Text of="title" role="heading" style={s.title}>{title}</Text>{children}</View>;
}

const Answers = memo(function Answers({ team, part, course, at, now, waited }: { team: string; part?: Part; course: Course; at: number; now: number; waited: Waited | null }) {
  const s = useStyles(), router = useRouter(), called = useCalled(), [all, showAll] = useState(false), until = at || now;
  const onticket = (number: number) => router.push({ pathname: '/ticket', params: { team, number } }), title = (k: { title: string; number: number }) => k.title || board.ticket(k.number);
  const is = useMemo(() => {
    const place = momentAt(course, at), there = ticketsAt(course, place), since = Math.max(course.at[0], until - WEEK);
    return {
      lines: linesAt(course, place) as Lines, unit: unitOf(course) as 'point' | 'ticket', begun: stillOf(course, there, at, now) as Ticket[], days: provedOf(daysAt(course, at)) as { at: number; value: number }[],
      proven: (provenOf(course, there, place) as Ticket[]).slice(-SQUARES), checks: tallyAt(course.checks, at) as Lines, cost: costOf(course, at), took: tookOf(course, at, (t.spans as [number, string][]).map(([s]) => s)),
      since, lanes: lanesOf(course, since, until) as Lane[],
    };
  }, [course, at, now]);
  const { lines, unit, begun, days, proven, checks, cost, took, lanes } = is, alone = at ? 0 : course.alone.length, usual = (lines.usual ?? 0) * 1000, stops = named(checks, 'red.') as [string, number][];
  const asked = waited?.days.reduce((n, d) => n + d.asked, 0) ?? 0, hours = waited?.days.reduce((n, d) => n + d.hours, 0) ?? 0;

  const bars = (all ? begun : begun.slice(0, Math.max(FEW, alone))).map((k): One => {
    const a = k.alone, there = a && !['waits', 'gone', 'nobody'].includes(a.why) ? a.who : '';
    return {
      id: k.number, name: title(k), value: k.age, says: t.long(k.age), needs: a?.needs, onPress: () => onticket(k.number),
      more: [a ? t.why({ ...a, who: called(a.who), for: called(a.for), of: a.halt === 'money' ? called(a.of) : a.of }, now) : t.hasIt(called(k.name), t.size(k)), k.place === 'review' ? t.handedInNow : k.place === 'built' ? t.waitsForProof : '', usual && k.age > usual ? t.tooLong : '', k.back ? t.back(k.back) : ''].filter(Boolean).join(' '),
      tail: there ? <Button onPress={() => router.push({ pathname: '/chat/[name]', params: { name: there } })}>{t.show(called(there))}</Button> : undefined,
    };
  });
  const has = (id: string) => !part || PARTS[part].includes(id), still = !has('still') ? null : (
    <One key="still" id="still" title={t.still}>
      {alone ? <Text of="strong">{t.alone(alone)}</Text> : null}
      <Text>{!begun.length ? t.nothingBegun : usual ? t.usually(lines.half * 1000, usual) : t.notUsual}</Text>
      {bars.length ? <Bars label={t.begunLabel} bars={bars} line={usual} /> : null}
      {begun.length > bars.length ? <View style={s.more}><Button onPress={() => showAll(true)}>{t.showAll(begun.length)}</Button></View> : null}
    </One>
  );
  const names = Object.fromEntries((t.spans as [number, string][])) as Record<number, string>, models = course.models as Record<string, string>;
  return (
    <View testID="questions">
      {alone ? still : null}
      {has('when') && !at && course.when?.ends.length ? <One id="when" title={t.whenDone}><Text>{t.how(course.when.ends.length)}</Text><Ends when={course.when} /></One> : null}
      {has('daily') ? <One id="daily" title={t.daily}><Text>{t.dailySays(lines.proven, days.length, unit)}</Text>{days.length ? <Days label={t.dailyLabel(unit)} unit={unit} days={days} /> : null}</One> : null}
      {alone ? null : still}
      {has('good') ? <One id="good" title={t.good}>
        <Text>{t.right(lines.first, lines.done, SQUARES)}</Text>
        {proven.length ? (
          <View role="list" aria-label={t.provenLabel} style={s.squares}>
            {proven.map((k) => <View key={k.number} role="listitem"><Pressable role="button" aria-label={[title(k), k.back ? t.cameBack(k.back) : ''].filter(Boolean).join(', ')} onPress={() => onticket(k.number)} style={({ pressed }) => [s.square, pressed && s.pressed]}><View style={[s.in, !!k.back && s.back]} /></Pressable></View>)}
          </View>
        ) : null}
        {checks.pushes ? <Text>{[t.pushes(checks.right, checks.firsts), stops.length ? t.stopped : ''].filter(Boolean).join(' ')}</Text> : null}
        {checks.pushes && stops.length ? <Bars label={t.stoppedLabel} bars={stops.map(([name, n]) => ({ id: name, name: t.step(name), value: n, says: t.number(n) }))} /> : null}
      </One> : null}
      {has('cost') ? <One id="cost" title={t.costs}>
        <Text>{cost.used ? t.pointCosts(cost.sums, lines.proven, unit) : t.noTokens}</Text>
        {cost.models.length ? <Bars label={t.byModel(unit)} bars={cost.models.map((m) => ({ id: m.id, name: t.model(m.id, models), value: m.each, says: t.tokens(m.each), more: t.points(m.points, unit) }))} /> : null}
        {cost.used ? <><Text>{t.besides(cost.sums, cost.used)}</Text><Bars label={t.usedFor} bars={(cost.uses as [string, number][]).map(([name, n]) => ({ id: name, name: t.activity(name), value: n, says: t.tokens(n) }))} /></> : null}
      </One> : null}
      {waited && has('me') ? (
        <One id="me" title={t.forMe}>
          <Text>{`${t.waitsForMe(waited.open, at)} ${asked || hours >= 0.1 ? home.waited(waited.days.length, asked, hours) : t.notAsked(waited.days.length)}`}</Text>
          {hours >= 0.1 ? <Bars label={t.waitedLabel} bars={waited.days.map((d) => ({ id: d.day, name: t.day(new Date(`${d.day}T00:00`)), value: d.hours, says: d.hours ? t.long(d.hours * HOUR) : t.nothing }))} /> : null}
        </One>
      ) : null}
      {has('pile') ? <One id="pile" title={t.pile}><Text>{t.piles(lines, unit)}</Text><Flow course={course} at={at} now={now} unit={unit} /></One> : null}
      {has('who') ? <One id="who" title={t.whoDid}>
        <Text>{[lanes.length ? t.laneSays(is.since === course.at[0], true) : t.noLanes, took.handed.length ? t.handed(took.handed) : ''].filter(Boolean).join(' ')}</Text>
        {lanes.length ? <Lanes lanes={lanes} from={is.since} to={until} onticket={onticket} /> : null}
      </One> : null}
      {took.timed && has('long') ? (
        <One id="long" title={t.howLong}>
          <Text>{t.tookSays(took.timed, lines.done)}</Text>
          <Bars label={t.tookLabel} bars={(took.spans as [number, number][]).map(([span, n]) => ({ id: span, name: names[span], value: n, says: t.number(n) }))} />
          {took.sizes.length > 1 ? <><Text>{t.sizesSay(took.rises)}</Text><Bars label={t.sizesLabel} bars={took.sizes.map((z) => ({ id: z.points, name: t.points(z.points, 'point'), value: z.ms, says: t.long(z.ms), more: t.points(z.many, 'ticket') }))} /></> : null}
        </One>
      ) : null}
    </View>
  );
});
