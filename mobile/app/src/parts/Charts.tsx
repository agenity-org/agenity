// The small pictures of Home, as the page's (web/src/components/home: Columns, SprintLine, Mini; web/src/components/state: Spider):
// how much there was in each stretch of time, what is left of a sprint, what was left of a project, and its scores as one shape.
// What they show stands in words beside them or in their label, for who does not see them.
import { useState, type ReactNode } from 'react';
import { View } from 'react-native';
import Svg, { Circle, Path, Rect } from 'react-native-svg';
import { ticksOfTime } from '../../../../web/src/lib/time.js';
import home from '../../../../web/src/words/home.js';
import scores from '../../../../web/src/words/scores.js';
import state from '../../../../web/src/words/state.js';
import type { End, Line, Sprint } from '../numbers';
import { ROUND, SPACE, styles } from '../theme';
import { B, Text } from './Text';

const w = home.numbers, MOST = 1.3; // a picture has one height; all that it says stands in words beside it too
const say = (n: number) => state.number(n);
const useStyles = styles((c) => ({
  columns: { gap: SPACE[1] }, field: { height: 134, paddingTop: 18, flexDirection: 'row', alignItems: 'flex-end', justifyContent: 'space-between', gap: 3, borderBottomWidth: 1, borderBottomColor: c.edge },
  row: { flex: 1, maxWidth: 44, height: '100%', flexDirection: 'row', alignItems: 'flex-end', justifyContent: 'center', gap: 1 }, one: { flex: 1, maxWidth: 28, minWidth: 2, minHeight: 1, borderTopLeftRadius: 3, borderTopRightRadius: 3, backgroundColor: c.burn }, second: { backgroundColor: c.edge },
  over: { position: 'absolute', left: -12, right: -12, textAlign: 'center' }, mean: { position: 'absolute', left: 0, right: 0, height: 2, backgroundColor: c.ink, opacity: 0.6 },
  ends: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'space-between', columnGap: SPACE[2] }, names: { flexDirection: 'row', flexWrap: 'wrap', columnGap: SPACE[3] }, name: { flexDirection: 'row', alignItems: 'center', gap: 5 },
  mark: { width: 10, height: 10, borderRadius: 3, backgroundColor: c.burn }, line: { width: 16, height: 2, borderRadius: 0, backgroundColor: c.ink }, word: { position: 'absolute' }, end: { textAlign: 'right' }, middle: { textAlign: 'center' },
  once: { height: 120, flexDirection: 'row', alignItems: 'flex-end', gap: 6 }, stretch: { flex: 1, height: '100%', gap: 2 }, pile: { flex: 1, borderRadius: ROUND['round-s'], overflow: 'hidden' }, checks: { backgroundColor: c.edge }, again: { backgroundColor: c.warn }, first: { backgroundColor: c.burn }, span: { borderRadius: 0, opacity: 0.25 },
}));

/** A box that knows how wide it is, which a picture needs before it can be drawn. */
function Wide({ high, label, children, testID }: { high: number | ((wide: number) => number); label: string; children(wide: number): ReactNode; testID?: string }) {
  const [wide, set] = useState(0);
  return <View style={{ height: typeof high === 'number' ? high : high(wide) }} role="img" aria-label={label} testID={testID} onLayout={(e) => set(Math.round(e.nativeEvent.layout.width))}>{wide ? children(wide) : null}</View>;
}
/** What the colours and lines of a picture mean. */
export function Legend({ of }: { of: { id: string; name: string; says?: string; look?: 'line' | 'second' | 'checks' | 'again' | 'span' | Drawn }[] }) {
  const s = useStyles(), lines: Record<Drawn, [string, number, string?]> = { left: [s.c.burn, 3], all: [s.c.ink, 2, '2 4'], likely: [s.c.burn, 2.5, '2 4'], first: [s.c.soft, 1.4], new: [s.c.ink, 2.2, '6 3'] };
  const mark = (look?: string) => { const is = lines[look as Drawn]; return is ? <Svg width={18} height={8}><Path d="M0 4H18" stroke={is[0]} strokeWidth={is[1]} strokeDasharray={is[2]} /></Svg> : <View style={[s.mark, look && s[look as 'line']]} />; };
  return <View style={s.names}>{of.map((o) => <View key={o.id} style={s.name}>{mark(o.look)}<Text of="tiny">{o.name}{o.says ? <B>{` ${o.says}`}</B> : null}</Text></View>)}</View>;
}
type Drawn = 'left' | 'all' | 'likely' | 'first' | 'new'; // the lines of the burn-down

