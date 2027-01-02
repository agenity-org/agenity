// Burn: what was left of a project at each moment, with all that there was to do above it and what waits for its proof
// as a band, and from now on the way to its likely and its safe end. One point stands on it; a finger on the picture,
// or on the slider under it, goes to that moment. As the page's (web/src/components/state/Burn.svelte), from the same series and with the same look-up.
//
//   course   course.ts
//   at       the moment that is shown, 0 for now
//   now      the time
//   unit     "point" or "ticket"
//   when     when it is done, or null when nobody can say
//   ongo     (time): go there. 0 is now
//   onrest   the finger is off the point again
//   onopen   a tap opens this instead of going to a moment
//   side     what stands beside the slider
//   up       it goes up: what is proven, and above it all that there is to do
//   scale    it has a scale at its side, and stands on a panel. What goes down has no line for all that there is to do then: the one that goes up shows that
//   plans    the way that each plan drew when it was made; `ends` is 0 while nobody can say it
//   shade    a time: what was since then has a ground of its own, 0 for nothing
//   grows    so much more is left with each millisecond, 0 when it gets less: then there is no end to draw
import { memo, useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react';
import { View, type AccessibilityActionEvent } from 'react-native';
import { Gesture, GestureDetector } from 'react-native-gesture-handler';
import Svg, { Circle, Defs, Path, Pattern, Rect } from 'react-native-svg';
import { climbing, drawing, linesAt, momentAt, steps } from '../../../../web/src/lib/course.js';
import { ticksOfTime } from '../../../../web/src/lib/time.js';
import state from '../../../../web/src/words/state.js';
import type { Course } from '../course';
import { FONT, SIZE, SPACE, styles, type Look } from '../theme';
import { Text } from './Text';

const RIGHT = 112, TAG = 136, TOP = 44, HIGH = 226, FOOT = 34, SAFE = 42, LIKELY = 54, WORD = 58, REACH = 7; // so near to the end is now
const MOST_LETTERS = 1.3; // the picture has one height; all that it says stands in words above it too
const FLOOR = HIGH - FOOT, DAY = 86_400_000;

const useStyles = styles((c) => ({
  layer: { position: 'absolute', left: 0, top: 0, height: HIGH }, seen: { overflow: 'hidden' }, until: { position: 'absolute', width: 2, backgroundColor: c.ink }, point: { position: 'absolute', width: 18, height: 18, borderRadius: 9, borderWidth: 4, borderColor: c.ink, backgroundColor: c.sun },
  word: { position: 'absolute', color: c.ink }, over: { backgroundColor: `${c.ground}d9`, paddingHorizontal: 3 }, end: { textAlign: 'right' }, on: { fontFamily: FONT.strong, textShadowColor: c.ground, textShadowRadius: 4 }, // the line behind the words of a moment that is over stays to be seen
  tag: { position: 'absolute', top: FLOOR + 5, width: TAG, alignItems: 'center', backgroundColor: c.ink }, time: { color: c.sun },
  scrub: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: SPACE[3], minHeight: 48 }, rail: { height: SIZE.tap, justifyContent: 'center' }, track: { height: 6, borderRadius: 3, backgroundColor: c.ink },
  scale: { marginStart: 30 }, step: { left: -30, width: 24, color: c.soft, textAlign: 'right' },
  thumb: { position: 'absolute', width: 30, height: 30, borderRadius: 15, borderWidth: 6, borderColor: c.ink, backgroundColor: c.sun }, side: { flexGrow: 1, flexDirection: 'row', justifyContent: 'flex-end' },
}));

