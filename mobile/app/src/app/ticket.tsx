// One ticket: where it stands, at the moment that the app shows, and its way until then. It comes out of the course of its
// project, so it is there without a further question.
import { useLocalSearchParams } from 'expo-router';
import { Linking } from 'react-native';
import { momentAt, stoodAt } from '../../../../web/src/lib/course.js';
import t from '../../../../web/src/words/state.js';
import { Button } from '../parts/Button';
import { Empty } from '../parts/Empty';
import { Group } from '../parts/Group';
import { Row, Rows } from '../parts/Row';
import { Sheet } from '../parts/Sheet';
import { B, Text } from '../parts/Text';
import { Waiting } from '../parts/Waiting';
import { Words } from '../parts/Words';
import { useCourse } from '../course';
import { useMoment } from '../moment';
import { whenWas } from '../said';
import { useSheet } from '../sheet';
import { useApp } from '../store';
import { w } from '../words';
import { COLUMNS, isIn, size } from '../work';

type Step = { from: number; place: string; points: number; guessed: boolean; back: number; name: string; model: string };
export default function Ticket() {
  const { team, number } = useLocalSearchParams<{ team: string; number: string }>(), n = Number(number);
  const known = useCourse(team), at = useMoment(), before = useApp((a) => a.progress[team]?.tickets?.find((x) => x.number === n));
  const { told, wrong, reads } = useSheet(team, n), until = (x: { at: string }) => !at || Date.parse(x.at) <= at; // what came later is not said of then
  const course = known?.course, ticket = course?.byNumber.get(n), place = course ? momentAt(course, at) : -1, now = ticket ? stoodAt(ticket, place) as Step | null : null;
  const kicker = `Ticket ${n}`, url = ticket?.url || before?.url || '', web = /^https?:\/\//.test(url);
  const opens = web ? <Button full onPress={() => { Linking.openURL(url).catch(() => {}); }}>{w.places.opens}</Button> : undefined;
  if (!ticket || !now) {
    const column = before && COLUMNS.find(([id]) => isIn(before, id))?.[1];
    return <Sheet title={ticket?.title || before?.title || kicker} kicker={kicker} actions={opens}>{before && known?.old ? <Text>{[column, size(before.points)].filter(Boolean).join(', ')}</Text> : known?.course || known?.old ? <Empty title={w.places.noTicket} /> : <Waiting what={t.what} />}</Sheet>;
  }
  const column = (t.columns as [string, string[]][]).find(([, places]) => places.includes(now.place))?.[0] ?? '';
  // What happened to it, the newest first: each step of its way, in the words of the page.
  const proofs = (told?.proofs ?? []).filter(until), talk = (told?.talk ?? []).filter(until);
  const steps = (ticket.steps as Step[]).filter((x) => x.from <= place).toReversed();
  return (
    <Sheet title={ticket.title || kicker} kicker={kicker} actions={opens}>
      <Text of="strong">{[column, now.place === 'built' && t.notProven].filter(Boolean).join(', ')}</Text>
      <Text soft>{[t.size(now), [now.name, now.model].filter(Boolean).join(', '), now.back ? t.cameBack(now.back) : ''].filter(Boolean).join(' · ')}</Text>
      {told?.proven_when ? <Text><B>{w.places.provenWhen}</B> {told.proven_when}</Text> : null}
      {told?.text ? <Group within title={w.places.about}><Words text={told.text} repo={course?.repo} /></Group> : null}
      {proofs.length ? <Group within title={w.places.looked}><Rows>{proofs.map((p) => <Row key={p.id} title={p.passed ? w.places.works : w.places.worksNot} more={[p.by.person ? (told?.several ? w.places.oneOfYou : w.places.you) : p.by.agent, whenWas(p.at, at || undefined), p.shown === 'picture' && w.places.picture].filter(Boolean).join(' · ')}>{p.words ? <Words text={p.words} /> : null}</Row>)}</Rows></Group> : null}
      <Group within title={w.places.way}><Rows>{steps.map((x) => { const e = course!.event(x.from); return <Row key={x.from} title={t.happened(e, ticket, x)} more={t.when(e.happened)} />; })}</Rows></Group>
      {talk.length ? <Group within title={w.places.said}><Rows>{talk.map((r) => <Row key={r.id} title={r.agent || r.author || ''} more={whenWas(r.at, at || undefined)}><Words text={r.text} repo={course?.repo} /></Row>)}</Rows></Group> : null}
      {reads ? <Waiting what={w.places.words} /> : told?.error || wrong ? <Text of="small" soft role="status">{w.places.noWords(told?.error || wrong)}</Text> : null}
    </Sheet>
  );
}
