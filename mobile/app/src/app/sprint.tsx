// One sprint that is over, as six questions: Agenity answers five of them, and whoever leads the last one (docs/adr/0035). As the page's
// (web/src/components/state/SprintSheet.svelte). It comes out of the course of its project.
import { useLocalSearchParams } from 'expo-router';
import { View } from 'react-native';
import { momentAt, stoodAt, unitOf } from '../../../../web/src/lib/course.js';
import b from '../../../../web/src/words/board.js';
import w from '../../../../web/src/words/sprint.js';
import { long } from '../../../../web/src/words/state.js';
import { Empty } from '../parts/Empty';
import { Row, Rows } from '../parts/Row';
import { Sheet } from '../parts/Sheet';
import { over } from '../parts/Sprint';
import { Text } from '../parts/Text';
import { useOpens } from '../parts/TicketRow';
import { Waiting } from '../parts/Waiting';
import { useCourse } from '../course';
import { SPACE, styles } from '../theme';

const useStyles = styles(() => ({ part: { marginTop: SPACE[4], gap: SPACE[1] } }));
export default function Sprint() {
  const s = useStyles(), { team, from } = useLocalSearchParams<{ team: string; from: string }>(), known = useCourse(team), course = known?.course, opens = useOpens(team), one = over(course?.sprints as any).find((p) => p.from === Number(from));
  if (!course || !one) return <Sheet title={w.past}>{course ? <Empty title={w.noneEnded} /> : <Waiting what={w.past} />}</Sheet>;
  const unit = unitOf(course) as string, last = momentAt(course, one.until), titleOf = (n: number) => (course.byNumber.get(n)?.title as string | undefined) || b.ticket(n);
  const stood = (n: number) => { const ticket = course.byNumber.get(n); return ticket ? ((stoodAt(ticket, last) as { place: string } | null)?.place ?? '') : ''; };
  const tickets = (numbers: number[], marks = false) => (numbers.length ? <Rows>{numbers.map((n) => <Row key={n} title={titleOf(n)} more={marks ? (w.where as Record<string, string>)[stood(n)] : ''} onPress={() => opens(n)} />)}</Rows> : null);
  const part = (title: string, says: string, numbers: number[] = [], marks = false) => <View style={s.part}><Text of="strong" role="heading">{title}</Text><Text>{says}</Text>{tickets(numbers, marks)}</View>;
  return (
    <Sheet title={w.over(w.span(one, Date.now()))} kicker={w.brought(one, unit)}>
      {part(w.reached, one.goal ? w.goalIs(titleOf(one.goal), stood(one.goal) === 'proven') : w.noGoal)}
      {part(w.keptWhat, w.keptSays(one, unit), one.promised, true)}
      {one.promised.length ? part(w.between, one.added.length ? w.betweenSays(one, unit) : w.nothingBetween, one.added, true) : null}
      {part(w.returned, one.back.length ? w.backSays(one, unit) : w.nothingBack, one.back)}
      {one.promised.length ? part(w.heldUp, w.heldSays(one, long)) : null}
      {part(w.another, one.change ? w.change : one.reviewed ? w.noChange : one.kept < one.promise || one.back.length ? w.notSaid : w.noNeed, one.change ? [one.change] : [])}
    </Sheet>
  );
}
