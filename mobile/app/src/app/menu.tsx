// What has no place of its own in the bar: the chats with each agent, the team, the settings.
import { useRouter, type Href } from 'expo-router';
import { Badge } from '../parts/Badge';
import { Icon, type Sign } from '../parts/Icon';
import { Row, Rows } from '../parts/Row';
import { Sheet } from '../parts/Sheet';
import { useProject } from '../parts/Which';
import { useApp } from '../store';
import { useLook } from '../theme';
import { w } from '../words';

export default function Menu() {
  const c = useLook(), router = useRouter(), { team, names } = useProject(), unread = useApp((a) => (a.chats ?? []).reduce((n, x) => n + x.unread, 0));
  const go = (to: Href) => () => { router.back(); router.push(to); };
  const one = (sign: Sign, title: string, more: string, to: Href, tail?: string) => <Row title={title} more={more} tail={tail} lead={<Icon name={sign} color={c.ink} />} onPress={go(to)} />;
  return (
    <Sheet title={w.menu.title}>
      <Rows>
        {one('chat', w.menu.chats, w.menu.chatsWhy, '/chats', unread ? w.chats.others(unread) : undefined)}
        {names.map((n) => <Row key={n} title={names.length > 1 ? `${w.menu.team} · ${n}` : w.menu.team} more={w.menu.teamWhy} lead={<Icon name="agents" color={c.ink} />} onPress={go({ pathname: '/project/[name]', params: { name: n } })} />)}
        {one('settings', w.menu.settings, w.menu.settingsWhy, '/settings')}
      </Rows>
    </Sheet>
  );
}