/**
 * How much there was in each of some stretches of time, the last one at the right. series: what the values of a row are, each with a
 * look of its own. mean: a line through all of them, 0 for none.
 */
export function Columns({ label, rows, series, mean = 0 }: { label: string; rows: { id: string | number; name: string; short: string; values: number[] }[]; series: string[]; mean?: number }) {
  const s = useStyles(), most = Math.max(1, mean, ...rows.flatMap((r) => r.values)), some = series.length === 1 && rows.length <= 14; // then each has its number over it
  const part = (n: number) => `${(Math.max(0, n) / most) * 100}%` as const;
  return (
    <View style={s.columns} role="img" aria-label={`${label}. ${rows.map((r) => `${r.name}: ${r.values.map((n, i) => `${say(n)} ${series[i]}`).join(', ')}`).join('. ')}`}>
      <View style={s.field} aria-hidden>
        {rows.map((r) => (
          <View key={r.id} style={s.row}>
            {r.values.map((n, i) => <View key={series[i]} style={[s.one, i > 0 && s.second, { height: part(n) }]} />)}
            {some ? <Text of="tiny" maxFontSizeMultiplier={MOST} style={[s.over, { bottom: part(r.values[0]) }]}>{say(r.values[0])}</Text> : null}
          </View>
        ))}
        {mean ? <View style={[s.mean, { bottom: (mean / most) * 115 }]} /> : null}
      </View>
      <View style={s.ends} aria-hidden>
        <Text of="tiny" soft>{rows[0]?.short}</Text>
        {series.length > 1 || mean ? <Legend of={[...(series.length > 1 ? series.map((name, i) => ({ id: name, name, look: i ? 'second' as const : undefined })) : []), ...(mean ? [{ id: 'mean', name: `${w.mean} ${say(mean)}`, look: 'line' as const }] : [])]} /> : null}
        <Text of="tiny" soft>{rows.length > 1 ? rows.at(-1)!.short : ''}</Text>
      </View>
    </View>
  );
}

/** What the tokens of each stretch went into, of 100: done again on top, checks in the middle, for the first time below. */
export function Piles({ label, rows }: { label: string; rows: { id: string; name: string; says: string; parts: { first: number; checks: number; again: number } | null }[] }) {
  const s = useStyles();
  return (
    <View style={s.columns} role="img" aria-label={`${label}. ${rows.map((r) => `${r.name}: ${r.says}`).join('. ')}`}>
      <View style={s.once} aria-hidden>
        {rows.map((r) => <View key={r.id} style={s.stretch}>{r.parts ? <><Text of="tiny" maxFontSizeMultiplier={MOST} style={s.middle}>{r.parts.again}</Text><View style={s.pile}>{(['again', 'checks', 'first'] as const).map((id) => <View key={id} style={[s[id], { flexGrow: r.parts![id] }]} />)}</View></> : null}</View>)}
      </View>
      <View style={s.ends} aria-hidden><Text of="tiny" soft>{rows.length > 1 ? rows[0].name : ''}</Text><Text of="tiny" soft>{rows.at(-1)!.name}</Text></View>
    </View>
  );
}

