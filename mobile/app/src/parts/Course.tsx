// The pictures of State under the burn-down: what each day has proven, when the possible courses end, how much stood where,
// and who had what in work. As the page's (web/src/components/state), from the same series. What they show stands
// beside them as words, for the moment that the app shows.
import { Fragment, useMemo, useState } from 'react';
import { Pressable, View } from 'react-native';
import Svg, { Defs, Path, Pattern, Rect } from 'react-native-svg';
import { bandsOf, linesAt, momentAt } from '../../../../web/src/lib/course.js';
import { endsOf } from '../../../../web/src/lib/questions.js';
import { ticksOfTime } from '../../../../web/src/lib/time.js';
import words from '../../../../web/src/words/state.js';
import type { Course } from '../course';
import { useCalled } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { Row, Rows } from './Row';
import { B, Text } from './Text';

const HIGH = 120, TOP = 20, FEW = 14, MANY = 60, HOUR = 3_600_000; // up to so many days each has its number, and up to so many a gap beside it
const ENDS = 170, ENDS_TOP = 34, FLOW = 194, BAR = 28, LANE = 36, WORD = 74; // so much room has the word of a time
const useStyles = styles((c) => ({
  days: { flexDirection: 'row', height: HIGH + TOP + 20 }, day: { flex: 1 }, column: { position: 'absolute', left: 0, right: 0, backgroundColor: c.ink }, apart: { left: 1, right: 1 }, less: { backgroundColor: c.red }, n: { position: 'absolute', left: -12, right: -12, textAlign: 'center' },
  floor: { position: 'absolute', left: 0, right: 0, height: 1.3, backgroundColor: c.ink }, foot: { flexDirection: 'row', justifyContent: 'space-between' },
  end: { position: 'absolute', bottom: 0 }, first: { backgroundColor: c.ink }, then: { backgroundColor: c.sea }, late: { backgroundColor: c.edge }, mark: { position: 'absolute', top: 6, bottom: 0, width: 2.5, backgroundColor: c.ink }, word: { position: 'absolute' },
  axis: { height: 24 }, tick: { position: 'absolute', top: 0, width: 1.3, height: 14, backgroundColor: c.ink }, flow: { height: FLOW }, bands: { flexDirection: 'row', flexWrap: 'wrap', columnGap: SPACE[4], rowGap: SPACE[1], marginTop: SPACE[1] }, band: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, swatch: { width: 16, height: 16, overflow: 'hidden' },
  line: { borderBottomWidth: 1, borderBottomColor: c.line }, lane: { flexDirection: 'row', gap: SPACE[2], alignItems: 'center', paddingVertical: SPACE[1] }, pressed: { backgroundColor: c.tint }, who: { width: '24%' }, rows: { flex: 1, overflow: 'hidden' }, had: { position: 'absolute', height: BAR, backgroundColor: c.ink }, open: { backgroundColor: c.sea },
}));
const useWide = () => { const [wide, set] = useState(0); return { wide, onLayout: (e: { nativeEvent: { layout: { width: number } } }) => set(Math.round(e.nativeEvent.layout.width)) }; };
type Tick = { at: number; says: 'hour' | 'day' | 'date' | 'month' };
const Axis = ({ times, x }: { times: Tick[]; x(t: number): number }) => { const s = useStyles(); return <View style={s.axis} aria-hidden>{times.map((t) => <Fragment key={t.at}><View style={[s.tick, { left: x(t.at) }]} /><Text of="small" numberOfLines={1} maxFontSizeMultiplier={1.3} style={[s.word, { left: x(t.at) + 5, top: 3 }]}>{words[t.says](t.at)}</Text></Fragment>)}</View>; };

