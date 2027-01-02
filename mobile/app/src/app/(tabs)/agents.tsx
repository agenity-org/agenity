// Agents (docs/adr/0078, 0089): Agenity itself first, then whoever works for the person, project by project, each with how it is, what
// it is at, and what was said last. One tap opens the conversation with it. As the list of the page (web/src/components/agents).
import { useRouter } from 'expo-router';
import { useMemo, useState } from 'react';
import { Pressable, RefreshControl, ScrollView, View } from 'react-native';
import t from '../../../../../web/src/words/agents.js';
import frame from '../../../../../web/src/words/frame.js';
import team from '../../../../../web/src/words/team.js';
import { isOff, nowOf } from '../../agents';
import { useAsked, type Kind } from '../../filter';
import { useHome, type Works } from '../../home';
import { Empty } from '../../parts/Empty';
import { Face } from '../../parts/Face';
import { Finished } from '../../parts/Finished';
import { Icon } from '../../parts/Icon';
import { Place } from '../../parts/Place';
import { Row, Rows } from '../../parts/Row';
import { Text } from '../../parts/Text';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { useFinished } from '../../past';
import { useProject } from '../../project';
import { useReads } from '../../reads';
import { inOneLine } from '../../said';
import { loadChats, titleOf, useApp, wake, type Chat } from '../../store';
import { SIZE, SPACE, styles } from '../../theme';
import { when } from '../../when';
import { w } from '../../words';
import home from '../../words/home.js';

const useStyles = styles((c) => ({
  in: { flex: 1 }, all: { paddingBottom: SPACE[5] }, none: { margin: SIZE.side }, pressed: { backgroundColor: c.tint },
  group: { minHeight: SIZE.tap, marginTop: SPACE[3], flexDirection: 'row', alignItems: 'center', gap: SPACE[2], paddingHorizontal: SIZE.side }, grow: { flexShrink: 1 },
  row: { flexDirection: 'row', alignItems: 'center', gap: SPACE[3], minHeight: 60, paddingHorizontal: SIZE.side, paddingVertical: SPACE[2] }, middle: { flex: 1, gap: 2 }, top: { flexDirection: 'row', alignItems: 'baseline', gap: SPACE[2] }, name: { flex: 1 },
  dot: { position: 'absolute', end: -3, bottom: -3, width: 14, height: 14, borderRadius: 7, borderWidth: 2, borderColor: c.ground }, count: { minWidth: 22, minHeight: 22, borderRadius: 11, paddingHorizontal: 6, backgroundColor: c.sun, alignItems: 'center', justifyContent: 'center' }, n: { color: c.onSun },
}));

type Ticket = { number: number; title: string };
type Crew = { agents: { name: string; roles: string[]; ticket?: Ticket }[] };
const past = team.past, fits = (c: Chat, state?: string) => !state || (state === 'stopped') === isOff(c);

