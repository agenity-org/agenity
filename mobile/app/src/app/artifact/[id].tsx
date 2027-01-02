// One artifact: how it looks, its versions, its files, where it is used, where it stays and how it came (docs/adr/0068), as on the page
// (web/src/components/library/Artifact.svelte). One reads it here. What an agent made is foreign: a page of it is not run in the app, so it is
// looked at on the page, in the frame that runs nothing. Where it stays is said there, or in the conversation in which it was asked for.
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useEffect, useState, type ReactNode } from 'react';
import { ScrollView, View } from 'react-native';
import { looksLike } from '../../../../../web/src/lib/looks.js';
import t from '../../../../../web/src/words/artifacts.js';
import library from '../../../../../web/src/words/library.js';
import { canLook, fileAt, isTable, levelOf, lying, MOST, one, programName, rowsOf, type File, type Version, type Whole } from '../../artifacts';
import { Button } from '../../parts/Button';
import { Card } from '../../parts/Card';
import { Empty } from '../../parts/Empty';
import { Group } from '../../parts/Group';
import { Picture } from '../../parts/Picture';
import { Place } from '../../parts/Place';
import { ProjectMark } from '../../parts/ProjectMark';
import { Row, Rows } from '../../parts/Row';
import { Tabs } from '../../parts/Tabs';
import { Text } from '../../parts/Text';
import { opened } from '../../parts/TicketNow';
import { Trouble } from '../../parts/Trouble';
import { Waiting } from '../../parts/Waiting';
import { Words } from '../../parts/Words';
import { useReads, wordsOf } from '../../reads';
import { whenWas } from '../../said';
import { askText, useCalled } from '../../store';
import { ROUND, SIZE, SPACE, styles } from '../../theme';
import { w } from '../../words';
import home from '../../words/home.js';

