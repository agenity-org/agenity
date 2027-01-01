// Team: who works on a project, on which model and on which ticket, who does what, and what it has cost. An agent that stands
// still until the person does something says so in red, in the words of the page.
//
//   team     the project
//   titled   it is a part of a page and says itself what it is
import { useFocusEffect, useRouter } from 'expo-router';
import { useCallback, useMemo } from 'react';
import { View } from 'react-native';
import { agentHalt, haltAdvice } from '../../../../web/src/lib/agentHalt.js';
import { costs } from '../../../../web/src/lib/progress.js';
import frame from '../../../../web/src/words/frame.js';
import home from '../words/home.js';
import { useHome, type Works } from '../home';
import { runsOn } from '../names';
import { itself, loadProgress, loadRaci, titleOf, useApp, useCalled, type Chat, type Raci } from '../store';
import { SIZE, SPACE, styles } from '../theme';
import { does, w } from '../words';
import { tabs } from '../words/screens';
import { Face } from './Face';
import { Group } from './Group';
import { Row, Rows } from './Row';
import { Text } from './Text';

const useStyles = styles((c) => ({ goal: { marginHorizontal: SIZE.side, marginTop: SPACE[4] }, needs: { color: c.red } }));

/** The projects in which an agent needs the person, "" for the agents without one. */
export const useNeeding = () => { const chats = useApp((a) => a.chats); return useMemo(() => new Set(chats?.filter((c) => c.needs).map((c) => c.team)), [chats]); };

export function Team({ team, titled }: { team: string; titled?: boolean }) {
  const s = useStyles(), router = useRouter();
  const chats = useApp((a) => a.chats), data = useApp((a) => a.progress[team]), raci = useApp((a) => a.raci[team]), up = useApp((a) => a.line.state === 'up'), called = useCalled(), { home: is } = useHome();
  useFocusEffect(useCallback(() => { loadRaci(team); loadProgress(team); }, [team, up])); // also when the line comes later than the screen
  const agents = (chats ?? []).filter((c) => !c.itself && c.team === team).sort((a, b) => Number(!!b.lead) - Number(!!a.lead));
  const spent = useMemo(() => (data?.agents ? costs(data.agents, 0) : null), [data]), on = (name: string) => is?.work.find((one) => one.name === name);
  return (
    <>
      {raci?.goal ? <Text style={s.goal}>{raci.goal}</Text> : null}
      <Group title={titled ? tabs.team : undefined}>
        <Rows label={tabs.team}>
          {agents.map((c) => <Agent key={c.name} c={c} raci={raci} works={on(c.name)} />)}
          <Row title={frame.room} more={frame.roomWhy} onPress={() => router.push({ pathname: '/room/[name]', params: { name: team } })} />
        </Rows>
      </Group>
      {raci?.rows.length ? <Group title={w.project.parts}><Rows>{raci.rows.map((r) => <Row key={r.role} title={r.name} more={does(r.parts, called)} />)}</Rows></Group> : null}
      {spent && (spent.all || spent.tokens) ? (
        <Group title={w.project.cost} foot={spent.worth ? w.project.worthWhy : undefined}>
          <Rows><Row title={w.project.paid} tail={`$${spent.paid.toFixed(2)}`} />{spent.worth ? <Row title={w.project.worth} tail={`$${spent.worth.toFixed(2)}`} /> : null}</Rows>
        </Group>
      ) : null}
    </>
  );
}

/** Agenity itself, which is above all projects, and the agents that belong to none. */
export function Others() {
  const router = useRouter(), chats = useApp((a) => a.chats), above = itself(chats) ?? chats?.find((c) => c.itself), alone = (chats ?? []).filter((c) => !c.itself && !c.team);
  return (
    <>
      {above ? (
        <Group><Rows label={frame.agenity}>
          <Row testID="agent" title={above.name} lead={<Face of={above} />} onPress={() => router.push({ pathname: '/chat/[name]', params: { name: above.name } })}
            more={[runsOn(above.model, above.program), above.state === 'off' ? w.chat.off(above.why) : above.state === 'works' ? frame.works : w.chat.above].filter(Boolean).join(' · ')} />
        </Rows></Group>
      ) : null}
      {alone.length ? <Group title={home.called('')}><Rows label={home.called('')}>{alone.map((c) => <Agent key={c.name} c={c} />)}</Rows></Group> : null}
    </>
  );
}

function Agent({ c, raci, works }: { c: Chat; raci?: Raci; works?: Works }) {
  const s = useStyles(), router = useRouter(), one = raci?.who.find((x) => x.name === c.name), waits = c.needs ? { halt: { kind: c.needs }, agent_slug: one?.program } : null;
  const now = waits ? '' : c.state === 'works' ? frame.works : c.state === 'stopped' ? frame.stopped : c.state === 'ended' ? frame.ended : frame.still;
  return (
    <Row testID="agent" title={titleOf(c)} lead={<Face of={c} />} onPress={() => router.push({ pathname: '/chat/[name]', params: { name: c.name } })}
      more={[[runsOn(one?.model_name || one?.model, one?.program), now].filter(Boolean).join(' · '), works?.ticket && `${home.ticket(works.ticket.number)} ${works.ticket.title}`.trim()].filter(Boolean).join('\n')}>
      {waits ? <View role="status" testID="needs"><Text of="strong" style={s.needs}>{agentHalt(waits)}</Text><Text of="small">{`${haltAdvice(waits)} ${w.places.atComputer}`}</Text></View> : null}
    </Row>
  );
}
