// One project, from the chat with one of its agents: its team, as in Team. How far it is stands on Home, State and Board; an
// Agenity from before that does not count it, and then the app shows it here as it always did (progress.js).
import { useFocusEffect, useLocalSearchParams, useRouter } from 'expo-router';
import { useCallback, useMemo, useState } from 'react';
import { Linking, Pressable, RefreshControl, ScrollView, View } from 'react-native';
import { Bar } from '../../parts/Bar';
import { Button } from '../../parts/Button';
import { Empty } from '../../parts/Empty';
import { Group } from '../../parts/Group';
import { Head } from '../../parts/Head';
import { LineNote, Under } from '../../parts/LineNote';
import { Row, Rows } from '../../parts/Row';
import { Team } from '../../parts/Team';
import { Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { Way } from '../../parts/Way';
import { useCourse } from '../../course';
import { loadProgress, loadRaci, useApp, type Ticket } from '../../store';
import { SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';
import { COLUMNS, isIn, paceOf, size, worked } from '../../work';

const useStyles = styles((c) => ({
  paper: { flex: 1, backgroundColor: c.ground }, all: { paddingBottom: SPACE[6] },
  tabs: { gap: SPACE[2], paddingBottom: SPACE[2] }, tab: { minHeight: SIZE.tap, paddingHorizontal: SPACE[3], justifyContent: 'center', borderWidth: SIZE.stroke, borderColor: c.ink }, tabOn: { backgroundColor: c.ink }, onWords: { color: c.ground },
}));

const MOST = 6;
export default function Project() {
  const s = useStyles(), router = useRouter();
  const { name } = useLocalSearchParams<{ name: string }>();
  const chats = useApp((a) => a.chats), data = useApp((a) => a.progress[name]), up = useApp((a) => a.line.state === 'up');
  const [picked, pick] = useState(''), [whole, setWhole] = useState(false), [pulls, pull] = useState(false);
  const load = useCallback(() => Promise.all([loadProgress(name), loadRaci(name)]), [name]);
  useFocusEffect(useCallback(() => { load(); }, [load, up])); // also when the line comes later than the screen

  const old = !!useCourse(name)?.old;
  const team = (chats ?? []).filter((c) => c.team === name).sort((a, b) => Number(!!b.lead) - Number(!!a.lead)), lead = team.find((c) => c.lead);
  const p = useMemo(() => worked(data), [data]);
  const columns = COLUMNS.map(([id, title]) => ({ id, title, tickets: (data?.tickets ?? []).filter((t) => isIn(t, id)) })).filter((c) => c.tickets.length);
  const column = columns.find((c) => c.id === picked) ?? columns[0];
  const chat = (to: string) => router.push({ pathname: '/chat/[name]', params: { name: to } });

  return (
    <View style={s.paper}>
      <Head title={name} more={w.projects.agents(team.length)} right={lead ? <Button sign="chat" label={w.project.write} onPress={() => chat(lead.name)} /> : null} />
      <LineNote />
      <Under><ScrollView contentContainerStyle={s.all} refreshControl={<RefreshControl refreshing={pulls} onRefresh={async () => { pull(true); await load(); pull(false); }} />}>
        {old ? <Group>
          {p?.all ? <><Bar label={w.project.how} part={p.done / p.all} says={w.projects.done(p.done, p.all, p.unit)} more={paceOf(p)} />{p.left.length > 1 ? <Way p={p} /> : null}</>
            : data?.error ? <Trouble title={w.projects.unread} why={data.error} onagain={load} /> : data ? <Empty title={w.projects.noTickets}>{w.project.noTickets}</Empty> : up ? <Waiting what={w.projects.what} /> : null}
        </Group> : null}

        {old && column ? (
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

        <Team team={name} titled />
      </ScrollView></Under>
    </View>
  );
}

function One({ t }: { t: Ticket }) {
  const web = /^https?:\/\//.test(t.url ?? '');
  return <Row testID="ticket" title={t.title} more={[`#${t.number}`, size(t.points)].filter(Boolean).join(' · ')} {...(web ? { role: 'link' as const, onPress: () => { Linking.openURL(t.url!).catch(() => {}); } } : {})} />;
}
