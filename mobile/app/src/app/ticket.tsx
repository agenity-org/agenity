// One ticket: where it stands, at the moment that the app shows, and its way until then. It comes out of the course of its
// project, so it is there without a further question. The words come after it (sheet.ts), and what is said is said as on the
// page (web/src/words/board.js). An Agenity that says all of it has the sheet of the page for now (parts/TicketNow.tsx); the way out of
// the course stays for an earlier moment, for a phone without a line and for an Agenity from before.
import { useLocalSearchParams } from 'expo-router';
import { View } from 'react-native';
import { momentAt, stoodAt } from '../../../../web/src/lib/course.js';
import b from '../../../../web/src/words/board.js';
import t from '../../../../web/src/words/state.js';
import { Button } from '../parts/Button';
import { Card } from '../parts/Card';
import { Empty } from '../parts/Empty';
import { Group } from '../parts/Group';
import { Picture } from '../parts/Picture';
import { Row, Rows } from '../parts/Row';
import { Sheet } from '../parts/Sheet';
import { opened, TicketNow } from '../parts/TicketNow';
import { B, Text } from '../parts/Text';
import { Waiting } from '../parts/Waiting';
import { Words } from '../parts/Words';
import { useCourse } from '../course';
import { useMoment } from '../moment';
import { whenWas } from '../said';
import { pictureAt, useSheet } from '../sheet';
import { useApp, useCalled } from '../store';
import { SPACE, styles } from '../theme';
import { w } from '../words';
import home from '../words/home.js';
import { COLUMNS, isIn, size } from '../work';

const useStyles = styles(() => ({ head: { gap: SPACE[2] }, why: { marginBottom: SPACE[2] } }));
type Step = { from: number; place: string; points: number; guessed: boolean; back: number; name: string; model: string };
export default function Ticket() {
  const s = useStyles(), called = useCalled();
  const { team, number } = useLocalSearchParams<{ team: string; number: string }>(), n = Number(number);
  const known = useCourse(team), at = useMoment(), before = useApp((a) => a.progress[team]?.tickets?.find((x) => x.number === n));
  const { told, wrong, reads } = useSheet(team, n), until = (x: { at: string }) => !at || Date.parse(x.at) <= at; // what came later is not said of then
  const course = known?.course, ticket = course?.byNumber.get(n), place = course ? momentAt(course, at) : -1, now = ticket ? stoodAt(ticket, place) as Step | null : null;
  const kicker = b.ticket(n), opens = opened(ticket?.url || before?.url || told?.card?.url || '');
  const actions = opens ? <Button full onPress={opens}>{told?.server ? b.atServer(told.server) : w.places.opens}</Button> : undefined;
  const why = told?.error || wrong;
  if (!at && told?.steps && told.card?.title) return (
    <Sheet title={told.card.title} kicker={b.kicker(n, home.called(team), told.card.type, told.card.points, told.card.guessed, told.card.own)} actions={actions}>
      {why ? <Text of="small" soft role="status" style={s.why}>{b.wordsMissing(why)}</Text> : null}
      <TicketNow team={team} told={told} />
    </Sheet>
  );
  if (!ticket || !now) {
    const column = before && COLUMNS.find(([id]) => isIn(before, id))?.[1];
    return <Sheet title={ticket?.title || before?.title || kicker} kicker={kicker} actions={actions}>{before && known?.old ? <Text>{[column, size(before.points)].filter(Boolean).join(', ')}</Text> : known?.course || known?.old ? <Empty title={w.places.noTicket} /> : <Waiting what={t.what} />}</Sheet>;
  }
  const column = (t.columns as [string, string[]][]).find(([, places]) => places.includes(now.place))?.[0] ?? '';
  const who = (by: { agent?: string; person?: boolean; model?: string }) => b.by({ ...by, agent: called(by.agent) }, told?.models?.[by.model ?? ''] ?? by.model, told?.several);
  const proofs = (told?.proofs ?? []).filter(until), talk = (told?.talk ?? []).filter(until), asked = at ? undefined : told?.asked;
  const steps = (ticket.steps as Step[]).filter((x) => x.from <= place).toReversed(); // the newest first
  return (
    <Sheet title={ticket.title || kicker} kicker={[kicker, told?.card && b.type(told.card.type)].filter(Boolean).join(', ')} actions={actions}>
      <View style={s.head}>
        <Text of="strong">{[column, now.place === 'review' && t.handedIn].filter(Boolean).join(', ')}</Text>
        <Text soft>{[t.size(now), [called(now.name), now.model].filter(Boolean).join(', '), now.back ? t.cameBack(now.back) : ''].filter(Boolean).join(' · ')}</Text>
        {told && !told.error ? <Text>{told.proven_when ? <><B>{b.provenWhen}</B> {told.proven_when}</> : <B>{b.notNamed}</B>}</Text> : null}
        {told?.rule ? <Text of="small" soft>{b.rule(told.card?.type ?? '', told.rule)}</Text> : null}
        {asked ? asked.to === 'person' && !told?.card?.waits_for ? <Card title={b.asked}><Text>{b.askedBy(called(asked.by.agent))}</Text>{asked.words ? <Words text={asked.words} repo={course?.repo} /> : null}</Card> : <><Text>{b.asksOther(called(told?.card?.waits_for || asked.to), called(asked.by.agent))}</Text>{asked.words ? <Words text={asked.words} repo={course?.repo} /> : null}</> : null}
      </View>
      {proofs.length ? <Group within title={b.proofs}><Rows>{proofs.map((p) => (
        <Row key={p.id} title={p.passed ? b.passed : b.failed_} more={[who(p.by), whenWas(p.at, at || undefined)].filter(Boolean).join(' · ')}>
          {p.words ? <Words text={p.words} repo={course?.repo} /> : <Text of="small" soft>{b.noWords}</Text>}
          {p.shown === 'picture' ? <Picture path={pictureAt(team, n, p.id)} label={b.picture(who(p.by))} /> : null}
        </Row>
      ))}</Rows></Group> : null}
      {told?.text ? <Group within title={b.about_}><Words text={told.text} repo={course?.repo} /></Group> : null}
      <Group within title={b.way}><Rows>{steps.map((x) => { const e = course!.event(x.from); return <Row key={x.from} title={t.happened({ ...e, name: called(e.name) }, ticket, x)} more={t.when(e.happened)} />; })}</Rows></Group>
      {!at && told?.pulls?.length ? <Group within title={b.pulls}><Rows>{told.pulls.map((p) => <Row key={p.number} title={p.title || `#${p.number}`} more={[b.pull(p), p.added !== undefined && b.lines(p.added, p.removed)].filter(Boolean).join(' · ')} role="link" onPress={opened(p.url ?? '')} />)}</Rows></Group> : null}
      {talk.length ? <Group within title={b.talk} foot={told?.older && !at ? b.olderWords(told.older, told.server) : undefined}><Rows>{talk.map((r) => <Row key={r.id} title={called(r.agent) || r.author || ''} more={whenWas(r.at, at || undefined)}><Words text={r.text} repo={course?.repo} /></Row>)}</Rows></Group> : null}
      {reads ? <Waiting what={b.theTicket} /> : why ? <Text of="small" soft role="status">{b.wordsMissing(why)}</Text> : null}
    </Sheet>
  );
}