/** What was proven on each day. Under the line more came back than was proven. */
export function Days({ label, unit, days }: { label: string; unit: 'point' | 'ticket'; days: { at: number; value: number }[] }) {
  const s = useStyles(), high = Math.max(0, ...days.map((d) => d.value)), all = high - Math.min(0, ...days.map((d) => d.value)) || 1, y = (n: number) => TOP + ((high - n) / all) * HIGH;
  return (
    <View>
      <View role="list" aria-label={label} style={s.days}>
        <View style={[s.floor, { top: y(0) }]} aria-hidden />
        {days.map((d) => (
          <View key={d.at} role="listitem" accessible aria-label={`${words.points(d.value, unit)} ${(d.value < 0 ? words.lostOn : words.provenOn)(words.day(d.at))}`} style={s.day}>
            {d.value ? <View style={[s.column, days.length <= MANY && s.apart, d.value < 0 && s.less, { top: y(Math.max(0, d.value)), height: Math.max(2, (Math.abs(d.value) / all) * HIGH) }]} /> : null}
            {days.length <= FEW || d.value === high ? <Text of="small" maxFontSizeMultiplier={1.3} style={[s.n, { top: d.value < 0 ? y(d.value) + 1 : y(Math.max(0, d.value)) - 19 }]}>{words.number(d.value)}</Text> : null}
          </View>
        ))}
      </View>
      <View style={s.foot} aria-hidden><Text of="small">{words.date(days[0].at)}</Text>{days.length > 1 ? <Text of="small">{words.date(days.at(-1)!.at)}</Text> : null}</View>
    </View>
  );
}

/** When the possible courses end: how many in each part of the time, with the likely and the safe date. */
export function Ends({ when }: { when: NonNullable<Course['when']> }) {
  const s = useStyles(), { wide, onLayout } = useWide();
  const { bars, span, likely, safe } = useMemo(() => endsOf(when, Math.max(6, Math.floor(wide / 18))), [when, wide]);
  const x = (hours: number) => (hours / span) * wide, most = Math.max(...bars.map((b) => b.many)), roomy = wide - x(safe) > 48;
  const beside = (on: boolean, at: number) => (on ? { left: at + 7 } : { right: wide - at + 5 });
  return (
    <View onLayout={onLayout} role="img" accessible aria-label={words.ends(when)} testID="ends">
      {wide ? (
        <View style={{ height: ENDS }}>
          {bars.map((b) => (b.many ? <View key={b.from} style={[s.end, b.to <= likely ? s.first : b.to <= safe ? s.then : s.late, { left: x(b.from) + 1, width: Math.max(1, x(b.to - b.from) - 2), height: (b.many / most) * (ENDS - ENDS_TOP) }]} /> : null))}
          <View style={[s.floor, { bottom: 0 }]} />
          <View style={[s.mark, { left: x(likely) - 1 }]} /><View style={[s.mark, { left: x(safe) - 1 }]} />
          <Text of="strong" maxFontSizeMultiplier={1.3} style={[s.word, { top: 2 }, beside(false, x(likely))]}>{words.likely}</Text>
          <Text of="strong" maxFontSizeMultiplier={1.3} style={[s.word, { top: roomy || x(safe) - x(likely) > 52 ? 2 : 20 }, beside(roomy, x(safe))]}>{words.safe}</Text>
        </View>
      ) : null}
      <View style={s.foot}><Text of="small">{words.nowWord}</Text><Text of="small">{words.when(when.at + span * HOUR)}</Text></View>
    </View>
  );
}