type Lines = Record<string, number>;
type Points = [number, number][];
type Drawing = { most: number; marks: number[]; left: Points; scope: Points; unproven: Points };
/** The way that a plan drew. */
export type Drawn = { id: 'first' | 'new'; at: number; of: number; left: number; ends: number };
export type Scaled = { up?: boolean; scale?: boolean; plans?: Drawn[]; shade?: number; grows?: number };
type Props = { course: Course; at: number; now: number; unit: 'point' | 'ticket'; when: Course['when']; ongo(at: number): void; onrest(): void; onopen?(): void; side?: ReactNode } & Scaled;
const NO_PLANS: Drawn[] = [];
export function Burn({ course, at, now, unit, when, ongo, onrest, onopen, side, up = false, scale = false, plans = NO_PLANS, shade = 0, grows = 0 }: Props) {
  const s = useStyles(), [wide, setWide] = useState(0);
  const begin = course.at[0], end = Math.max(now, course.at[course.many - 1]), span = Math.max(end - begin, 60_000);
  // One scale for what was and for what comes. The past makes room for the end of the project, but never more than half.
  const ahead = when && when.safe > end ? when : null;
  const far = Math.max(0, ahead?.safe ?? 0, ...plans.map((p) => p.ends)); // so far goes what is to come
  const width = Math.floor(Math.max(60, wide / 2, Math.min(wide - RIGHT, grows ? wide * 0.7 : wide, far > end ? (wide - SAFE) / (1 + (far - end) / span) : wide)));
  const comes = (t: number) => (Math.max(0, t - begin) / span) * width, x = (t: number) => Math.min(comes(t), width);
  const likely = ahead ? comes(ahead.likely) : 0, safe = ahead ? comes(ahead.safe) : 0;
  const flag = ahead && (safe - likely < LIKELY || likely > wide - LIKELY) ? 28 : 12; // its word has no room beside the other, so it stands over it
  const made = (up ? climbing : drawing)(course, end, width) as Drawing, scoped = up || !scale; // made once, and kept with the course. scoped: with the line for all that there is to do
  const most = scoped ? made.most : Math.max(1, ...made.left.map(([, n]) => n), ...plans.map((p) => p.left)), y = (n: number) => FLOOR - (n / most) * (FLOOR - TOP);
  const is = useMemo(() => ({ ...made, most }), [made, most]), grid = scale ? steps(most) : [], line = scale ? s.c.burn : s.c.ink, ground = scale ? s.c.tint : s.c.ground;

  const place = momentAt(course, at), lines = linesAt(course, place) as Lines, px = at ? x(at) : width, py = y(up ? lines.proven : lines.left);
  const aim = up ? y(course.lines.scope[course.many - 1]) : FLOOR, then = plans.filter((p) => p.ends && (!at || p.at <= at)); // aim: there it ends
  // The words beside the point stand over the way that comes, and over the words of its end. In the past they stand under
  // the point where the dotted line is in their way.
  const beside = Math.min(py - 4, FLOOR - (ahead && !at ? flag + 20 : 4)), low = !!at && scoped && py - y(lines.scope) < 40 && px > width - 130 && lines.scope > lines.left;
  const tag = Math.min(Math.max(0, px - TAG / 2), Math.max(0, wide - TAG));
  const until = Math.min(Math.max(far, end), begin + (span * (wide - WORD)) / width); // the word of a time stands to the right of it
  const ticks = useMemo(() => ticksOfTime(begin, until, Math.max(2, Math.floor(comes(until) / 74))) as { at: number; says: 'hour' | 'day' | 'date' | 'month' }[], [begin, Math.floor(until / 60_000), width]);

  const ways = useMemo(() => waysOf(is, width, wide, ticks.map((t) => comes(t.at)), up, scoped), [is, width, wide, ticks, up, scoped]);
  // The words for all that there was stand over the highest that the line is under them.
  const over = useMemo(() => { const near = is.scope.findLastIndex(([at]) => at <= width - 144); return Math.max(...is.scope.slice(Math.max(0, near)).map(([, n]) => n)); }, [is, width]);

  // The finger keeps the newest of these without a new gesture for each picture. A phone tells of a finger more often than it draws.
  const live = useRef({ goes: (_: number) => {}, rests: () => {}, taps: (_: number) => {} }), next = useRef({ p: 0, frame: 0 }).current;
  const shows = (p: number) => ongo(p >= width - REACH ? 0 : begin + (Math.max(0, p) / width) * span);
  live.current.goes = (p) => { next.p = p; next.frame ||= requestAnimationFrame(() => { next.frame = 0; shows(next.p); }); };
  live.current.rests = () => { if (next.frame) { cancelAnimationFrame(next.frame); next.frame = 0; shows(next.p); } onrest(); };
  live.current.taps = (p) => { if (onopen) return onopen(); live.current.goes(p); live.current.rests(); };
  useEffect(() => () => { cancelAnimationFrame(next.frame); }, []);
  const hand = useMemo(() => {
    const goes = (e: { x: number }) => live.current.goes(e.x), rests = () => live.current.rests();
    // A finger can also want to move the page up, so it has to go sideways first.
    const drag = Gesture.Pan().runOnJS(true).activeOffsetX([-5, 5]).failOffsetY([-12, 12]).onStart(goes).onUpdate(goes).onFinalize(rests);
    return Gesture.Race(drag, Gesture.Tap().runOnJS(true).onEnd((e, whole) => { if (whole) live.current.taps(e.x); })); // a tap that becomes a drag is no rest
  }, []);
  const rail = useMemo(() => Gesture.Pan().runOnJS(true).minDistance(0).activeOffsetX([-2, 2]).failOffsetY([-16, 16]).onUpdate((e) => live.current.goes(e.x)).onFinalize(() => live.current.rests()), []);

  function step(e: AccessibilityActionEvent) {
    const t = at || end, on = e.nativeEvent.actionName === 'increment', i = momentAt(course, t);
    const to = on ? course.at[i + 1] ?? 0 : course.at[at && course.at[i] < t ? i : Math.max(0, i - 1)];
    ongo(to >= end ? 0 : to);
    onrest();
  }
  return (
    <View style={scale && s.scale} onLayout={(e) => setWide(Math.round(e.nativeEvent.layout.width))}>
      <GestureDetector gesture={hand}>
        <View style={{ height: HIGH }} role="img" aria-label={state.burn(lines, unit, begin, !at && ahead, up)} testID="burn">
          {wide ? (
            <>
              {scale ? <Ground grid={grid.map(y)} from={shade ? x(shade) : -1} to={px} wide={wide} c={s.c} /> : null}
              {grid.map((n) => <Text key={n} of="tiny" numberOfLines={1} maxFontSizeMultiplier={MOST_LETTERS} style={[s.word, s.step, { top: y(n) - 9 }]}>{state.number(n)}</Text>)}
              <Whole ways={ways} wide={wide} line={line} />
              <View style={[s.layer, s.seen, { width: Math.max(0, px) }]}><Until ways={ways} wide={wide} line={line} ground={ground} thin={scale} /></View>
              {ahead && !at ? (
                <>
                  <View style={[s.layer, { width: wide }]} testID="end"><Way from={`${width} ${py.toFixed(1)}`} likely={Math.round(likely)} safe={Math.round(safe)} aim={aim} flag={up ? -flag : flag} wide={wide} line={line} c={s.c} /></View>
                  {likely < wide - 4 ? <Text of="tiny" maxFontSizeMultiplier={MOST_LETTERS} style={[s.word, s.on, likely > wide - LIKELY ? { right: 0 } : { left: likely + 5 }, up ? { top: aim + flag + 1 } : { bottom: FOOT + flag + 1 }]}>{state.likely}</Text> : null}
                  {safe < wide - 4 ? <Text of="tiny" maxFontSizeMultiplier={MOST_LETTERS} style={[s.word, s.on, safe > wide - SAFE ? { right: 0 } : { left: safe + 5 }, up ? { top: aim + 13 } : { bottom: FOOT + 13 }]}>{state.safe}</Text> : null}
                </>
              ) : null}
              {(grows && !at && !up) || then.length ? <Plans wide={wide} c={s.c} grows={grows && !at && !up ? `M${width} ${py.toFixed(1)}L${wide} ${Math.max(6, y(lines.left + (grows * span * (wide - width)) / width)).toFixed(1)}` : ''}
                plans={then.map((p) => ({ id: p.id, from: `${comes(p.at).toFixed(1)} ${y(up ? p.of - p.left : p.left).toFixed(1)}`, x: comes(p.ends), y: up ? y(p.of) : FLOOR }))} /> : null}
              <Axis ways={ways} wide={wide} c={s.c} />
              <View style={[s.until, { left: px - 1, top: py, height: FLOOR - py }]} /><View style={[s.point, { left: px - 9, top: py - 9 }]} />
              {ticks.map((t) => (at && comes(t.at) + 56 > tag && comes(t.at) < tag + TAG ? null : <Text key={t.at} of="tiny" maxFontSizeMultiplier={MOST_LETTERS} style={[s.word, { left: comes(t.at) + 4, top: FLOOR + 3 }]}>{state[t.says](t.at)}</Text>))}
              {scoped ? <Text of="tiny" maxFontSizeMultiplier={MOST_LETTERS} style={[s.word, s.end, { right: wide - width + 14, top: Math.max(0, y(over) - 26) }]}>{state.inAll(course.lines.scope[course.many - 1], unit)}</Text> : null}
              {at ? <View style={[s.tag, { left: tag }]}><Text of="tiny" maxFontSizeMultiplier={MOST_LETTERS} style={s.time}>{state.when(at)}</Text></View> : null}
              <View style={[s.word, at ? s.over : null, { left: Math.min(px + 13, wide - RIGHT + 13) - (at ? 3 : 0) }, low ? { top: py + 6 } : { bottom: HIGH - beside }]}>
                <Text of="name" maxFontSizeMultiplier={MOST_LETTERS}>{up ? state.isDone(lines.proven) : state.isLeft(lines.left)}</Text>
                {lines.built ? <Text of="tiny" maxFontSizeMultiplier={MOST_LETTERS}>{state.waits(lines.built)}</Text> : null}
              </View>
            </>
          ) : null}
        </View>
      </GestureDetector>
      <View style={s.scrub}>
        <GestureDetector gesture={rail}>
          <View style={[s.rail, { width }]} accessible role="slider" aria-label={state.slider} aria-valuetext={state.atMoment(at, lines, unit)} testID="burn-slider"
            aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round((px / width) * 100)} accessibilityActions={[{ name: 'increment' }, { name: 'decrement' }]} onAccessibilityAction={step}>
            <View style={s.track} /><View style={[s.thumb, { left: px - 15 }]} />
          </View>
        </GestureDetector>
        <View style={s.side}>{side}</View>
      </View>
    </View>
  );
}

