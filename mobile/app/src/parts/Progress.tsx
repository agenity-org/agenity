// Progress: how far the work is, each number with its whole (docs/adr/0066). Of all projects one under the other, and of one with its
// burn-down, its sprint and what was finished. As the page's (web/src/components/home: Band, Portfolio, OneProject).
import { useRouter } from 'expo-router';
import { useEffect, useState } from 'react';
import { Pressable, View } from 'react-native';
import { toneOf } from '../../../../web/src/lib/numbers.js';
import home from '../../../../web/src/words/home.js';
import state from '../../../../web/src/words/state.js';
import { take } from '../filter';
import type { Its, Moved, Numbers, Span } from '../numbers';
import { whenWas } from '../said';
import { useCalled } from '../store';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import t from '../words/home.js';
import { Bar } from './Bar';
import { Bars } from './Bars';
import type { Drawn } from './Burn';
import { Button } from './Button';
import { Columns, Legend, Mini, SprintLine } from './Charts';
import { Hero } from './Hero';
import { KindSign } from './KindSign';
import { Panel, type Tone } from './Panel';
import { Part } from './Part';
import { ProjectMark } from './ProjectMark';
import { Row, Rows } from './Row';
import { Tabs } from './Tabs';
import { B, Text } from './Text';
import { Velocity } from './Velocity';

const n = home.numbers, FEW = 6, MORE = 24, tone = (end: Its['end']) => (end ? toneOf(end) : '') as Tone;
const useStyles = styles((c) => ({
  band: { marginTop: SPACE[2], gap: SPACE[1] }, says: { marginHorizontal: SIZE.side }, good: { color: c.good }, late: { color: c.warn }, bad: { color: c.red },
  large: { marginHorizontal: SIZE.side, marginTop: SPACE[3], borderRadius: ROUND.round, overflow: 'hidden' }, ways: { marginHorizontal: -SIZE.side }, verdict: { minHeight: 24 }, foot: { gap: SPACE[1] }, waits: { opacity: 0 },
  one: { marginHorizontal: SIZE.side, marginTop: SPACE[3], padding: SPACE[3], gap: SPACE[2], borderRadius: ROUND.round, backgroundColor: c.tint }, pressed: { opacity: 0.6 }, head: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'space-between', columnGap: SPACE[3] },
  name: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, left: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', columnGap: SPACE[3] }, mini: { flexGrow: 1, flexBasis: 140 }, pair: { flexDirection: 'row', flexWrap: 'wrap', justifyContent: 'space-between', columnGap: SPACE[3] }, more: { alignItems: 'flex-start' },
}));

/** What was done and what came in since a moment that the person chooses, and how much more or less is left by it. */
export function Band({ got, sum, span, spans, onspan }: { got: Numbers; sum: Its | null; span: Span; spans: Span[]; onspan(id: Span): void }) {
  const s = useStyles(), moved = sum?.moved?.[span], first = span === 'visit' && got.first_visit, when = got.since[span] ? whenWas(got.since[span], Date.parse(got.now), true) : '';
  const names: Record<string, string> = got.past ? n.spansThen : got.first_visit ? { ...n.spans, visit: n.spans.first } : n.spans, since = got.past ? (n.fromThen as Record<string, string>)[span] : first ? n.from.first(when) : n.from[span](when);
  const also = moved ? n.also(moved, sum!.unit) : '', numbers = moved ? [n.done(moved.done, sum!.unit), n.came(moved.came), n.change(moved.left)] : [];
  return (
    <View style={s.band} testID="band">
      <Tabs label={n.since} options={spans.map((id) => ({ id, label: names[id] }))} value={span} onchange={onspan} />
      <Text style={s.says} aria-live="polite">{numbers.map(([many, what], i) => <Text key={what}><B style={i === 2 && moved!.left ? (moved!.left < 0 ? s.good : s.late) : undefined}>{many}</B>{` ${what}${i < 2 ? ', ' : ' '}`}</Text>)}<Text of="small" soft>{since}</Text></Text>
      {also ? <Text of="small" soft style={s.says}>{also}</Text> : null}
    </View>
  );
}

