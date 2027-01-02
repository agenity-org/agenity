// InRow: one thing of the Inbox in a list: what it is, from whom and for which project, how it stands, and until when it is needed.
// What the page shows in its row (web/src/components/inbox/InRow.svelte), in the same words.
//
//   i         of GET /api/v1/inbox
//   show      the list in which it stands: open, asked or done
//   all       the list is of all projects, so the row says of which one it is
import { Pressable, View } from 'react-native';
import { whenIs } from '../../../../web/src/lib/inbox.js';
import frame from '../../../../web/src/words/frame.js';
import t from '../../../../web/src/words/inbox.js';
import type { Row } from '../inbox';
import { inOneLine, whenWas } from '../said';
import { useCalled } from '../store';
import { ROUND, SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import home from '../words/home.js';
import { Icon } from './Icon';
import { MessageSign } from './MessageSign';
import { ProjectMark } from './ProjectMark';
import { Text } from './Text';

export type Show = 'open' | 'asked' | 'done';
const useStyles = styles((c) => ({
  row: { flexDirection: 'row', gap: SPACE[3], minHeight: SIZE.tap, paddingVertical: SPACE[3], paddingHorizontal: SIZE.side }, pressed: { backgroundColor: c.tint }, over: { opacity: 0.75 },
  words: { flex: 1, minWidth: 0, gap: 2 }, under: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', columnGap: 6 }, name: { flexShrink: 1 },
  dot: { position: 'absolute', start: 6, top: 24, width: 8, height: 8, borderRadius: 4, backgroundColor: c.sea }, asked: { width: 32, height: 32, borderRadius: ROUND['round-s'], alignItems: 'center', justifyContent: 'center', backgroundColor: c.tint }, good: { backgroundColor: c.goodWash },
}));

/** Who it is, as the person calls them: '' where it is they themselves. */
export function useWho() {
  const called = useCalled();
  return (name = '') => (!name || name === 'you' ? '' : name.toLowerCase() === 'agenity' ? frame.agenity : called(name));
}

/** When it is needed, comes back or was: in words, and how near that is. */
export function timeOf(i: Row, show: Show, now = Date.now()): { says: string; near?: 'late' | 'soon' | 'good' } {
  const due = show === 'open' ? i.due : undefined, left = due ? Date.parse(due) - now : 0;
  if (i.later && i.group === 'later') return { says: t.again(whenIs(i.later)) };
  if (due) return left < 0 ? { says: t.overdue(whenIs(due)), near: 'late' } : { says: t.until(whenIs(due)), near: left < 864e5 ? 'soon' : undefined };
  if (show === 'asked' && i.answer) return { says: t.answered(whenWas(i.answer.at)), near: 'good' };
  return { says: show === 'asked' && i.about ? t.about(whenIs(i.about)) : whenWas((show === 'done' && i.ended) || i.at) };
}

export function InRow({ i, show, all, onPress }: { i: Row; show: Show; all: boolean; onPress(): void }) {
  const s = useStyles(), who = useWho(), asked = show === 'asked', fresh = !!i.unread && show !== 'done', time = timeOf(i, show), kind = (w.parts.messages as Record<string, string>)[i.kind] ?? i.kind;
  const stands = !asked || i.answer ? '' : i.state === 'gone' ? t.noAnswer : i.on ? t.worksOn(t.ticket(i.on.ticket), i.on.title ?? '') : i.step ? inOneLine(i.step, 140) : i.got ? t.got(who(i.to), whenWas(i.got)) : t.notGot(who(i.to));
  const says = show === 'done' && i.says ? (i.kind === 'answer' ? inOneLine(i.says, 160) : inOneLine(t.youSaid(i.says), 170)) : '';
  const waits = show === 'open' && i.group === 'waits' && !i.ended && (i.holds || i.over === 'acp') ? (i.holds ? t.holds(i.holds.tickets) : t.programWaits) : '';
  const names = [!asked && kind, asked ? who(i.to) && t.to(who(i.to)) : who(i.from), i.ticket && t.ticket(i.ticket)].filter(Boolean).join(' · ');
  return (
    <Pressable role="button" testID="in-row" onPress={onPress} style={({ pressed }) => [s.row, pressed && s.pressed]} aria-label={[fresh && t.unread, i.title, names, all && home.called(i.project), stands, says, waits, time.says].filter(Boolean).join('. ').replace(/\.\./g, '.')}>
      {fresh ? <View style={s.dot} /> : null}
      {asked ? <View style={[s.asked, !!i.answer && s.good]}><Icon name={i.answer ? 'check' : 'calendar'} size={18} color={i.answer ? s.c.good : s.c.soft} /></View> : <MessageSign kind={i.kind} />}
      <View style={s.words}>
        <Text of={fresh ? 'strong' : 'text'} soft={show === 'done'} numberOfLines={3}>{i.title}</Text>
        {asked && i.answer ? <Text of={i.answer.unread ? 'strong' : 'text'} numberOfLines={3}>{inOneLine(i.answer.text, 160)}</Text> : null}
        <View style={s.under}><Text of="small" soft style={s.name}>{names}</Text>{all && i.project ? <><ProjectMark name={i.project} /><Text of="small" soft numberOfLines={1} style={s.name}>{home.called(i.project)}</Text></> : null}</View>
        {stands || says ? <Text of="small" soft numberOfLines={2}>{stands || says}</Text> : null}
        {waits ? <Text of="small" style={{ color: s.c.red }}>{waits}</Text> : null}
        <Text of="small" soft={!time.near} style={time.near ? { color: time.near === 'late' ? s.c.red : time.near === 'soon' ? s.c.warn : s.c.good } : undefined}>{time.says}</Text>
      </View>
    </Pressable>
  );
}
