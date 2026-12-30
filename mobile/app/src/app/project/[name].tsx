// One project: how far it is, what is in work, who does what, and what it has cost.
import { useFocusEffect, useLocalSearchParams, useRouter } from 'expo-router';
import { useCallback, useMemo, useState } from 'react';
import { Linking, Pressable, RefreshControl, ScrollView, Text, View } from 'react-native';
import { costs } from '../../../../../web/src/lib/progress.js';
import { Bar, Card, Foot, LineNote, Round, Row, Title } from '../../parts/basics';
import { Face } from '../../parts/Face';
import { Head } from '../../parts/Head';
import { Way } from '../../parts/Way';
import { runsOn } from '../../names';
import { loadProgress, loadRaci, titleOf, useApp, type Raci, type Ticket } from '../../store';
import { styles } from '../../theme';
import { COLUMNS, isIn, size, worked } from '../../work';

const useStyles = styles((c) => ({
  all: { paddingBottom: 48 }, goal: { color: c.text, fontSize: 17, lineHeight: 25, marginHorizontal: 16, marginTop: 18 },
  part: { marginHorizontal: 16 }, pad: { padding: 18, gap: 12 },
  big: { color: c.text, fontSize: 34, fontWeight: '700', letterSpacing: -1 }, of: { color: c.quiet, fontSize: 16, fontWeight: '400', letterSpacing: 0 }, says: { color: c.quiet, fontSize: 15, lineHeight: 21 },
  tabs: { paddingHorizontal: 16, gap: 8, paddingBottom: 10 }, tab: { minHeight: 40, borderRadius: 20, paddingHorizontal: 16, justifyContent: 'center', backgroundColor: c.card }, tabOn: { backgroundColor: c.text }, tabText: { color: c.text, fontSize: 15, fontWeight: '600' }, tabTextOn: { color: c.ground },
  ticket: { flexDirection: 'row', gap: 12, paddingHorizontal: 16, paddingVertical: 13 }, line: { borderTopWidth: 1, borderTopColor: c.line }, number: { color: c.link, fontSize: 15, minWidth: 34 }, words: { flex: 1, color: c.text, fontSize: 16, lineHeight: 21 }, points: { color: c.quiet, fontSize: 14 },
  who: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingHorizontal: 16, paddingVertical: 11 }, name: { color: c.text, fontSize: 16, fontWeight: '600' }, model: { color: c.quiet, fontSize: 14, marginTop: 1 },
  role: { paddingHorizontal: 16, paddingVertical: 12, gap: 3 }, roleName: { color: c.text, fontSize: 16, fontWeight: '600' },
}));