/** Each project in few lines. A tap shows it alone. */
export function Portfolio({ got, span }: { got: Numbers; span: Span }) {
  const s = useStyles(), now = Date.parse(got.now), shade = Date.parse(got.since[span]) || 0, since = got.past ? (n.spansThen as Record<string, string>)[span] : n.sinceColumn[span](whenWas(got.since[span], now, true));
  const one = (p: Its, name: string) => {
    const moved = p.moved?.[span], [main, beside] = name && p.end ? n.end(p.end) : ['', ''], v = p.velocity, label = name ? t.called(name) : n.together;
    const sprint = !name ? '' : [p.sprint ? n.of(p.sprint.proven, p.sprint.of) : v?.days ? '' : n.noSprint, v?.last?.length ? [n.pace(v), (n.trend as Record<string, string>)[v.trend ?? '']].filter(Boolean).join(', ') : ''].filter(Boolean).join(' · ');
    const inside = (
      <>
        <View style={s.head}>
          <View style={s.name}>{name ? <ProjectMark name={name} /> : null}<Text of="name">{label}</Text></View>
          {main ? <View><Text of="strong" style={p.end!.is === 'grows' && s.bad}>{main}</Text>{beside ? <Text of="small" soft={!tone(p.end)} style={tone(p.end) && s[tone(p.end) as 'good']}>{beside}</Text> : null}</View> : null}
        </View>
        {p.as_of ? <Text of="small" soft>{n.notNew(whenWas(p.as_of, now, true))}</Text> : null}
        {p.trouble ? <Text>{(n.trouble as Record<string, string>)[p.trouble]}</Text> : (
          <>
            <View style={s.left}><Text><B>{state.number(p.left)}</B>{` ${n.unitOf(p.left, p.unit)} ${n.lines.left}`}</Text>{p.line ? <View style={s.mini}><Mini line={p.line} since={shade} end={p.end} label={n.mini(p.line, p.unit)} /></View> : null}</View>
            <Bar label={n.columns.done} part={p.of ? p.done / p.of : 0} says={`${n.of(p.done, p.of)}, ${n.part(p.done, p.of)}`} />
            {moved ? <View style={s.pair}><Text of="small" soft>{since}</Text><Text of="small"><B>{n.nDone(moved.done)}</B>, <Text of="small" style={moved.came > moved.done && s.late}>{n.nCame(moved.came)}</Text></Text></View> : null}
            {sprint ? <View style={s.pair}><Text of="small" soft>{n.columns.sprint}</Text><Text of="small">{sprint}</Text></View> : null}
          </>
        )}
      </>
    );
    return <View key={name} role="listitem">{name ? <Pressable role="button" testID="project-row" onPress={() => take(name)} style={({ pressed }) => [s.one, pressed && s.pressed]}>{inside}</Pressable> : <View style={s.one} testID="together">{inside}</View>}</View>;
  };
  return (
    <View role="list" aria-label={n.table} testID="portfolio">
      {got.projects.map((p) => one(p, p.name))}
      {got.together ? one(got.together, '') : null}
      {got.together && got.without ? <Part><Text of="small" soft>{n.without(got.without)}</Text></Part> : null}
    </View>
  );
}

