// One: what one agent did, made and used, and what is known of it, while it works and after its end. As the page's
// (web/src/components/team/One.svelte, Steps.svelte), but what is known of it stands in Record alone.
//
//   got     what Agenity says of it (past.ts)
//   part    steps, what it did; results, what it made and what it used for it; record, who ordered it, on what it ran and for how long
//   now     how it is while it is there: what it needs, or what it does
import { useRouter } from 'expo-router';
import { useState, type ReactNode } from 'react';
import { Pressable, RefreshControl, ScrollView, View } from 'react-native';
import { partsOf, saysOf, signOf } from '../../../../web/src/lib/agentSteps.js';
import { clockOf, forTime, shortly } from '../../../../web/src/lib/times.js';
import a from '../../../../web/src/words/agents.js';
import t from '../../../../web/src/words/team.js';
import type { Now } from '../agents';
import type { Did, Step } from '../past';
import type { Read } from '../reads';
import { useCalled, type Chat } from '../store';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import home from '../words/home.js';
import { Bar } from './Bar';
import { Button } from './Button';
import { Empty } from './Empty';
import { Icon, type Sign } from './Icon';
import { Row, Rows } from './Row';
import { B, Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

const useStyles = styles((c) => ({
  all: { paddingHorizontal: SIZE.side, paddingTop: SPACE[2], paddingBottom: SPACE[5], gap: SPACE[3] }, state: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, grow: { flexShrink: 1 }, red: { color: c.red },
  dot: { width: 10, height: 10, borderRadius: 5, borderWidth: 2, borderColor: c.edge }, works: { backgroundColor: c.sea, borderColor: c.sea }, link: { minHeight: SIZE.tap, justifyContent: 'center', marginVertical: -SPACE[2] }, under: { textDecorationLine: 'underline' },
  part: { gap: SPACE[1] }, step: { flexDirection: 'row', gap: SPACE[2], paddingVertical: 5 }, sign: { width: 28, height: 28, borderRadius: ROUND['round-s'], backgroundColor: c.tint, alignItems: 'center', justifyContent: 'center' }, words: { flex: 1, minHeight: 28, justifyContent: 'center' },
  fact: { minHeight: 36, flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', columnGap: SPACE[3], paddingVertical: SPACE[2], borderBottomWidth: 1, borderBottomColor: c.line },
}));
export type Part = 'steps' | 'results' | 'record';
const o = t.one, SHOWN = 4, IN_PART = 8;

export function One({ got, part, now }: { got: Read<Did> & { again(): Promise<void> }; part: Part; now?: Now }) {
  const s = useStyles(), router = useRouter(), called = useCalled(), [pulls, pull] = useState(false), is = got.is?.agent;
  const how = now ? now.needs || now.says : is ? [(t.how as Record<string, string>)[is.how ?? ''] ?? t.how.ended, is.says && is.how !== 'done' ? is.says : ''].filter(Boolean).join(': ') : '';
  const team = is && is.team !== 'default' ? is.team : '', toTicket = (number?: number) => (team && number ? () => router.push({ pathname: '/ticket', params: { team, number } }) : undefined);
  const inside = (): ReactNode => {
    if (!got.is || !is) return got.status === 404 ? <Empty title={o.gone}>{o.goneWhy}</Empty> : got.trouble ? <Trouble title={o.not} why={got.trouble} onagain={got.again} /> : <Waiting what={o.the} rows={5} />;
    if (part === 'record') return <Record got={got.is} />;
    if (is.theirs) return <Text soft>{is.theirs}</Text>;
    if (part === 'steps') return is.silent ? <Empty title={t.noStep}>{o.silent}</Empty> : got.is.steps.length ? <Steps steps={got.is.steps.map((one) => (one.by ? { ...one, by: called(one.by) } : one))} until={is.ended} left={got.is.left} /> : <Empty title={t.noStep}>{is.ended ? undefined : t.noStepsWhy}</Empty>;
    const { made } = got.is, used = [...got.is.called].sort((x, y) => y.count - x.count), things = o.things as Record<string, string>;
    return (
      <>
        {made.length ? <><Text of="strong" role="heading">{o.made(made.length)}</Text><Rows label={o.made(made.length)}>{made.map((m, i) => <Row key={i} title={o.thing(m)} more={[things[m.of], o.changed(m), clockOf(m.at)].filter(Boolean).join(' · ')} onPress={toTicket(m.ticket)} testID="made" />)}</Rows></>
          : <Empty title={is.ended ? o.madeNoneEnd : o.madeNone} />}
        <Text of="strong" role="heading">{a.tools}</Text>
        {used.length ? <View>{used.map((c, i) => <Bar key={i} label={c.title} part={c.count / used[0].count} says={o.times(c.count)} more={[things[c.of], c.failed ? o.failed(c.failed) : ''].filter(Boolean).join(' · ')} />)}</View> : <Text soft>{is.ended ? o.calledNoneEnd : o.calledNone}</Text>}
      </>
    );
  };
  return (
    <ScrollView style={{ flex: 1 }} contentInsetAdjustmentBehavior="never" keyboardShouldPersistTaps="handled" contentContainerStyle={s.all} testID="one-agent" refreshControl={<RefreshControl refreshing={pulls} tintColor={s.c.ink} onRefresh={async () => { pull(true); await got.again(); pull(false); }} />}>
      {how ? <View style={s.state}><View style={[s.dot, (now?.works || (!now && is?.how === 'done')) && s.works]} /><Text of="small" soft={!now?.needs} style={[s.grow, now?.needs && s.red]}><B>{how}</B></Text></View> : null}
      {part === 'record' ? null : is?.tickets.slice(0, 3).map((ticket) => <Pressable key={ticket.number} role="link" disabled={!team} style={s.link} onPress={toTicket(ticket.number)}><Text style={team && s.under}>{`${home.ticket(ticket.number)} ${ticket.title ?? ''}`}</Text></Pressable>)}
      {inside()}
      {got.is && got.trouble ? <Text of="small" role="status" style={s.red}>{`${o.not}. ${got.trouble}`}</Text> : null}
    </ScrollView>
  );
}

/** What it did, under what it was told each time: the newest part first, and in each part one after the other. */
function Steps({ steps, until, left }: { steps: Step[]; until?: string; left: number }) {
  const s = useStyles(), [most, show] = useState(SHOWN), [whole, open] = useState<Record<number, boolean>>({});
  const parts = (partsOf(steps, until) as unknown as { told: Step | null; steps: Step[]; key: number; took: number }[]).reverse();
  return (
    <>
      {parts.slice(0, most).map((p, i) => {
        const told = p.told ? saysOf(p.told) : null, cut = whole[p.key] ? 0 : Math.max(0, p.steps.length - IN_PART);
        return (
          <View key={p.key} style={s.part} role="group" aria-label={told?.title ?? o.alone} testID="part-of-steps">
            <View><Text of="strong" role="heading" numberOfLines={4}>{told?.title ?? o.alone}</Text><Text of="tiny" soft>{[told?.more, clockOf((p.told ?? p.steps[0])?.at), p.took >= 60 ? forTime(p.took) : ''].filter(Boolean).join(' · ')}</Text></View>
            {cut > 1 ? <Button onPress={() => open({ ...whole, [p.key]: true })}>{o.earlier(cut)}</Button> : null}
            <View role="list" aria-label={t.steps}>{(cut > 1 ? p.steps.slice(cut) : p.steps).map((one) => <OneStep key={one.n} step={one} />)}</View>
            {!p.steps.length && !i && !until ? <Text of="small" soft>{t.noStep}</Text> : null}
          </View>
        );
      })}
      {parts.length > most ? <Button onPress={() => show(most + 10)}>{o.parts(Math.min(10, parts.length - most))}</Button> : null}
      {left ? <Text of="small" soft>{o.left(left)}</Text> : null}
    </>
  );
}
function OneStep({ step }: { step: Step }) {
  const s = useStyles(), says = saysOf(step), more = says.thinks ? [t.thought, says.more].filter(Boolean).join(' · ') : says.more, red = says.wrong || says.needs;
  return (
    <View role="listitem" style={s.step} testID="step">
      <View style={s.sign}><Icon name={signOf(step) as Sign} size={18} color={s.c.ink} /></View>
      <View style={s.words}><Text of="small" numberOfLines={3}>{says.thinks ? says.title : <B>{says.title}</B>}</Text>{more ? <Text of="tiny" soft={!red} style={red && s.red} numberOfLines={2}>{more}</Text> : null}</View>
      <Text of="tiny" soft>{clockOf(step.at)}</Text>
    </View>
  );
}

type Fact = [name: string, says: string | undefined];
function Facts({ of }: { of: Fact[] }) {
  const s = useStyles();
  return <View role="list" aria-label={a.tabs.record}>{of.filter(([, says]) => says).map(([name, says]) => <View key={name} role="listitem" style={s.fact} testID="known"><Text of="small" soft>{name}</Text><Text of="small" style={s.grow}><B>{says}</B></Text></View>)}</View>;
}
function Record({ got: { agent: is } }: { got: Did }) {
  const s = useStyles(), router = useRouter(), called = useCalled(), to = (id: string) => () => router.push({ pathname: '/agent/[id]', params: { id, part: 'record' } });
  const took = forTime((+new Date(is.ended ?? Date.now()) - +new Date(is.began)) / 1000);
  return (
    <>
      <Facts of={[
        [o.by, is.by_agent ? called(is.by_agent) : is.by || o.you], [o.program, [is.program_name || is.program, is.model].filter(Boolean).join(' · ')], [o.on, is.account_of === undefined ? '' : is.account_of ? o.ofAnother(is.account_of) : o.yours],
        [o.where, is.where], [is.ended ? o.took : o.worked, took], [o.ended, is.ended && clockOf(is.ended)], [o.tokens, is.tokens ? shortly(is.tokens) : ''], [o.tickets, is.tickets.map((ticket) => home.ticket(ticket.number)).join(', ')],
      ]} />
      {is.from || is.next ? <Rows label={o.from}>{is.from ? <Row title={o.before} more={o.from} onPress={to(is.from)} /> : null}{is.next ? <Row title={o.after} more={o.next} onPress={to(is.next)} /> : null}</Rows> : null}
      <View style={s.part}><Text of="strong" role="heading">{a.raw}</Text><Text of="small" soft>{is.raw ? w.agents.rawThere : o.rawNone}</Text></View>
    </>
  );
}
/** What is known of Agenity itself: on what it runs. */
export function Itself({ c }: { c: Chat }) {
  const s = useStyles();
  return <ScrollView style={{ flex: 1 }} contentContainerStyle={s.all} testID="one-agent"><Facts of={[[o.program, [c.program, c.model].filter(Boolean).join(' · ')], [o.on, c.account]]} /><Text of="small" soft>{w.agents.itselfOn}</Text></ScrollView>;
}
