// More (docs/adr/0089): what has no place in the bar, in one list: new work and the projects, the person's own things, and the places of
// the organization. It lies behind their picture at the top right. As the page's (web/src/frame/MorePage.svelte).
//
// What the app does not have itself opens as the page in the browser of the phone, where this Agenity has an address that a browser can open.
// Where it has none, one sentence says where these places are.
import { useRouter } from 'expo-router';
import { write } from '../../../../web/src/lib/address.js';
import frame from '../../../../web/src/words/frame.js';
import me from '../../../../web/src/words/me.js';
import { take } from '../filter';
import { Group } from '../parts/Group';
import { Icon, type Sign } from '../parts/Icon';
import { Place } from '../parts/Place';
import { Row, Rows } from '../parts/Row';
import { opened } from '../parts/TicketNow';
import { useProject } from '../project';
import { useAgenity } from '../reads';
import { itself, useApp } from '../store';
import { useLook } from '../theme';
import { w } from '../words';
import { speakWith } from '../written';

const ORGANIZATION: [Sign, string, string][] = [['person', frame.users, 'users'], ['plug', frame.connectors, 'connectors'], ['cluster', frame.places, 'places'], ['settings', frame.rules, 'rules'], ['records', frame.records, 'records']];
export default function More() {
  const c = useLook(), router = useRouter(), { names } = useProject(), above = useApp((a) => itself(a.chats)), state = useApp((a) => a.line.state), address = useAgenity()?.address ?? '';
  const sign = (name: Sign) => <Icon name={name} color={c.ink} />;
  /** A place of the page, as a row that leads to it. */
  const there = (icon: Sign, title: string, place: string, more?: string) => { const opens = address ? opened(`${address}/app/${write(place)}`) : undefined; return <Row key={place} title={title} more={more} lead={sign(icon)} tail={opens && <Icon name="out" size={18} color={c.soft} />} beside role={opens && 'link'} onPress={opens} />; };
  return (
    <Place title={frame.more} back>
      <Group top><Rows label={frame.projects}>
        {above ? <Row title={frame.newWork} lead={sign('plus')} onPress={() => { speakWith(above.name); router.push({ pathname: '/chat/[name]', params: { name: above.name } }); }} /> : null}
        {names.length > 1 ? <Row title={frame.projects} lead={sign('project')} onPress={() => { take(''); router.dismissTo('/home'); }} /> : null}
        {names.length > 1 && address ? there('reload', frame.waits, 'waits') : null}
      </Rows></Group>
      <Group title={me.title}><Rows label={me.title}>
        <Row title={me.tabs.voice} lead={sign('mic')} onPress={() => router.push('/settings/speech')} />
        <Row title={me.tabs.tell} lead={sign('bell')} onPress={() => router.push('/settings/tell')} />
        <Row title={me.tabs.appearance} lead={sign('look')} onPress={() => router.push('/settings/look')} />
        <Row title={w.more.phone} more={w.settings.states[state]} lead={sign('phone')} onPress={() => router.push('/settings')} />
        {address ? there('person', me.tabs.profile, 'me', `${me.tabs.subscriptions}, ${me.tabs.devices}`) : null}
      </Rows></Group>
      <Group title={frame.organization} foot={address ? w.more.inBrowser : w.more.onComputer}><Rows label={frame.organization}>{ORGANIZATION.map(([icon, name, place]) => there(icon, name, place))}</Rows></Group>
    </Place>
  );
}