/** One project: its picture, and under it what the picture does not say. bare: there is nothing to count yet. */
export function OneProject({ got, p, span, bare, waits, onticket }: { got: Numbers; p: Its; span: Span; bare: boolean; waits: boolean; onticket(number: number): void }) {
  const s = useStyles(), router = useRouter(), [up, setUp] = useState(false), plans = p.plans ?? [], stand = plans.filter((x) => x.state === 'stands'), end = p.end, unit = p.unit;
  const asks = !got.past && plans.some((x) => x.state === 'asked'), refused = asks ? undefined : plans.findLast((x) => x.state === 'refused');
  // The first one, and the one that holds now. Those between them are in the Inbox, where they were answered.
  const drawn = ([['first', stand.find((x) => x.nr === 1)], ['new', stand.findLast((x) => x.nr > 1)]] as const).flatMap(([id, x]): Drawn[] => (x ? [{ id, at: Date.parse(x.at), of: x.of, left: x.left, ends: x.ends ? Date.parse(x.ends) : 0 }] : []));
  const grows = end?.is === 'grows' && end.pace ? Math.max(0, end.pace.left / (Math.max(1, end.pace.hours) * 3_600_000)) : 0;
  const [main, beside] = n.end(end), early = end?.is === 'early', noPlan = p.first_plan && (n.noPlan as unknown as Record<string, (p: object) => string>)[p.first_plan.is]?.(p.first_plan);
  const sprint = p.sprint, ahead = sprint ? sprint.proven - sprint.even : 0, week = p.moved?.week, smaller = !!week && week.left < 0, v = p.velocity;
  const kinds = (p.came?.kinds ?? []).map((k) => { const many = unit === 'tickets' ? k.tickets : k.points; return { id: k.kind, name: (n.kinds as Record<string, string>)[k.kind] ?? k.kind, value: many, says: n.count(many, unit), more: unit === 'tickets' ? '' : n.inTickets(k.tickets) }; });
  const on = tone(end);
  return (
    <View testID="one-project">
      <View style={s.large}>
        <Hero team={p.name} onticket={onticket} tile={{ up, scale: true, plans: drawn, shade: Date.parse(got.since[span]) || 0, grows }}
          top={<View><View style={s.ways}><Tabs label={n.ways} options={(['down', 'up'] as const).map((id) => ({ id, label: n.way[id] }))} value={up ? 'up' : 'down'} onchange={(id) => setUp(id === 'up')} /></View>
            <Text of="strong" testID="verdict" style={[s.verdict, on && s[on]]}>{end && !early && !waits ? (end.is === 'date' ? beside : main) || main : ''}</Text></View>}
          foot={<View style={[s.foot, waits && s.waits]}>
            <Legend of={[
              { id: 'left', name: up ? n.lines.done : n.lines.left, look: 'left' }, ...(up ? [{ id: 'all', name: n.lines.all, look: 'all' as const }] : []), ...(end?.is === 'date' ? [{ id: 'likely', name: n.lines.likely, says: n.short(end.likely), look: 'likely' as const }] : []),
              ...drawn.map((x) => ({ id: x.id, name: n.lines[x.id], says: x.ends ? n.short(x.ends) : n.noDate, look: x.id })), { id: 'span', name: n.lines.span, look: 'span' },
            ]} />
            {grows && end?.pace ? <Text testID="grows-says">{n.grows(end.pace as Required<Moved> & { hours: number }, unit)}</Text> : null}
            {asks ? <View style={s.more}><Text of="strong">{n.asked}</Text><Button onPress={() => router.navigate('/inbox')}>{n.toInbox}</Button></View> : refused ? <Text>{n.refused(refused.at)}</Text> : null}
            {noPlan ? <Text>{noPlan}</Text> : null}
          </View>} />
      </View>
      {bare ? null : (
        <>
          <Panel title={sprint ? n.sprint(sprint.until) : n.sprintNone} state={sprint ? n.sprintPace(ahead) : ''} tone={ahead < 0 ? 'late' : 'good'} testID="sprint">
            {sprint ? <><SprintLine sprint={sprint} now={Date.parse(got.now)} label={n.sprintLine(sprint, unit)} /><Text>{n.sprintOf(sprint, unit)}</Text></> : <Text>{v?.days ? n.sprintOff : n.sprintWhy}</Text>}
          </Panel>
          <Velocity p={p} />
          <Panel title={n.shrinks} state={!week || (!week.done && !week.came && !week.left) ? '' : smaller ? n.yes : early ? n.tooEarly : n.no} tone={smaller ? 'good' : !early && week && week.left > 0 ? 'bad' : ''} testID="shrinks">
            {got.days?.length ? <Columns label={n.daysLine} rows={got.days.map((d) => ({ id: d.day, name: n.dayOf(d.day), short: n.dayShort(d.day), values: [d.done, d.came] }))} series={[n.kindsOf.done, n.kindsOf.came]} /> : null}
            {week ? <Text>{week.done || week.came ? n.week(week, unit) : n.still}</Text> : null}
          </Panel>
          <Panel title={n.cameAfter} state={p.came ? n.count(p.came.came, unit) : ''} testID="came">
            {p.came ? <>{kinds.length ? <Bars slim label={n.cameKinds} bars={kinds} /> : <Text>{n.cameNone}</Text>}{stand[0] ? <Text>{n.planWas(stand[0], unit)}</Text> : null}</> : <Text>{n.cameWaits}</Text>}
          </Panel>
          <Finished got={got} span={span} onticket={onticket} />
        </>
      )}
    </View>
  );
}

function Finished({ got, span, onticket }: { got: Numbers; span: Span; onticket(number: number): void }) {
  const s = useStyles(), called = useCalled(), [shown, show] = useState(FEW), now = Date.parse(got.now);
  useEffect(() => show(FEW), [span]);
  const done = (got.finished ?? []).filter((f) => f.in.includes(span)), many = got.many?.[span] ?? done.length, rest = done.length - shown;
  const title = got.past ? (n.finishedThen as Record<string, string>)[span] : span === 'visit' && got.first_visit ? n.finished.first : n.finished[span];
  return (
    <Part title={title} count={many ? n.inTickets(many) : ''} testID="finished">
      {done.length ? <Rows>{done.slice(0, shown).map((f) => <Row key={f.number} lead={<KindSign kind={f.kind} />} title={`#${f.number} ${f.title}`} more={[n.count(f.points, 'points'), f.by ? called(f.by) : '', whenWas(f.at, now, true)].filter(Boolean).join(', ')} onPress={() => onticket(f.number)} />)}</Rows> : <Text soft>{n.finishedNone}</Text>}
      {rest > 0 ? <View style={s.more}><Button onPress={() => show(shown + MORE)}>{n.more(Math.min(MORE, rest))}</Button></View> : many > done.length ? <Text soft>{n.moreNot(many - done.length)}</Text> : null}
    </Part>
  );
}
