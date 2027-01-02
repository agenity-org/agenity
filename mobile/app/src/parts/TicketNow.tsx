// TicketNow: all there is to say about one ticket as it is now, in the order of the page's sheet (web/src/components/board/TicketSheet.svelte):
// what kind it is, when it is proven, who holds it up, the eight steps, what somebody saw, what it is about, its size, who worked at it, the
// pull requests and the comments. One reads it here: moving it, its size and its epic are changed on the page (docs/adr/0038).
//
//   team, told   the project, and what Agenity says of the ticket (sheet.ts)
import { useRouter } from 'expo-router';
import { Linking, View } from 'react-native';
import b from '../../../../web/src/words/board.js';
import once from '../../../../web/src/words/once.js';
import { long } from '../../../../web/src/words/state.js';
import { whenWas } from '../said';
import { pictureAt, type Hand, type Told } from '../sheet';
import { useCalled } from '../store';
import { SPACE, styles } from '../theme';
import t from '../words/home.js';
import { Button } from './Button';
import { Card } from './Card';
import { EightSteps } from './EightSteps';
import { Group } from './Group';
import { KindSign } from './KindSign';
import { Picture } from './Picture';
import { Poker } from './Poker';
import { Row, Rows } from './Row';
import { B, Text } from './Text';
import { Words } from './Words';

