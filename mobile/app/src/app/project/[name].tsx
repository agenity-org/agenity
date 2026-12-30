// One project: how far it is, what is in work, who does what, and what it has cost.
import { useFocusEffect, useLocalSearchParams, useRouter } from 'expo-router';
import { useCallback, useMemo, useState } from 'react';
import { Linking, Pressable, RefreshControl, ScrollView, View } from 'react-native';
import { costs } from '../../../../../web/src/lib/progress.js';
import { Bar } from '../../parts/Bar';
import { Button } from '../../parts/Button';
import { Empty } from '../../parts/Empty';
import { Face } from '../../parts/Face';
import { Group } from '../../parts/Group';
import { Head } from '../../parts/Head';
import { LineNote } from '../../parts/LineNote';
import { Row, Rows } from '../../parts/Row';
import { Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { Way } from '../../parts/Way';
import { runsOn } from '../../names';
import { loadProgress, loadRaci, titleOf, useApp, type Raci, type Ticket } from '../../store';
import { SIZE, SPACE, styles } from '../../theme';
import { does, w } from '../../words';
import { COLUMNS, isIn, size, worked } from '../../work';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.ground }, all: { paddingBottom: SPACE[6] }, goal: { marginHorizontal: SIZE.side, marginTop: SPACE[4] },
  tabs: { gap: SPACE[2], paddingBottom: SPACE[2] }, tab: { minHeight: SIZE.tap, paddingHorizontal: SPACE[3], justifyContent: 'center', borderWidth: SIZE.stroke, borderColor: c.ink }, tabOn: { backgroundColor: c.ink }, onWords: { color: c.ground },
}));

const MOST = 6;
export default function Project() {
  const s = useStyles(), router = useRouter();
  const { name } = useLocalSearchParams<{ name: string }>();
  const chats = useApp((a) => a.chats), data = useApp((a) => a.progress[name]), raci = useApp((a) => a.raci[name]), up = useApp((a) => a.line.state === 'up');
  const [picked, pick] = useState(''), [whole, setWhole] = useState(false), [pulls, pull] = useState(false);
  const load = useCallback(() => Promise.all([loadProgress(name), loadRaci(name)]), [name]);
  useFocusEffect(useCallback(() => { load(); }, [load, up])); // also when the line comes later than the screen

  const team = (chats ?? []).filter((c) => c.team === name).sort((a, b) => Number(!!b.lead) - Number(!!a.lead)), lead = team.find((c) => c.lead);
  const p = useMemo(() => worked(data), [data]);
  const spent = useMemo(() => (data?.agents ? costs(data.agents, 0) : null), [data]);
  const columns = COLUMNS.map(([id, title]) => ({ id, title, tickets: (data?.tickets ?? []).filter((t) => isIn(t, id)) })).filter((c) => c.tickets.length);
  const column = columns.find((c) => c.id === picked) ?? columns[0];
  const chat = (to: string) => router.push({ pathname: '/chat/[name]', params: { name: to } });
  const pace = !p?.all ? '' : !p.open ? w.project.all : !p.pace ? w.project.early
    : `${w.project.pace(String(p.pace < 10 ? Math.round(p.pace * 10) / 10 : Math.round(p.pace)), p.unit, /^\d/.test(p.each) ? p.each : w.project.one(p.each))}${p.ends ? ` ${w.project.ends(new Date(p.ends).toLocaleDateString([], { day: 'numeric', month: 'long' }))}` : ''}`;

  return (
    <View style={s.paper}>
      <Head title={name} more={w.projects.agents(team.length)} right={lead ? <Button sign="chat" label={w.project.write} onPress={() => chat(lead.name)} /> : null} />
      <LineNote />
      <ScrollView contentContainerStyle={s.all} refreshControl={<RefreshControl refreshing={pulls} onRefresh={async () => { pull(true); await load(); pull(false); }} />}>
        {raci?.goal ? <Text style={s.goal}>{raci.goal}</Text> : null}
        <Group>
          {p?.all ? <><Bar label={w.project.how} part={p.done / p.all} says={w.projects.done(p.done, p.all, p.unit)} more={pace} />{p.left.length > 1 ? <Way p={p} /> : null}</>
            : data?.error ? <Trouble title={w.projects.unread} why={data.error} onagain={load} /> : data ? <Empty title={w.projects.noTickets}>{w.project.noTickets}</Empty> : up ? <Waiting what={w.projects.what} /> : null}
        </Group>

        {column ? (
          <Group title={w.project.tickets}>
            <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={s.tabs} role="tablist">
              {columns.map((c) => <Pressable key={c.id} role="tab" aria-selected={c === column} style={[s.tab, c === column && s.tabOn]} onPress={() => { pick(c.id); setWhole(false); }}><Text of="strong" style={c === column && s.onWords}>{`${c.title} ${c.tickets.length}`}</Text></Pressable>)}
            </ScrollView>
            <Rows>
              {column.tickets.slice(0, whole ? undefined : MOST).map((t) => <One key={t.number} t={t} />)}
              {column.tickets.length > MOST && !whole ? <Row title={w.project.more(column.tickets.length)} onPress={() => setWhole(true)} /> : null}
            </Rows>
          </Group>
        ) : null}

        <Group title={w.project.team}>
          <Rows>
            {team.map((c) => <Row key={c.name} title={titleOf(c)} clip lead={<Face of={c} />} onPress={() => chat(c.name)}
              more={[modelOf(raci, c.name), c.state === 'works' ? w.project.atWork : c.state === 'stopped' ? w.project.stopped : ''].filter(Boolean).join(' · ') || w.project.waits} />)}
            <Row title={w.project.room} more={w.project.roomWhy} onPress={() => router.push({ pathname: '/room/[name]', params: { name } })} />
          </Rows>
        </Group>

        {raci?.rows.length ? <Group title={w.project.parts}><Rows>{raci.rows.map((r) => <Row key={r.role} title={r.name} more={does(r.parts, raci.lead)} />)}</Rows></Group> : null}
        {spent && (spent.all || spent.tokens) ? (
          <Group title={w.project.cost} foot={spent.worth ? w.project.worthWhy : undefined}>
            <Rows><Row title={w.project.paid} tail={`$${spent.paid.toFixed(2)}`} />{spent.worth ? <Row title={w.project.worth} tail={`$${spent.worth.toFixed(2)}`} /> : null}</Rows>
          </Group>
        ) : null}
      </ScrollView>
    </View>
  );
}

const modelOf = (r: Raci | undefined, name: string) => { const one = r?.who.find((x) => x.name === name); return runsOn(one?.model_name || one?.model, one?.program); };

function One({ t }: { t: Ticket }) {
  const web = /^https?:\/\//.test(t.url ?? '');
  return <Row testID="ticket" title={t.title} more={[`#${t.number}`, size(t.points)].filter(Boolean).join(' · ')} {...(web ? { role: 'link' as const, onPress: () => { Linking.openURL(t.url!).catch(() => {}); } } : {})} />;
}
