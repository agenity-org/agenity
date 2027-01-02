// Sources: where it comes from what a project knows: the repository and the tickets, the pages that are pictures, the folders that this person
// has connected, and the databases that can help (docs/adr/0036, 0044, 0050, 0061, 0086). One reads here how it stands with each. What one
// connects, adds and takes away, one does on the page.
//
//   team    the project
//   known   what is known of it: ../library.ts
import { View } from 'react-native';
import { connection, mega, out, place, rests, scansWait, shut, stops, store, STORES } from '../../../../web/src/lib/elsewhere.js';
import { about, countsOf, unreadOf } from '../../../../web/src/lib/library.js';
import t from '../../../../web/src/words/library.js';
import there from '../../../../web/src/words/sources.js';
import { type From, type Known, type Scans } from '../library';
import { useReads } from '../reads';
import { whenWas } from '../said';
import { SIZE, SPACE, styles } from '../theme';
import { w } from '../words';
import { clock } from '../when';
import { Bar } from './Bar';
import { Empty } from './Empty';
import { Nowhere } from './Files';
import { Group } from './Group';
import { Row, Rows } from './Row';
import { B, Text } from './Text';
import { opened } from './TicketNow';
import { Trouble } from './Trouble';
import { Waiting } from './Waiting';

type Folder = { id: string; title: string; project?: string; files: number; unread: number; new?: boolean; state?: string; goes?: number; of?: number; url?: string };
type Connection = { id: string; kind?: string; at?: string; account: string; state?: string; until?: string; read?: string; reads?: boolean; places: Folder[]; beside?: Folder[] };
type Elsewhere = { connections: Connection[]; rests?: boolean };
type Stores = { stores: { for: string; name?: string; state?: string; waits?: number; since?: string; why?: string }[] };
const useStyles = styles((c) => ({ in: { marginHorizontal: SIZE.side, marginTop: SPACE[2] }, needs: { color: c.red }, one: { gap: SPACE[1], marginTop: SPACE[3] }, soft: { marginTop: SPACE[1] } }));
const number = (n: number) => n.toLocaleString(), words = { clock: (at?: string) => (at ? clock(at) : ''), say: number, when: (at: string) => whenWas(at) };

/** What one of them holds, how old that is, and what in it nobody can read here. */
function holds({ count, read, said }: From) {
  const all = (countsOf(count) as string[]).map((k) => t.counted(k, count[k], number(count[k]))).join(', '), not = unreadOf(count) as string[];
  return [all || t.empty, read ? t.read(whenWas(read)) : said ? '' : t.notRead, said, not.length ? t.unread(not.map((k) => [k, count[k], number(count[k])])) : ''].filter(Boolean).join('\n');
}
export function Sources({ team, known }: { team: string; known: Known }) {
  const s = useStyles(), { is, some, trouble, again } = known, live = !!is?.repo && !is.starts;
  const stores = useReads<Stores>(live && some ? about(team, 'stores') : ''), elsewhere = useReads<Elsewhere>(live ? `/sources?team=${encodeURIComponent(team)}` : '');
  if (is && !is.repo && !is.starts) return <Nowhere />;
  if (!is) return <View style={s.in}>{known.status === 404 ? <Empty title={w.library.notYet}>{w.places.oldLibrary}</Empty> : trouble ? <Trouble title={t.failedAll} why={trouble} onagain={again} /> : <Waiting what={t.looking} rows={4} />}</View>;
  return (
    <>
      {is.starts ? <View style={s.in}><Empty title={t.starts}>{some ? t.startsBefore : t.startsWhy}</Empty></View> : !some ? <View style={s.in}><Empty title={t.first}>{t.firstWhy}</Empty></View> : null}
      {some ? <View style={s.in}><Rows label={t.sources}>{is.sources.map((x) => <Row key={x.source} testID="source" title={(t.from as Record<string, string>)[x.source] ?? x.source} more={holds(x)} />)}</Rows></View> : null}
      {is.scans?.waiting ? <Group title={t.scans.title}><Pages scans={is.scans} /></Group> : null}
      {elsewhere.is ? <Connected of={elsewhere.is} /> : elsewhere.trouble && ![404, 503].includes(elsewhere.status) ? <Group title={there.title}><Trouble title={there.failed} why={elsewhere.trouble} onagain={elsewhere.again} /></Group> : null}
      {stores.is ? <Group title={t.stores.title}><Text of="small" soft>{t.stores.lede}</Text><Rows>{STORES.map((what) => {
        const one = stores.is!.stores.find((x) => x.for === what), key = what as keyof typeof t.stores.name;
        return <Row key={what} testID="store" title={one?.name || t.stores.name[key]} more={`${t.stores.does[key]}\n${store(one, what, words)}`} />;
      })}</Rows></Group> : null}
    </>
  );
}
function Pages({ scans }: { scans: Scans }) {
  const s = useStyles(), read = scans.pages - scans.waiting;
  return (
    <>
      <Bar label={t.scans.ofProject} part={read / scans.pages} says={t.scans.says(number(read), number(scans.pages))} more={scans.fetches ? '' : scansWait(scans, words)} />
      {scans.fetches ? <Bar label={t.scans.fetches} part={(scans.came ?? 0) / (scans.size || 1)} says={t.scans.megabytes(mega(scans.came ?? 0, number), mega(scans.size ?? 0, number))} /> : null}
      {scans.said ? <Text role="alert" style={s.needs}>{scans.said}</Text> : null}
    </>
  );
}
function Connected({ of }: { of: Elsewhere }) {
  const s = useStyles();
  const folders = (c: Connection, all: Folder[]) => <Rows>{all.map((p) => (
    <Row key={p.id} testID="folder" title={p.title} more={[p.project?.replace(/^https?:\/\//, ''), place(p, words)].filter(Boolean).join('\n')} role={p.url ? 'link' : undefined} onPress={opened(p.url ?? '')}>{p.state ? <Text style={s.needs}>{stops(c, p, words)}</Text> : null}</Row>
  ))}</Rows>;
  return (
    <Group title={there.title} foot={[of.rests ? there.rests : of.connections.length ? there.says : there.lede, w.places.atComputer].join(' ')}>
      {of.connections.map((c) => (
        <View key={c.id} style={s.one} testID="connection">
          <Text of="name" role="heading">{c.account}</Text>
          {connection(c, words) ? <Text of="small" soft={!(out(c) || rests(c) || shut(c))} style={(out(c) || rests(c) || shut(c)) && s.needs}>{connection(c, words)}</Text> : null}
          {c.places.length ? folders(c, c.places) : null}
          {c.beside?.length ? <><Text of="small"><B>{there.beside}</B></Text>{folders(c, c.beside)}</> : null}
        </View>
      ))}
      {of.connections.length ? null : <Text soft style={s.soft}>{there.none}</Text>}
    </Group>
  );
}
