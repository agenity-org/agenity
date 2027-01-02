// Finished: the agents that are gone and what came by itself, the newest first. As the page's (web/src/components/team/Finished.svelte).
//
//   got       what Agenity says of them (past.ts)
//   project   '' for all of them
//   sifted    something else than the project is chosen in the filter
import { useRouter } from 'expo-router';
import { useState } from 'react';
import { RefreshControl, ScrollView, View } from 'react-native';
import { clockOf, shortly } from '../../../../web/src/lib/times.js';
import t from '../../../../web/src/words/team.js';
import type { Past, useFinished } from '../past';
import { inOneLine } from '../said';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import home from '../words/home.js';
import { Button } from './Button';
import { Empty } from './Empty';
import { Icon, type Sign } from './Icon';
import { Row, Rows } from './Row';
import { Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

const useStyles = styles((c) => ({ all: { paddingHorizontal: SIZE.side, paddingBottom: SPACE[5], gap: SPACE[2] }, red: { color: c.red } }));
const p = t.past, SIGNS: Record<string, Sign> = { agent: 'agents', scheduled: 'calendar', event: 'event', call: 'plug' };
export function Finished({ got, project, sifted }: { got: ReturnType<typeof useFinished>; project: string; sifted: boolean }) {
  const s = useStyles(), router = useRouter(), [pulls, pull] = useState(false);
  const says = (a: Past) => [
    inOneLine(a.says || a.first || '', 140), clockOf(a.ended), [a.program_name, a.model].filter(Boolean).join(' '), project || !a.team ? '' : home.called(a.team), a.tickets.slice(0, 3).map((ticket) => home.ticket(ticket.number)).join(', '),
    a.by, a.steps ? p.steps(a.steps, shortly(a.steps)) : '', a.tokens ? p.tokens(shortly(a.tokens)) : '',
  ].filter(Boolean).join(' · ');
  return (
    <ScrollView style={{ flex: 1 }} contentInsetAdjustmentBehavior="never" contentContainerStyle={s.all} refreshControl={<RefreshControl refreshing={pulls} tintColor={s.c.ink} onRefresh={async () => { pull(true); await got.again(); pull(false); }} />}>
      {!got.all ? got.status === 404 ? <Empty title={p.not}>{w.places.old}</Empty> : got.trouble ? <Trouble title={p.not} why={got.trouble} onagain={got.again} /> : <Waiting what={p.the} rows={6} />
        : got.all.length ? <Rows label={p.list}>{got.all.map((a) => (
          <Row key={a.id} testID="finished" title={a.name} more={says(a)} lead={<Icon name={SIGNS[a.kind] ?? 'agents'} color={s.c.ink} />} tail={<Text of="small" soft={a.how !== 'failed'} style={a.how === 'failed' && s.red}>{(t.how as Record<string, string>)[a.how ?? ''] ?? t.how.ended}</Text>}
            onPress={() => router.push({ pathname: '/agent/[id]', params: { id: a.id } })} />
        ))}</Rows> : <Empty title={sifted ? p.noneFound : p.none}>{sifted ? undefined : p.noneWhy}</Empty>}
      {got.wrong || (got.all && got.trouble) ? <Text of="small" role="alert" style={s.red}>{got.wrong || got.trouble}</Text> : null}
      {got.all && got.next ? <View><Button busy={got.busy} onPress={got.more}>{p.more}</Button></View> : null}
    </ScrollView>
  );
}