const useStyles = styles((c) => ({
  in: { marginHorizontal: SIZE.side, gap: SPACE[3] }, tabs: { marginTop: SPACE[3] }, made: { flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', columnGap: SPACE[2] }, ticket: { alignItems: 'flex-start' }, look: { margin: SIZE.side, marginBottom: 0, gap: SPACE[2] },
  frame: { borderWidth: 1, borderColor: c.line, borderRadius: ROUND.round, overflow: 'hidden' }, text: { padding: SPACE[3] }, none: { padding: SPACE[3], borderRadius: ROUND.round, backgroundColor: c.tint, gap: SPACE[2] },
  row: { flexDirection: 'row' }, under: { borderTopWidth: 1, borderTopColor: c.line }, cell: { width: 130, paddingVertical: SPACE[2], paddingHorizontal: SPACE[3] }, head: { backgroundColor: c.tint },
  says: { marginHorizontal: SIZE.side, marginTop: SPACE[3], borderStartWidth: 3, borderStartColor: c.line, paddingStart: SPACE[3] }, step: { gap: 2, marginBottom: SPACE[3] },
}));
type Styles = ReturnType<typeof useStyles>;

export default function Artifact() {
  const s = useStyles(), { id } = useLocalSearchParams<{ id: string }>(), router = useRouter(), called = useCalled();
  const { is, trouble, status, again } = useReads<Whole>(one(id)), [asked, ask] = useState('');
  const a = is?.artifact, back = <Button onPress={() => (router.canGoBack() ? router.back() : router.replace('/library'))}>{t.back}</Button>;
  if (!is || !a) return <Place back title={t.tabs.artifacts}><View style={s.in}>{status === 404 ? <Empty title={t.gone} action={back}>{t.goneWhy}</Empty> : trouble ? <Trouble title={t.oneFailed} why={trouble} onagain={again} /> : <Waiting what={t.looking} rows={5} />}</View></Place>;
  const { versions, may, used = [] } = is, level = levelOf(a), waits = !!a.asked && !a.stays, wanted = !waits && !!a.wants && may.raise === 'gives';
  const at = (n?: number | string) => versions.find((v) => v.n === Number(n)), v = at(asked) ?? at((wanted && a.wants?.version) || a.version) ?? versions[0], first = versions.at(-1);
  const program = v.how === 'a2a' || !v.program ? '' : programName({ id: v.program, name: is.programs?.[v.program] || v.program }), message = used.find((u) => u.kind === 'message');
  const talk = (name = '', to = '') => () => router.push({ pathname: '/chat/[name]', params: { name, at: to } });
  const came = first && ((t.came as unknown as Record<string, [string, ...string[][]]>)[first.how ?? ''] ?? t.came.tool) as [string, ...string[][]] | undefined, lies = t.cameLies(a.last || versions[0].n);
  const step = (head: string, text: string) => <View key={head} style={s.step} role="listitem"><Text of="strong">{head}</Text><Text of="small" soft>{text}</Text></View>;
  return (
    <Place back title={a.title} field>
      <View style={s.in} testID="artifact-one">
        <View style={s.made}>{a.team ? <><ProjectMark name={a.team} /><Text of="small" soft>{home.called(a.team)}</Text></> : null}<Text of="small" soft>{[t.made(v.kind || a.kind, called(v.from), program), whenWas(v.at)].join(' · ')}</Text></View>
        {waits ? <Card title={t.stays.ask} actions={message?.with ? <Button full onPress={talk(message.with, message.id)}>{library.toMessage}</Button> : undefined}><Text>{a.closed ? t.stays.askClosed(called(a.from)) : t.stays.askWhy}</Text>{message?.with ? null : <Text of="small" soft>{w.places.atComputer}</Text>}</Card>
          : wanted ? <Card title={a.wants!.version ? t.raise.newer(a.wants!.version, a.version) : t.raise.wants(called(a.wants!.by))}><Text of="small" soft>{w.places.atComputer}</Text></Card> : null}
        {a.ticket && a.team ? <View style={s.ticket}><Button sign="board" label={t.ticket(a.ticket)} onPress={() => router.push({ pathname: '/ticket', params: { team: a.team!, number: a.ticket! } })}>{`#${a.ticket}`}</Button></View> : null}
      </View>
      {versions.length > 1 ? <View style={s.tabs}><Tabs label={t.version} options={versions.map((o) => ({ id: String(o.n), label: t.versionIs(o.n, o.n === a.version) }))} value={String(v.n)} onchange={ask} /></View> : null}
      <Look key={v.n} s={s} id={id} v={v} />
      {v.says ? <Text style={s.says}>{v.says}</Text> : null}
      <Group title={t.files}><Rows>{(v.files ?? []).map((f) => <Row key={f.name} title={f.name} more={t.size(f.size)} />)}</Rows></Group>
      <Group title={t.used}>{used.length ? <Rows>{used.map((u, i) => (
        u.kind === 'ticket' ? <Row key={i} title={t.ticket(u.number!)} onPress={() => router.push({ pathname: '/ticket', params: { team: u.team!, number: u.number! } })} />
          : u.kind === 'message' ? <Row key={i} title={t.message(called(u.with))} more={u.at && whenWas(u.at)} onPress={talk(u.with, u.id)} />
          : <Row key={i} title={t.inRepository} more={u.where} role={u.link ? 'link' : undefined} onPress={opened(u.link ?? '')} />
      ))}</Rows> : <Text soft>{t.usedNowhere}</Text>}</Group>
      {waits ? null : (
        <Group title={t.stays.title} foot={a.wants && may.raise === 'asks' ? a.wants.version ? t.raise.askedNewer(a.wants.version, a.version) : t.raise.asked : undefined}>
          <Text>{[level === 'mine' ? t.stays.mine : level === 'organization' ? t.stays.organization : t.sees.project, level === 'project' && !a.where ? t.stays.here : ''].filter(Boolean).join(' ')}</Text>
          {a.where ? <Row title={t.stays.kept.replace(/:$/, '')} more={a.where} role={a.link ? 'link' : undefined} onPress={opened(a.link ?? '')} /> : null}
        </Group>
      )}
      {came ? (
        <Group title={t.cameTitle}><View role="list">
          {came.slice(1).map((c, i) => step(c[0], [c[1], !i && first!.path && t.camePath(first!.path)].filter(Boolean).join(' ')))}
          {step(lies[0], lies[1])}{step(waits ? t.cameSees.mine : t.cameSees[level], a.asked ? t.cameAsked : t.cameNot)}
        </View></Group>
      ) : null}
    </Place>
  );
}

/** One version, large: a picture, a table with its rows, a text. With several files one chooses which. */
function Look({ s, id, v }: { s: Styles; id: string; v: Version }) {
  const files = lying(v.files ?? []).filter((f) => canLook(f.path)), [chosen, choose] = useState(''), file = files.find((f) => f.id === chosen) ?? files[0];
  return (
    <>
      {files.length > 1 ? <View style={s.tabs}><Tabs label={t.file} options={files.map((f) => ({ id: f.id, label: f.path }))} value={file.id} onchange={choose} /></View> : null}
      <View style={s.look} testID="artifact-look">{file ? <One key={file.id} s={s} id={id} v={v} file={file} /> : <Begins s={s} v={v}>{w.library.noLook}</Begins>}</View>
    </>
  );
}
const Begins = ({ s, v, children }: { s: Styles; v: Version; children: string }) => <View style={s.none}><Text>{children}</Text>{v.look?.words ? <><Text of="strong">{t.begins}</Text><Text of="small" soft>{v.look.words}</Text></> : null}</View>;
function One({ s, id, v, file }: { s: Styles; id: string; v: Version; file: File }) {
  const is = looksLike(file.path), drawn = is === 'picture' && !/\.svg$/i.test(file.path), there = is === 'page' || is === 'picture' && !drawn, path = fileAt(id, v.n, file.id), reads = !there && !drawn && file.size <= MOST;
  const [has, set] = useState<string | null>(null), [trouble, setTrouble] = useState(''), [turn, again] = useState(0);
  useEffect(() => {
    if (!reads) return;
    let here = true;
    setTrouble('');
    askText('GET', path).then((text) => { if (here) set(text); }, (e) => { if (here) setTrouble(wordsOf(e)); });
    return () => { here = false; };
  }, [path, reads, turn]);
  if (there) return <Begins s={s} v={v}>{w.library.pageThere}</Begins>;
  if (file.size > MOST) return <Begins s={s} v={v}>{w.library.tooLarge}</Begins>;
  if (drawn) return <Picture path={path} label={file.path} />;
  if (trouble) return <Trouble title={t.oneFailed} why={trouble} onagain={() => again(turn + 1)} />;
  if (has === null) return <Waiting what={file.path} rows={5} />;
  if (isTable(file.path)) return <Table s={s} label={file.path} content={has} />;
  return <View style={[s.frame, s.text]}>{is === 'words' ? <Words text={has} /> : <Text selectable>{has}</Text>}</View>;
}
function Table({ s, label, content }: { s: Styles; label: string; content: string }) {
  const { rows, more } = rowsOf(content), wide = Math.max(1, ...rows.map((r) => r.length));
  const line = (row: string[], y: number): ReactNode => <View key={y} style={[s.row, y ? s.under : s.head]}>{Array.from({ length: wide }, (_, x) => <View key={x} style={s.cell}><Text of={y ? 'small' : 'strong'}>{row[x] ?? ''}</Text></View>)}</View>;
  return <><ScrollView horizontal style={s.frame} role="region" aria-label={label}><View>{rows.map(line)}</View></ScrollView>{more ? <Text of="small" soft>{t.rowsCut(rows.length)}</Text> : null}</>;
}