export default function Agents() {
  const s = useStyles(), router = useRouter(), { project, names } = useProject(), { home: is } = useHome(), asks = useAsked('agents'), { state } = asks, over = state === 'finished', gone = useFinished(over, project, asks);
  const chats = useApp((a) => a.chats), line = useApp((a) => a.line), trouble = useApp((a) => a.trouble), crew = useReads<Crew>('/crew'), [pulls, pull] = useState(false);
  const above = chats?.find((c) => c.itself), every = useMemo(() => (chats ?? []).filter((c) => !c.itself && (!project || c.team === project)), [chats, project]), all = every.filter((c) => fits(c, state));
  const keeps = every.every((c) => c.itself || c.id); // one from before has nothing of those that are gone
  const kinds = useMemo<Kind[]>(() => [
    { id: 'state', label: t.state, every: t.every, first: true, options: [...(['now', 'stopped'] as const).map((id) => ({ id, label: t.states[id], count: every.filter((c) => fits(c, id)).length })), ...(keeps ? [{ id: 'finished', label: t.states.finished }] : [])] },
    ...(over ? [
      ...(gone.people.length > 1 ? [{ id: 'who', label: past.person, every: past.everybody, options: gone.people.map((one) => ({ id: one.id, label: one.me ? past.me : one.name })) }] : []),
      { id: 'kind', label: past.kind, every: past.all, options: [{ id: 'agents', label: past.agents }, { id: 'auto', label: past.auto }] },
      { id: 'since', label: past.since, every: past.sinces.all, options: (['day', 'week', 'month'] as const).map((id) => ({ id, label: past.sinces[id] })) },
      { id: 'q', label: past.find, word: true },
    ] : []),
  ], [every, keeps, over, gone.people]);
  const order = [...names, ''], teams = [...new Set(all.map((c) => c.team))].sort((a, b) => order.indexOf(a) - order.indexOf(b));
  const at = (c: Chat): Ticket | undefined => crew.is?.agents.find((one) => one.name === c.name)?.ticket ?? is?.work.find((one: Works) => one.name === c.name)?.ticket;
  const roles = (c: Chat) => crew.is?.agents.find((one) => one.name === c.name)?.roles ?? [];
  const open = (c: Chat) => router.push({ pathname: '/chat/[name]', params: { name: c.name } }), toProject = (name: string) => router.push({ pathname: '/project/[name]', params: { name } });
  const refresh = async () => { pull(true); await Promise.all([loadChats(), crew.again()]); pull(false); };
  return (
    <Place title={frame.agents} place="agents" kinds={kinds} still field past={w.places.teamNow}>
      {over ? <Finished got={gone} project={project} sifted={!!(asks.q || asks.who || asks.kind || asks.since)} /> : <ScrollView style={s.in} contentInsetAdjustmentBehavior="never" keyboardShouldPersistTaps="handled" contentContainerStyle={s.all} refreshControl={<RefreshControl refreshing={pulls} tintColor={s.c.ink} onRefresh={refresh} />}>
        {!chats ? <View style={s.none}>{line.state === 'up' && trouble ? <Trouble title={w.chats.trouble} why={trouble} onagain={loadChats} /> : line.state === 'away' || line.state === 'out' ? <Trouble title={w.chats.trouble} why={line.why} onagain={wake} /> : <Waiting what={w.chats.what} rows={4} />}</View> : null}
        {above && !state ? <One c={above} onPress={() => open(above)} /> : null}
        {chats && !all.length ? <View style={s.none}><Empty title={state && every.length ? t.nobody : above ? frame.nobody : w.chats.none}>{state && every.length ? undefined : above ? frame.noWorkWhy : w.chats.noneWhy}</Empty></View> : null}
        {teams.map((team) => (
          <View key={team}>
            {project ? null : team ? (
              <Pressable role="button" aria-label={w.agents.project(home.called(team))} testID="agents-of" onPress={() => toProject(team)} style={({ pressed }) => [s.group, pressed && s.pressed]}>
                <Text of="strong" soft numberOfLines={1} style={s.grow}>{home.called(team)}</Text><Icon name="next" size={16} color={s.c.soft} />
              </Pressable>
            ) : <View style={s.group}><Text of="strong" soft role="heading">{home.called('')}</Text></View>}
            <View role="list" aria-label={t.list}>{all.filter((c) => c.team === team).sort((a, b) => Number(!!b.lead) - Number(!!a.lead)).map((c) => <View key={c.name} role="listitem"><One c={c} at={at(c)} roles={roles(c)} onPress={() => open(c)} /></View>)}</View>
          </View>
        ))}
        {project && chats ? (
          <Rows label={home.called(project)}>
            <Row title={frame.room} more={frame.roomWhy} lead={<Icon name="room" color={s.c.ink} />} onPress={() => router.push({ pathname: '/room/[name]', params: { name: project } })} />
            <Row title={w.project.parts} more={w.agents.partsWhy} lead={<Icon name="role" color={s.c.ink} />} onPress={() => toProject(project)} />
          </Rows>
        ) : null}
      </ScrollView>}
    </Place>
  );
}

/** One of them: a tap opens the conversation. What counts most stands in its second line: what it needs, what is new, what it is at, what was said last. */
function One({ c, at, roles = [], onPress }: { c: Chat; at?: Ticket; roles?: string[]; onPress(): void }) {
  const s = useStyles(), fresh = c.unread > 0, title = c.itself ? frame.agenity : titleOf(c);
  const { needs, says: is } = nowOf(c);
  const last = c.last ? inOneLine(c.last.by_person ? w.chats.you(c.last.text) : c.last.text, 140) : '';
  const does = fresh ? last : at ? `${home.ticket(at.number)} ${at.title}` : last || (c.itself ? w.chats.firstItself : roles.filter((role) => role !== title).join(', ') || w.chats.first);
  const says = needs || [is, does].filter(Boolean).join(' · ');
  return (
    <Pressable onPress={onPress} role="button" testID="chat-row" aria-label={w.chats.row(title, c.itself ? '' : c.team, c.unread, says)} style={({ pressed }) => [s.row, pressed && s.pressed]}>
      <View><Face of={c} />{needs || is ? <View style={[s.dot, { backgroundColor: needs ? s.c.red : isOff(c) ? s.c.edge : s.c.sea }]} /> : null}</View>
      <View style={s.middle}>
        <View style={s.top}><Text of="strong" style={s.name} numberOfLines={1}>{title}</Text>{c.last ? <Text of="tiny" soft={!fresh}>{when(c.last.at)}</Text> : null}</View>
        <Text of="small" soft={!fresh && !needs} style={needs ? { color: s.c.red } : undefined} numberOfLines={2} testID={needs ? 'needs' : undefined}>{says}</Text>
      </View>
      {fresh ? <View style={s.count}><Text of="tiny" style={s.n}>{c.unread}</Text></View> : null}
    </Pressable>
  );
}