/** How much stood where at each moment, one band on the other. One that grows wider is a queue. */
export function Flow({ course, at, now, unit }: { course: Course; at: number; now: number; unit: 'point' | 'ticket' }) {
  const s = useStyles(), { wide, onLayout } = useWide(), fills = [s.c.ink, s.c.sun, s.c.sea, s.c.line];
  const begin = course.at[0], end = Math.max(now, course.at[course.many - 1]), span = Math.max(end - begin, 60_000), x = (t: number) => (Math.min(Math.max(t - begin, 0), span) / span) * wide;
  const edges = useMemo(() => {
    if (!wide) return [];
    const { edges, most } = bandsOf(course, end, wide) as { edges: [number, number][][]; most: number }, y = (n: number) => (FLOW - (n / most) * (FLOW - 8)).toFixed(1);
    return edges.map((edge) => `${edge.map(([px, n], i) => (i ? `H${px}V${y(n)}` : `M${px} ${y(n)}`)).join('')}H${wide}V${FLOW}H0Z`);
  }, [course, end, wide]);
  const lines = linesAt(course, momentAt(course, at)) as Record<string, number>, times = wide ? ticksOfTime(begin, end - (span * WORD) / wide, Math.max(2, Math.floor(wide / WORD))) as Tick[] : [];
  const hatch = <Pattern id="waits" width={7} height={7} patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><Rect width={2.6} height={7} fill={s.c.onSun} /></Pattern>;
  return (
    <View onLayout={onLayout}>
      <View style={s.flow} role="img" accessible aria-label={words.flow(unit)} testID="flow">
        {wide ? (
          <Svg width={wide} height={FLOW}>
            <Defs>{hatch}</Defs>
            {[3, 2, 1, 0].flatMap((i) => [<Path key={i} d={edges[i]} fill={fills[i]} stroke={s.c.ground} strokeWidth={1.5} />, i === 1 ? <Path key="hatch" d={edges[i]} fill="url(#waits)" /> : null])}
            {at ? <><Rect x={x(at)} y={0} width={Math.max(0, wide - x(at))} height={FLOW} fill={s.c.ground} /><Rect x={x(at) - 1} y={8} width={2} height={FLOW - 8} fill={s.c.ink} /></> : null}
            <Rect x={0} y={FLOW - 1.3} width={wide} height={1.3} fill={s.c.ink} />
          </Svg>
        ) : null}
      </View>
      <Axis times={times} x={x} />
      <View role="list" aria-label={words.whereItStands} style={s.bands}>
        {(words.bands as [string, string[]][]).map(([name, from], i) => (
          <View key={name} role="listitem" style={s.band}>
            <View style={[s.swatch, { backgroundColor: fills[i] }]} aria-hidden>{i === 1 ? <Svg width={16} height={16}><Defs>{hatch}</Defs><Rect width={16} height={16} fill="url(#waits)" /></Svg> : null}</View>
            <Text>{name} <B>{words.number(from.reduce((n, key) => n + lines[key], 0))}</B></Text>
          </View>
        ))}
      </View>
    </View>
  );
}

export type Lane = { name: string; rows: number; tickets: number; bars: { number: number; title: string; from: number; to: number; open: boolean; row: number }[] };
/** Who had which ticket in work, and when: a lane for each agent. Two at the same time lie one under the other. A bar can be too narrow for a finger, so a lane opens as a whole and names its tickets, the last one first. */
export function Lanes({ lanes, from, to, onticket }: { lanes: Lane[]; from: number; to: number; onticket(n: number): void }) {
  const called = useCalled();
  const s = useStyles(), { wide, onLayout } = useWide(), [open, opens] = useState(''), x = (t: number) => ((t - from) / (to - from)) * wide, times = wide ? ticksOfTime(from, to - ((to - from) * WORD) / wide, Math.max(2, Math.floor(wide / WORD))) as Tick[] : [];
  return (
    <View role="list" aria-label={words.lanes}>
      {lanes.map((lane) => (
        <View key={lane.name} role="listitem" style={s.line}>
          <Pressable role="button" aria-expanded={open === lane.name} aria-label={`${called(lane.name)}, ${words.points(lane.tickets, 'ticket')}`} onPress={() => opens(open === lane.name ? '' : lane.name)} style={({ pressed }) => [s.lane, pressed && s.pressed]}>
            <View style={s.who}><Text of="strong">{called(lane.name)}</Text><Text of="small" soft>{words.points(lane.tickets, 'ticket')}</Text></View>
            <View style={[s.rows, { height: Math.max(SIZE.tap, lane.rows * LANE + 8) }]} aria-hidden testID="lane">
              {lane.bars.map((b) => <View key={`${b.number} ${b.from}`} style={[s.had, b.open && s.open, { top: 8 + b.row * LANE, left: Math.min(x(b.from), wide - 3), width: Math.max(3, x(b.to) - x(b.from) - 2) }]} />)}
            </View>
          </Pressable>
          {open === lane.name ? <Rows label={words.lanes}>{lane.bars.toReversed().map((b) => <Row key={`${b.number} ${b.from}`} title={words.hadIt(b, words.long(b.to - b.from))} onPress={() => onticket(b.number)} />)}</Rows> : null}
        </View>
      ))}
      <View style={s.lane} aria-hidden><View style={s.who} /><View style={{ flex: 1 }} onLayout={onLayout}><Axis times={times} x={x} /></View></View>
    </View>
  );
}