/** What is left of the promise of the sprint that runs, step by step, beside an even pace. */
export function SprintLine({ sprint, now, label }: { sprint: Sprint; now: number; label: string }) {
  const s = useStyles(), HIGH = 190, TOP = 16, FOOT = 24, SIDE = 30, END = 8;
  return (
    <Wide high={HIGH} label={label} testID="sprint-line">{(wide) => {
      const from = Date.parse(sprint.from), until = Math.max(Date.parse(sprint.until), from + 60_000);
      const x = (at: number) => SIDE + ((Math.min(until, Math.max(from, at)) - from) / (until - from)) * (wide - SIDE - END), y = (n: number) => HIGH - FOOT - (n / Math.max(1, sprint.of)) * (HIGH - FOOT - TOP);
      const px = x(now), left = sprint.steps.at(-1)!.left, py = y(left), right = px > wide - 90;
      const way = sprint.steps.map((one, i) => (i ? `H${x(Date.parse(one.at)).toFixed(1)}V${y(one.left).toFixed(1)}` : `M${x(from).toFixed(1)} ${y(one.left).toFixed(1)}`)).join('') + `H${px.toFixed(1)}`;
      const scale = [...new Set([0, Math.round(sprint.of / 2), sprint.of])], times = ticksOfTime(from, until, 4) as { at: number; says: 'hour' | 'day' | 'date' | 'month' }[];
      return (
        <>
          <Svg width={wide} height={HIGH} pointerEvents="none">
            {scale.map((n) => <Path key={n} d={`M${SIDE} ${y(n)}H${wide - END}`} stroke={s.c.line} />)}
            <Path d={`M${SIDE} ${y(sprint.of)}L${wide - END} ${y(0)}`} stroke={s.c.soft} strokeWidth={1.4} /><Path d={`M${px} ${TOP}V${y(0)}`} stroke={s.c.edge} strokeDasharray="2 4" />
            <Path d={way} stroke={s.c.burn} strokeWidth={3} fill="none" /><Circle cx={px} cy={py} r={5} fill={s.c.burn} />
          </Svg>
          {scale.map((n) => <Text key={n} of="tiny" soft maxFontSizeMultiplier={MOST} style={[s.word, s.end, { left: 0, width: SIDE - 6, top: y(n) - 9 }]}>{say(n)}</Text>)}
          {times.filter((t) => x(t.at) < wide - 48).map((t) => <Text key={t.at} of="tiny" soft maxFontSizeMultiplier={MOST} style={[s.word, { left: x(t.at), top: HIGH - FOOT + 3 }]}>{state[t.says](t.at)}</Text>)}
          <Text of="small" maxFontSizeMultiplier={MOST} style={[s.word, right ? { right: wide - px + 10 } : { left: px + 10 }, { top: Math.max(0, py - 24) }]}>{state.isLeft(left)}</Text>
        </>
      );
    }}</Wide>
  );
}

/** The burn-down of a project as a small shape: what was left until now, the time that is looked at on a ground of its own, and dotted where it goes from here. */
export function Mini({ line, since = 0, end, label }: { line: Line; since?: number; end?: End; label: string }) {
  const s = useStyles(), HIGH = 44, TOP = 6, FOOT = 5;
  return (
    <Wide high={HIGH} label={label} testID="mini">{(wide) => {
      const from = Date.parse(line.from), to = Math.max(Date.parse(line.to), from + 60_000), span = to - from, likely = end?.is === 'date' ? Math.max(to, Date.parse(end.likely)) : 0, grows = end?.is === 'grows';
      const past = (wide - 10) * (likely ? Math.max(0.5, span / (likely - from)) : grows ? 0.6 : 1), most = Math.max(1, ...line.left); // the past has at least half of the width, and all of it where nothing can be said of what comes
      const x = (t: number) => 3 + ((Math.max(from, t) - from) / span) * past, y = (n: number) => HIGH - FOOT - (n / most) * (HIGH - FOOT - TOP), now = line.left.at(-1) ?? 0, px = x(to), py = y(now);
      const way = line.left.map((n, i) => `${i ? 'L' : 'M'}${(3 + (i / Math.max(1, line.left.length - 1)) * past).toFixed(1)} ${y(n).toFixed(1)}`).join(''), ends = likely ? Math.min(wide - 4, x(likely)) : 0, a = Math.min(px - 3, x(since));
      const rises = grows && end?.pace ? Math.max(2, y(now + ((end.pace.left / Math.max(1, end.pace.hours)) * ((wide - px) / past) * span) / 3_600_000)) : 0;
      return (
        <Svg width={wide} height={HIGH} pointerEvents="none">
          {since ? <Rect x={a} y={0} width={px - a} height={HIGH - FOOT} fill={s.c.burn} opacity={0.2} /> : null}
          <Path d={`M0 ${HIGH - FOOT}H${wide}`} stroke={s.c.line} /><Path d={way} stroke={s.c.burn} strokeWidth={2} fill="none" strokeLinejoin="round" />
          {likely && ends > px + 1 ? <Path d={`M${px} ${py}L${ends} ${HIGH - FOOT}`} stroke={s.c.burn} strokeWidth={2} strokeDasharray="1.5 4" strokeLinecap="round" /> : null}
          {grows ? <Path d={`M${px} ${py}L${wide} ${rises.toFixed(1)}`} stroke={s.c.red} strokeWidth={2} strokeDasharray="1.5 4" strokeLinecap="round" /> : null}
          <Circle cx={px} cy={py} r={3.5} fill={s.c.burn} />
        </Svg>
      );
    }}</Wide>
  );
}