const MOST = 6;
export default function Project() {
  const s = useStyles(), router = useRouter();
  const { name } = useLocalSearchParams<{ name: string }>();
  const chats = useApp((a) => a.chats), data = useApp((a) => a.progress[name]), raci = useApp((a) => a.raci[name]);
  const [picked, pick] = useState(''), [whole, setWhole] = useState(false), [pulls, pull] = useState(false);
  const load = useCallback(() => Promise.all([loadProgress(name), loadRaci(name)]), [name]);
  useFocusEffect(useCallback(() => { load(); }, [load]));

  const team = (chats ?? []).filter((c) => c.team === name).sort((a, b) => Number(!!b.lead) - Number(!!a.lead)), lead = team.find((c) => c.lead);
  const p = useMemo(() => worked(data), [data]);
  const spent = useMemo(() => (data?.agents ? costs(data.agents, 0) : null), [data]);
  const columns = COLUMNS.map(([id, title]) => ({ id, title, tickets: (data?.tickets ?? []).filter((t) => isIn(t, id)) })).filter((c) => c.tickets.length);
  const column = columns.find((c) => c.id === picked) ?? columns[0];
  const chat = (to: string) => router.push({ pathname: '/chat/[name]', params: { name: to } });

  return (
    <View style={{ flex: 1 }}>
      <Head title={name} more={`${team.length} ${team.length === 1 ? 'agent' : 'agents'}`} right={lead ? <Round icon="chat" label="Write to the Tech Lead" color={s.c.link} onPress={() => chat(lead.name)} /> : null} />
      <LineNote />
      <ScrollView contentContainerStyle={s.all} refreshControl={<RefreshControl refreshing={pulls} onRefresh={async () => { pull(true); await load(); pull(false); }} />}>
        {raci?.goal ? <Text style={s.goal}>{raci.goal}</Text> : null}
        {p?.all ? (
          <>
            <Title>How far it is</Title>
            <Card style={[s.part, s.pad]}>
              <Text style={s.big}>{p.done}<Text style={s.of}> of {p.all} {p.unit} done</Text></Text>
              <Bar part={p.done / p.all} />
              {p.open ? <Text style={s.says}>{p.pace ? `About ${p.pace < 10 ? Math.round(p.pace * 10) / 10 : Math.round(p.pace)} ${p.unit} in ${/^\d/.test(p.each) ? p.each : `one ${p.each}`}.${p.ends ? ` At this pace it is done around ${new Date(p.ends).toLocaleDateString([], { day: 'numeric', month: 'long' })}.` : ''}` : 'It is too early to say when it is done.'}</Text> : <Text style={s.says}>Everything that is planned is done.</Text>}
              {p.left.length > 1 ? <Way p={p} /> : null}
            </Card>
          </>
        ) : data?.error ? <Foot>{data.error}</Foot> : data ? <Foot>There are no tickets yet. The Tech Lead writes them once the goal is clear.</Foot> : null}

        {column ? (
          <>
            <Title>Tickets</Title>
            <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={s.tabs} role="tablist">
              {columns.map((c) => <Pressable key={c.id} role="tab" aria-selected={c === column} style={[s.tab, c === column && s.tabOn]} onPress={() => { pick(c.id); setWhole(false); }}><Text style={[s.tabText, c === column && s.tabTextOn]}>{c.title} {c.tickets.length}</Text></Pressable>)}
            </ScrollView>
            <Card style={s.part}>
              {column.tickets.slice(0, whole ? undefined : MOST).map((t, i) => <One key={t.number} t={t} first={!i} />)}
              {column.tickets.length > MOST && !whole ? <Row title={`All ${column.tickets.length}`} onPress={() => setWhole(true)} /> : null}
            </Card>
          </>
        ) : null}

        <Title>Team</Title>
        <Card style={s.part}>
          {team.map((c, i) => (
            <Pressable key={c.name} role="button" style={({ pressed }) => [s.who, i > 0 && s.line, pressed && { backgroundColor: s.c.card2 }]} onPress={() => chat(c.name)}>
              <Face of={c} size={40} />
              <View style={{ flex: 1 }}><Text style={s.name}>{titleOf(c)}</Text><Text style={s.model} numberOfLines={1}>{[modelOf(raci, c.name), c.state === 'works' ? 'at work' : c.state === 'stopped' ? 'stopped' : ''].filter(Boolean).join(' · ') || 'waits'}</Text></View>
            </Pressable>
          ))}
          <Row title="Team room" more="What they write each other" onPress={() => router.push({ pathname: '/room/[name]', params: { name } })} />
        </Card>

        {raci?.rows.length ? (
          <>
            <Title>Who does what</Title>
            <Card style={s.part}>{raci.rows.map((r, i) => <View key={r.role} style={[s.role, i > 0 && s.line]}><Text style={s.roleName}>{r.name}</Text><Text style={s.says}>{partsOf(r.parts, raci)}</Text></View>)}</Card>
          </>
        ) : null}
        {spent && (spent.all || spent.tokens) ? (
          <>
            <Title>Cost</Title>
            <Card style={s.part}>
              <Row first title="Paid so far" more={`$${spent.paid.toFixed(2)}`} />
              {spent.worth ? <Row title="Worth on subscriptions" more={`$${spent.worth.toFixed(2)}`} /> : null}
            </Card>
            {spent.worth ? <Foot>What a subscription covers costs you nothing more. The second line says what the same work would have cost by use.</Foot> : null}
          </>
        ) : null}
      </ScrollView>
    </View>
  );
}

const modelOf = (r: Raci | undefined, name: string) => { const w = r?.who.find((x) => x.name === name); return runsOn(w?.model_name || w?.model, w?.program); };
/** A row of the matrix in words: a phone is too narrow for the letters. */
function partsOf(parts: Record<string, string>, raci: Raci) {
  const called = (n: string) => (n === 'person' ? 'you' : n === raci.lead ? 'the Tech Lead' : n);
  const with_ = (letter: string) => Object.keys(parts).filter((n) => parts[n].includes(letter)).map(called);
  const does = with_('R'), last = with_('A'), asked = with_('C'), hears = with_('I');
  const both = does.length === 1 && last.length === 1 && does[0] === last[0];
  const says = [both ? `${does[0]} ${does[0] === 'you' ? 'do it and have' : 'does it and has'} the last word` : does.length ? `${and(does)} ${does.length > 1 || does[0] === 'you' ? 'do' : 'does'} it` : '', !both && last.length ? `${and(last)} ${last.length > 1 || last[0] === 'you' ? 'have' : 'has'} the last word` : '',
    asked.length ? `asked before: ${and(asked)}` : '', hears.length ? `told afterwards: ${and(hears)}` : ''].filter(Boolean).join(', ');
  return says ? says[0].toUpperCase() + says.slice(1) + '.' : '';
}
const and = (all: string[]) => (all.length < 2 ? all.join('') : `${all.slice(0, -1).join(', ')} and ${all.at(-1)}`);

function One({ t, first }: { t: Ticket; first: boolean }) {
  const s = useStyles();
  const web = /^https?:\/\//.test(t.url ?? '');
  return (
    <Pressable role={web ? 'link' : undefined} disabled={!web} testID="ticket" style={({ pressed }) => [s.ticket, !first && s.line, pressed && { backgroundColor: s.c.card2 }]} onPress={() => Linking.openURL(t.url!).catch(() => {})}>
      <Text style={s.number}>#{t.number}</Text><Text style={s.words}>{t.title}</Text>{t.points ? <Text style={s.points}>{size(t.points)}</Text> : null}
    </Pressable>
  );
}
