// Hero: how far a project is, in one sentence, with its burn-down. Its point goes back in time, and with it all of the
// app (moment.ts). As the page's (web/src/components/state/Hero.svelte).
//
//   team        the project
//   onticket    (number): show this ticket
//   onopen      it is the head of Home: a tap on the picture opens State, and so does a button under it
//   tile        it is the picture on Home's page of one project: a panel, with more in it (Burn.tsx). Its sentence stands for who does not see the picture
//   top, foot   what stands over that picture, and under it
import { useFocusEffect } from 'expo-router';
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { Pressable, View, type TextProps } from 'react-native';
import { useReducedMotion } from 'react-native-reanimated';
import { linesAt, momentAt, stoodAt, unitOf } from '../../../../web/src/lib/course.js';
import frame from '../../../../web/src/words/frame.js';
import once from '../../../../web/src/words/once.js';
import words from '../../../../web/src/words/state.js';
import { askAgain, useCourse, type Course } from '../course';
import { useFocused } from '../focus';
import { goTo, rest, useMoment } from '../moment';
import { useCalled } from '../store';
import { On, SIZE, SPACE, styles } from '../theme';
import { Burn, type Scaled } from './Burn';
import { Button } from './Button';
import { Empty } from './Empty';
import { Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

const useStyles = styles((c) => ({
  hero: { backgroundColor: c.ground, paddingHorizontal: SIZE.side, paddingTop: SPACE[2], paddingBottom: SPACE[3] }, says: { minHeight: 46 }, // two lines, so that nothing jumps while the point moves
  both: { flexDirection: 'row' }, one: { width: '100%' }, room: { marginHorizontal: '-100%', opacity: 0 }, // it lies over the first one, from both sides
  event: { minHeight: SIZE.tap, paddingVertical: SPACE[2], marginTop: SPACE[2], borderTopWidth: 1.3, borderTopColor: c.ink }, first: { flexDirection: 'row', justifyContent: 'space-between', gap: SPACE[2] },
  opens: { textDecorationLine: 'underline' }, open: { marginTop: SPACE[2], marginBottom: SPACE[1] }, note: { marginTop: SPACE[2] }, instead: { margin: SIZE.side }, tile: { backgroundColor: c.tint, paddingHorizontal: SPACE[3], paddingTop: SPACE[3], gap: SPACE[1] }, inTile: { borderTopWidth: 1, borderTopColor: c.line },
}));

const FILM = 9000, PICTURES = 12;
type Lines = Record<string, number>;
type Alone = { why: string; who: string; for: string; halt: string; of?: string; most?: number; since: number; until: number }; // nobody works on that ticket (internal/runtimehttp/alone.go)

type Props = { team: string; onticket?(n: number): void; onopen?(): void; tile?: Scaled; top?: ReactNode; foot?: ReactNode };
export function Hero({ team, onticket, onopen, tile, top, foot }: Props) {
  const called = useCalled();
  const ground = tile ? 'ground' : 'sun', s = useStyles(ground), known = useCourse(team), course = known?.course, at = useMoment(useFocused());
  const [now, tick] = useState(Date.now);
  useEffect(() => { const clock = setInterval(() => tick(Date.now()), 20_000); return () => clearInterval(clock); }, []);
  const film = useFilm(course);

  if (!course?.many) {
    const none = course?.repo ? (course.error ? [words.notRead, words.noServer(course.server, course.asOf)] : words.noTickets) : course?.error ? [words.notRead, course.error] : words.noRepo;
    return <View style={s.instead}>{course ? <Empty title={none[0]}>{none[1]}</Empty>
      : known?.failed ? <Trouble title={words.failed} why={known.failed} onagain={() => askAgain(team)} /> : <Waiting what={words.what} />}</View>;
  }
  const place = momentAt(course, at), lines = linesAt(course, place) as Lines, unit = unitOf(course) as 'point' | 'ticket';
  const event = place >= 0 ? course.event(place) : null, ticket = event?.ticket ? course.byNumber.get(event.ticket) : undefined;
  const what = event ? words.happened({ ...event, name: called(event.name) }, ticket, ticket && stoodAt(ticket, place)) : '';
  const last = linesAt(course, course.many - 1) as Lines;
  const stands = (l: Lines, isNow: boolean) => words.stands(l, unit, isNow);
  const planned = (course.lines.scope ?? []).some((n: number) => n > 0); // else there is no way to draw yet
  // What the phone knew last can say of a time that is over that it comes. Agenity itself counts a new one each hour.
  const old = known?.kept || known?.failed, when = course.when && (!old || course.when.no || course.when.likely > now) ? course.when : null, end = when ? words.done(when, now) : '';
  const says = place < 0 ? words.before : words.head(lines, unit), since = tile && planned && course.onceSince > course.at[0] ? course.onceSince : 0;
  const whys = [...new Set<string>((course.alone as Alone[]).map((a) => (['rests', 'halted'].includes(a.why) ? '' : words.why({ ...a, who: called(a.who), for: called(a.for) }, now))))]; // one reason for all of them is said here. Why an agent rests stands above the picture
  const note = known?.failed ? words.notFresh(known.at) : course.error ? words.noServer(course.server, course.asOf) : '';
  return (
    <On surface={ground}>
      <View style={[s.hero, tile && s.tile]} testID="hero" role="region" aria-label={tile ? `${words.hero}. ${says}` : words.hero}>
        {top}
        {tile && !at && course.alone.length ? <Text of="strong" testID="hero-alone">{[words.alone(course.alone.length), whys.length === 1 ? whys[0] : ''].filter(Boolean).join(' ')}</Text> : null}
        {tile ? null : <Both of="display" role="heading" text={says} room={at ? words.head(last, unit) : ''} />}
        {when ? <Both of={tile ? 'small' : 'strong'} testID="when" text={at ? words.fromNow : end} room={at ? end : words.fromNow} /> : null}
        {tile ? null : <Both style={s.says} text={place < 0 ? '' : stands(lines, !at)} room={at ? stands(last, true) : ''} />}
        {planned ? <Burn {...tile} course={course} at={at} now={now} unit={unit} when={when} onopen={onopen} onrest={rest} ongo={(t) => { film.end(); goTo(t && t < Date.now() ? Math.floor(t / 1000) * 1000 : 0); }} side={<Button onPress={film.plays ? film.halt : film.play}>{film.plays ? words.stop : words.replay}</Button>} /> : null}
        {planned ? <Text of="small" soft={!!tile}>{words.drag}</Text> : null}
        {foot}
        {since ? <Text of="small" testID="counts-since">{once.since(since)}</Text> : null}
        {tile && place >= 0 ? <Text of="small">{stands(lines, !at)}</Text> : null}
        {onopen ? <View style={s.open}><Button onPress={onopen}>{frame.toState}</Button></View> : null}
        {event ? (
          <Pressable role={ticket && onticket ? 'button' : undefined} disabled={!ticket || !onticket} onPress={() => onticket?.(event.ticket)} style={[s.event, tile && s.inTile]} testID="happened">
            <View style={s.first}><Text of="strong">{at ? words.here : words.last}</Text><Text of="small">{words.when(event.happened)}</Text></View>
            <Text numberOfLines={2} style={ticket && onticket ? s.opens : undefined}>{what}</Text>
          </Pressable>
        ) : null}
        {note ? <Text of="strong" role="status" style={s.note}>{note}</Text> : null}
      </View>
    </On>
  );
}

/** What is said of now keeps its room while an earlier moment is shown, so that the picture stays where the finger is. */
function Both({ text, room, ...rest }: { text: string; room: string; of?: 'display' | 'strong' | 'small' } & TextProps) {
  const s = useStyles('sun');
  return (
    <View style={s.both}>
      <View style={s.one}><Text {...rest}>{text}</Text></View>
      {room ? <View style={[s.one, s.room]} aria-hidden pointerEvents="none"><Text {...rest} role={undefined} testID={undefined}>{room}</Text></View> : null}
    </View>
  );
}

/** The film of the project: nine seconds from its first moment to now. Whoever wants less motion gets twelve pictures. */
function useFilm(course?: Course) {
  const calm = useReducedMotion(), [plays, setPlays] = useState(false), stop = useRef(() => {});
  const end = useCallback(() => { stop.current(); stop.current = () => {}; setPlays(false); }, []), halt = useCallback(() => { end(); rest(); }, [end]);
  useFocusEffect(useCallback(() => halt, [halt])); // it does not run on behind another screen
  function play() {
    if (!course) return;
    const begin = course.at[0], last = Math.max(Date.now(), course.at[course.many - 1]), ends = () => { goTo(0); halt(); };
    end(); setPlays(true);
    if (calm) {
      let n = 0;
      const show = () => { if (n > PICTURES) return ends(); goTo(begin + ((last - begin) * n++) / PICTURES); };
      const clock = setInterval(show, FILM / PICTURES);
      stop.current = () => clearInterval(clock);
      return show();
    }
    let frame = 0, from = 0;
    const show = (t: number) => { from ||= t; const part = (t - from) / FILM; if (part >= 1) return ends(); goTo(begin + (last - begin) * part); frame = requestAnimationFrame(show); };
    frame = requestAnimationFrame(show);
    stop.current = () => cancelAnimationFrame(frame);
  }
  return { plays, play, halt, end };
}