// The lines are made and drawn once for a width. While the point moves, only the window over them and the point change.
type Ways = ReturnType<typeof waysOf>;
function waysOf(is: Drawing, width: number, wide: number, ticks: number[], up: boolean, scoped: boolean) {
  const y = (n: number) => (FLOOR - (n / is.most) * (FLOOR - TOP)).toFixed(1), under = (path: string) => `${path}V${FLOOR}H0Z`;
  const way = (points: Points) => points.map(([at, n], i) => (i ? `H${at}V${y(n)}` : `M${at} ${y(n)}`)).join('') + `H${width}`, line = way(is.left);
  const other = way(is.unproven); // what waits for its proof lies between the two
  return { line, rest: under(line), area: under(up ? other : line), bare: under(up ? line : other), scope: scoped ? way(is.scope) : '', marks: is.marks.map((at) => `M${at} ${FLOOR}h0`).join(''), axis: `M0 ${FLOOR}H${wide}${ticks.map((at) => `M${at.toFixed(1)} ${FLOOR}v14`).join('')}` };
}
type Layer = { ways: Ways; wide: number; c: Look };
const LAYER = { position: 'absolute', left: 0, top: 0 } as const;
/** All of the line, faint. */
const Whole = memo(function Whole({ ways, wide, line }: { ways: Ways; wide: number; line: string }) {
  return <Svg width={wide} height={HIGH} style={LAYER} pointerEvents="none"><Path d={ways.rest} fill={line} opacity={0.09} /><Path d={ways.line} stroke={line} strokeWidth={4} fill="none" opacity={0.4} /></Svg>;
});
/** The line as it is seen until the moment. */
const Until = memo(function Until({ ways, wide, line, ground, thin }: { ways: Ways; wide: number; line: string; ground: string; thin: boolean }) {
  const id = useId().replace(/\W/g, '');
  return (
    <Svg width={wide} height={HIGH} style={LAYER} pointerEvents="none">
      <Defs><Pattern id={id} width={7} height={7} patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><Rect width={2.6} height={7} fill={line} /></Pattern></Defs>
      <Path d={ways.area} fill={line} opacity={0.22} /><Path d={ways.area} fill={`url(#${id})`} opacity={0.55} />
      <Path d={ways.bare} fill={ground} /><Path d={ways.bare} fill={line} opacity={0.22} />
      <Path d={ways.line} stroke={line} strokeWidth={thin ? 3 : 4} fill="none" />
    </Svg>
  );
});
/** What lies under it: the lines of the scale, and the time that one looks at. */
const Ground = memo(function Ground({ grid, from, to, wide, c }: { grid: number[]; from: number; to: number; wide: number; c: Look }) {
  return (
    <Svg width={wide} height={HIGH} style={LAYER} pointerEvents="none" testID="ground">
      {grid.map((at) => <Path key={at} d={`M0 ${at.toFixed(1)}H${wide}`} stroke={c.line} />)}
      {from >= 0 ? <Rect x={Math.max(0, Math.min(from, to - 3))} y={TOP - 8} width={Math.max(3, to - from)} height={FLOOR - TOP + 8} fill={c.burn} opacity={0.18} /> : null}
    </Svg>
  );
});
/** The way that each plan drew when it was made, and where it goes when nothing ends. */
function Plans({ plans, grows, wide, c }: { plans: { id: string; from: string; x: number; y: number }[]; grows: string; wide: number; c: Look }) {
  return (
    <Svg width={wide} height={HIGH} style={LAYER} pointerEvents="none" testID="plans">
      {grows ? <Path d={grows} stroke={c.red} strokeWidth={2.5} strokeDasharray="2 5" fill="none" /> : null}
      {plans.map((p) => <Path key={p.id} d={`M${p.from}L${p.x.toFixed(1)} ${p.y.toFixed(1)}`} stroke={p.id === 'new' ? c.ink : c.soft} strokeWidth={p.id === 'new' ? 2.2 : 1.4} strokeDasharray={p.id === 'new' ? '8 4' : undefined} fill="none" />)}
      {plans.map((p) => <Circle key={p.id} cx={p.x} cy={p.y} r={4} fill={c.ground} stroke={c.ink} strokeWidth={1.8} />)}
    </Svg>
  );
}
/** From now to the likely end, and to the safe one. */
const Way = memo(function Way({ from, likely, safe, aim, flag, wide, line, c }: { from: string; likely: number; safe: number; aim: number; flag: number; wide: number; line: string; c: Look }) {
  return (
    <Svg width={wide} height={HIGH} style={LAYER} pointerEvents="none">
      <Path d={`M${from}L${likely} ${aim}H${safe}Z`} fill={line} opacity={0.16} />
      <Path d={`M${from}L${likely} ${aim}`} stroke={line} strokeWidth={2.5} strokeDasharray="7 5" fill="none" />
      <Path d={`M${likely} ${aim}v${-flag}M${safe} ${aim}v${flag < 0 ? 12 : -12}`} stroke={c.ink} strokeWidth={2.5} fill="none" />
    </Svg>
  );
});
const Axis = memo(function Axis({ ways, wide, c }: Layer) {
  return (
    <Svg width={wide} height={HIGH} style={LAYER} pointerEvents="none">
      {ways.scope ? <Path d={ways.scope} stroke={c.ink} strokeWidth={2} strokeDasharray="2 5" fill="none" /> : null}
      <Path d={ways.axis} stroke={c.ink} strokeWidth={1.3} fill="none" /><Path d={ways.marks} stroke={c.ink} strokeWidth={6} strokeLinecap="round" />
    </Svg>
  );
});
