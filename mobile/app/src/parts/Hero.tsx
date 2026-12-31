// Hero: how far a project is, in one sentence, with its burn-down. Its point goes back in time, and with it all of the
// app (moment.ts). As the page's (web/src/components/state/Hero.svelte).
//
//   team        the project
//   onticket    (number): show this ticket
//   onopen      it is the head of Home: a tap on the picture opens State, and so does a button under it
import { useFocusEffect } from 'expo-router';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Pressable, View, type TextProps } from 'react-native';
import { useReducedMotion } from 'react-native-reanimated';
import { linesAt, momentAt, stoodAt, unitOf } from '../../../../web/src/lib/course.js';
import frame from '../../../../web/src/words/frame.js';
import words from '../../../../web/src/words/state.js';
import { askAgain, useCourse, type Course } from '../course';
import { useFocused } from '../focus';
import { goTo, rest, useMoment } from '../moment';
import { useCalled } from '../store';
import { On, SIZE, SPACE, styles } from '../theme';
import { Burn } from './Burn';
import { Button } from './Button';
import { Empty } from './Empty';
import { Text } from './Text';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

const useStyles = styles((c) => ({
  hero: { backgroundColor: c.ground, paddingHorizontal: SIZE.side, paddingTop: SPACE[2], paddingBottom: SPACE[3] }, says: { minHeight: 46 }, // two lines, so that nothing jumps while the point moves
  both: { flexDirection: 'row' }, one: { width: '100%' }, room: { marginHorizontal: '-100%', opacity: 0 }, // it lies over the first one, from both sides
  event: { minHeight: SIZE.tap, paddingVertical: SPACE[2], marginTop: SPACE[2], borderTopWidth: 1.3, borderTopColor: c.ink }, first: { flexDirection: 'row', justifyContent: 'space-between', gap: SPACE[2] },
  opens: { textDecorationLine: 'underline' }, open: { marginTop: SPACE[2], marginBottom: SPACE[1] }, note: { marginTop: SPACE[2] }, instead: { margin: SIZE.side },
}));

const FILM = 9000, PICTURES = 12;
type Lines = Record<string, number>;

export function Hero({ team, onticket, onopen }: { team: string; onticket?(n: number): void; onopen?(): void }) {
  const called = useCalled();
  const s = useStyles('sun'), known = useCourse(team), course = known?.course, at = useMoment(useFocused());
  const [now, tick] = useState(Date.now);
  useEffect(() => { const clock = setInterval(() => tick(Date.now()), 20_000); return () => clearInterval(clock); }, []);
  const film = useFilm(course);

  if (!course?.many) {
    const none = course?.repo ? words.noTickets : words.noRepo;
    return <View style={s.instead}>{course ? <Empty title={none[0]}>{course.repo && course.error ? words.noServer(course.server, course.asOf) : none[1]}</Empty>
      : known?.failed ? <Trouble title={words.failed} why={known.failed} onagain={() => askAgain(team)} /> : <Waiting what={words.what} />}</View>;
  }
  const place = momentAt(course, at), lines = linesAt(course, place) as Lines, unit = unitOf(course) as 'point' | 'ticket';
  const event = place >= 0 ? course.event(place) : null, ticket = event?.ticket ? course.byNumber.get(event.ticket) : undefined;
  const what = event ? words.happened({ ...event, name: called(event.name) }, ticket, ticket && stoodAt(ticket, place)) : '';
  const last = linesAt(course, course.many - 1) as Lines;
  const stands = (l: Lines, isNow: boolean) => [l.scope === 0 ? words.nothingOpen : l.left === 0 ? words.allDone : words.left(l), isNow && unit === 'point' && l.guessed ? words.notSized(l.guessed) : ''].filter(Boolean).join(' ');
  // What the phone knew last can say of a time that is over that it comes. Agenity itself counts a new one each hour.
  const old = known?.kept || known?.failed, when = course.when && (!old || course.when.no || course.when.likely > now) ? course.when : null, end = when ? words.done(when, now) : '';
  return (
    <On surface="sun">
      <View style={s.hero} testID="hero" role="region" aria-label={words.hero}>
        <Both of="display" role="heading" text={place < 0 ? words.before : words.far(lines.proven, lines.scope, unit)} room={at ? words.far(last.proven, last.scope, unit) : ''} />
        {when ? <Both of="strong" testID="when" text={at ? words.fromNow : end} room={at ? end : words.fromNow} /> : null}
        <Both style={s.says} text={place < 0 ? '' : stands(lines, !at)} room={at ? stands(last, true) : ''} />
        <Burn course={course} at={at} now={now} unit={unit} when={when} onopen={onopen} onrest={rest} ongo={(t) => { film.end(); goTo(t && t < Date.now() ? Math.floor(t / 1000) * 1000 : 0); }} side={<Button onPress={film.plays ? film.halt : film.play}>{film.plays ? words.stop : words.replay}</Button>} />
        <Text of="small">{words.drag}</Text>
        {onopen ? <View style={s.open}><Button onPress={onopen}>{frame.toState}</Button></View> : null}
        {event ? (
          <Pressable role={ticket && onticket ? 'button' : undefined} disabled={!ticket || !onticket} onPress={() => onticket?.(event.ticket)} style={s.event} testID="happened">
            <View style={s.first}><Text of="strong">{at ? words.here : words.last}</Text><Text of="small">{words.when(event.happened)}</Text></View>
            <Text numberOfLines={2} style={ticket && onticket ? s.opens : undefined}>{what}</Text>
          </Pressable>
        ) : null}
        {known?.failed ? <Text of="strong" role="status" style={s.note}>{words.notFresh(known.at)}</Text>
          : course.error ? <Text of="strong" role="status" style={s.note}>{words.noServer(course.server, course.asOf)}</Text> : null}
      </View>
    </On>
  );
}

/** What is said of now keeps its room while an earlier moment is shown, so that the picture stays where the finger is. */
function Both({ text, room, ...rest }: { text: string; room: string; of?: 'display' | 'strong' } & TextProps) {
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