/** One score: null for a gap. few: it is made of so few tickets that it has no colour, null where they are enough. */
export type Axis = { axis: string; score: number | null; few: number | null };
export const axisName = (axis: string) => (scores.axis as Record<string, string>)[axis] ?? axis;
/** The scores as one shape. Each axis goes from 0 in the middle to 100 at the edge; where there is no score the shape is open. */
export function Spider({ axes, label }: { axes: Axis[]; label: string }) {
  const s = useStyles(), SIDE = 84, TOP = 46, RINGS = [25, 50, 75, 100]; // so much room its words need
  const turn = (i: number) => (i / axes.length) * 2 * Math.PI, out = Math.max(...axes.map((_, i) => Math.abs(Math.sin(turn(i))))), long = (wide: number) => Math.max(56, Math.min(148, (wide - 2 * SIDE) / 2 / out)), tall = (wide: number) => 2 * (long(wide) + TOP);
  return (
    <Wide high={tall} label={label} testID="spider">{(wide) => {
      const r = long(wide), high = tall(wide), cx = wide / 2, cy = r + TOP, next = (i: number) => (i + 1) % axes.length, has = (i: number) => axes[i].score !== null;
      const at = (i: number, part: number): [number, number] => [cx + Math.sin(turn(i)) * r * part, cy - Math.cos(turn(i)) * r * part], xy = ([x, y]: [number, number]) => `${x.toFixed(1)} ${y.toFixed(1)}`;
      const ring = (part: number) => `M${axes.map((_, i) => xy(at(i, part))).join('L')}Z`, point = (i: number) => at(i, axes[i].score! / 100), whole = axes.every((a) => a.score !== null);
      const line = whole ? `M${axes.map((_, i) => xy(point(i))).join('L')}Z` : axes.map((_, i) => (has(i) && has(next(i)) ? `M${xy(point(i))}L${xy(point(next(i)))}` : '')).join('');
      const area = whole ? line : axes.map((_, i) => (has(i) && has(next(i)) ? `M${cx} ${cy}L${xy(point(i))}L${xy(point(next(i)))}Z` : '')).join('');
      const alone = axes.map((_, i) => (has(i) && !(has(next(i)) && has((i + axes.length - 1) % axes.length)) ? `M${cx} ${cy}L${xy(point(i))}` : '')).join('');
      return (
        <>
          <Svg width={wide} height={high} pointerEvents="none">
            {RINGS.map((n) => <Path key={n} d={ring(n / 100)} fill="none" stroke={n === 100 ? s.c.edge : s.c.line} />)}
            {axes.map((a, i) => <Path key={a.axis} d={`M${cx} ${cy}L${xy(at(i, 1))}`} stroke={s.c.line} />)}
            <Path d={area} fill={s.c.ink} opacity={0.14} /><Path d={line + alone} fill="none" stroke={s.c.ink} strokeWidth={2.5} strokeLinejoin="round" strokeLinecap="round" />
            {axes.map((a, i) => { if (!has(i)) return null; const [x, y] = point(i), few = a.few !== null; return <Circle key={a.axis} cx={x} cy={y} r={5} fill={few ? s.c.ground : s.c.ink} stroke={few ? s.c.ink : s.c.ground} strokeWidth={2} />; })}
          </Svg>
          {axes.map((a, i) => {
            const [x, y] = at(i, 1), side = Math.sin(turn(i)), middle = Math.abs(side) < 0.01, top = middle ? (Math.cos(turn(i)) > 0 ? y - 42 : y + 6) : y - 16;
            return (
              <View key={a.axis} style={[s.word, { top }, middle ? { left: x - 60, width: 120 } : side > 0 ? { left: x + 8 } : { right: wide - x + 8 }]} aria-hidden>
                <Text of="tiny" maxFontSizeMultiplier={MOST} style={middle ? s.middle : side < 0 && s.end}>{axisName(a.axis)}</Text>
                <Text of={has(i) ? 'strong' : 'tiny'} soft={!has(i)} maxFontSizeMultiplier={MOST} style={middle ? s.middle : side < 0 && s.end}>{has(i) ? a.score : scores.noScore}</Text>
              </View>
            );
          })}
        </>
      );
    }}</Wide>
  );
}