export type Again = { times: number; tokens?: number; used?: number; mends?: number; price?: number; repairs?: number[] };
const useStyles = styles(() => ({ head: { gap: SPACE[2] }, kind: { flexDirection: 'row', alignItems: 'center', gap: SPACE[2] }, grows: { flexShrink: 1 }, others: { flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2] } }));
export const opened = (url: string) => (/^https?:\/\//.test(url) ? () => { Linking.openURL(url).catch(() => {}); } : undefined);

/** Other tickets that belong to it, each one tap away. */
function Others({ says, numbers, opens }: { says: string; numbers: number[]; opens(number: number): () => void }) {
  const s = useStyles();
  return <><Text>{says}</Text><View style={s.others}>{numbers.map((n) => <Button key={n} onPress={opens(n)}>{`#${n}`}</Button>)}</View></>;
}

export function TicketNow({ team, told }: { team: string; told: Told }) {
  const s = useStyles(), router = useRouter(), called = useCalled(), card = told.card!, held = card.held, way = told.way ?? [], hands = (told.hands ?? []).filter((h) => !h.person || h.built); // a person who only looked stands beside what they saw
  const model = (id?: string) => told.models?.[id ?? ''] ?? id ?? '', who = (by: { agent?: string; person?: boolean; model?: string }) => b.by({ ...by, agent: called(by.agent) }, model(by.model), told.several) as string;
  const opens = (number: number) => () => router.push({ pathname: '/ticket', params: { team, number } });
  const ends = card.column === 'proven' ? way.findLast((m) => m.step === 'proven') : undefined, last = !ends ? '' : ends.how === 'closed' ? b.provenClosed(new Date(ends.at)) : b.provenBy(new Date(ends.at), (ends.by && who(ends.by)) || b.somebody);
  const reads = !!told.steps?.includes('read') && !card.passed?.includes('read') && !['spared', 'passed', 'failed'].includes(card.now?.read ?? ''), lastOf = (h: Hand) => hands.findLastIndex((o) => o.agent === h.agent);
  const asked = told.asked, mine = asked?.to === 'person' && !card.waits_for, again = told.again, words = asked?.words ? <Words text={asked.words} repo={told.repo} /> : null;
  return (
    <>
      <View style={s.head}>
        <View style={s.kind}><KindSign kind={card.kind} /><Text style={s.grows}>{[b.type(card.type), told.epic && `${b.epicOf}: ${told.epic.name}`].filter(Boolean).join(' · ')}</Text></View>
        {told.proven_when ? <Text><B>{b.provenWhen}</B> {told.proven_when}</Text> : told.error ? null : <Text of="strong">{b.notNamed}</Text>}
        {told.rule ? <Text of="small" soft>{b.rule(card.type, told.rule)}</Text> : null}
        {held?.reds ? <Text of="strong">{b.held(held.reds, held.by && called(held.by))}</Text> : null}
        {held?.test || held?.no_test ? <Text>{held.test ? b.testFirst(called(held.test)) : b.noTest}</Text> : null}
        {card.elsewhere?.length ? <Text of="strong">{b.waitsElsewhere([...new Set(card.elsewhere.map((e) => t.called(e.project)))], long(Math.max(0, Date.now() - Date.parse(card.elsewhere[0].since))))}</Text> : null}
        {(told.waited ?? 0) >= 60 ? <Text of="small" soft>{b.waitedElsewhere(long(told.waited! * 1000))}</Text> : null}
        {again ? <Text><B>{once.time(again.times)}</B>{again.mends ? (again.used ? ` ${once.used(again.used)}` : '') : again.tokens ? ` ${once.again(again.tokens)}` : ''}</Text> : null}
        {again?.mends ? <Others says={once.mends} numbers={[again.mends]} opens={opens} /> : null}
        {again?.price ? <Others says={once.price(again.price, again.repairs?.length ?? 0)} numbers={again.repairs ?? []} opens={opens} /> : null}
        {asked ? mine ? <Card title={b.asked}><Text>{b.askedBy(called(asked.by.agent))}</Text>{words}</Card> : <><Text>{b.asksOther(called(card.waits_for || asked.to), called(asked.by.agent))}</Text>{words}</> : null}
        {told.counts && (card.column === 'built' || mine) ? <Text>{told.counts}</Text> : null}
      </View>
      <Group within title={b.way}>
        <Text>{b.stands(card, last, called(card.agent), reads)}</Text>
        <EightSteps sheet={told} by={who} />
      </Group>
      {told.proofs?.length ? <Group within title={b.proofs}><Rows>{told.proofs.map((p) => (
        <Row key={p.id} title={p.passed ? b.passed : b.failed_} more={[who(p.by), whenWas(p.at)].filter(Boolean).join(' · ')}>
          {p.words ? <Words text={p.words} repo={told.repo} /> : <Text of="small" soft>{b.noWords}</Text>}
          {p.shown === 'picture' ? <Picture path={pictureAt(team, card.number, p.id)} label={b.picture(who(p.by))} /> : null}
        </Row>
      ))}</Rows></Group> : null}
      {told.text || !told.error ? <Group within title={b.about_}>{told.text ? <Words text={told.text} repo={told.repo} /> : <Text of="small" soft>{b.noText}</Text>}</Group> : null}
      <Poker sheet={told} model={model} />
      <Group within title={b.work}>
        {hands.length ? <Rows>{hands.map((h, i) => <Row key={i} title={h.person ? b.you(told.several) : called(h.agent)} more={b.hand(h, model(h.model), card.column === 'work' && !card.handed && card.agent === h.agent && i === lastOf(h), told.roles?.[h.role ?? ''])}>{(h.uses?.length ?? 0) > 1 ? <Text of="small" soft>{b.uses(h.uses)}</Text> : null}</Row>)}</Rows>
          : <Text of="small" soft>{['ready', 'wishes', 'parked'].includes(card.column) ? b.noHands : b.noHandsThen}</Text>}
      </Group>
      {told.pulls?.length || told.no_pulls ? <Group within title={b.pulls} foot={told.no_pulls ? b.noPulls(told.no_pulls) : undefined}><Rows>{(told.pulls ?? []).map((p) => <Row key={p.number} title={p.title || `#${p.number}`} more={[b.pull(p), p.added !== undefined && b.lines(p.added, p.removed)].filter(Boolean).join(' · ')} role="link" onPress={opened(p.url ?? '')} />)}</Rows></Group> : null}
      {told.talk?.length || told.older ? <Group within title={b.talk} foot={told.older ? b.olderWords(told.older, told.server) : undefined}><Rows>{(told.talk ?? []).map((r) => <Row key={r.id} title={called(r.agent) || r.author || ''} more={whenWas(r.at)}><Words text={r.text} repo={told.repo} /></Row>)}</Rows></Group> : null}
      {card.labels?.length ? <Group within foot={`${b.labels}: ${card.labels.map((l) => l.name).join(', ')}`} /> : null}
    </>
  );
}
