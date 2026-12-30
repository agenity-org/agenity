// All parts on one page, for the tests of the screens: each in each of its states, on each surface.
import { useState, type ReactNode } from 'react';
import { ScrollView, View } from 'react-native';
import { Badge } from '../parts/Badge';
import { Bar } from '../parts/Bar';
import { Button } from '../parts/Button';
import { Card } from '../parts/Card';
import { Dots } from '../parts/Dots';
import { Empty } from '../parts/Empty';
import { Face } from '../parts/Face';
import { Group } from '../parts/Group';
import { Icon, LINES, type Sign } from '../parts/Icon';
import { Row, Rows } from '../parts/Row';
import { SayBox } from '../parts/SayBox';
import { OnOff, Switch } from '../parts/Switch';
import { B, Text } from '../parts/Text';
import { Trouble } from '../parts/Trouble';
import { Waiting } from '../parts/Waiting';
import { On, SPACE, useLook, type Surface } from '../theme';

const LONG = 'A very long title that somebody has written without thinking of a phone, Donaudampfschifffahrtsgesellschaft';
const none = () => {};
const Line = ({ children }: { children: ReactNode }) => <View style={{ flexDirection: 'row', flexWrap: 'wrap', gap: SPACE[2], alignItems: 'center' }}>{children}</View>;
const Ground = ({ children }: { children: ReactNode }) => <View style={{ backgroundColor: useLook().ground, padding: SPACE[4] }}>{children}</View>;

export default function Parts() {
  const c = useLook();
  const [text, write] = useState(''), [one, pick] = useState('a'), [on, turn] = useState(true);
  return (
    <ScrollView style={{ backgroundColor: c.ground }}>
      <Group title="Letters"><Text of="display">Display</Text><Text of="title">Title</Text><Text of="name">Name</Text><Text>Text and <B>strong</B></Text><Text soft>Soft</Text><Text of="small">Small</Text><Text of="tiny" soft>Tiny</Text></Group>
      {(['ground', 'ink', 'sun', 'night'] as Surface[]).map((surface) => (
        <Group key={surface} title={`Buttons on ${surface}`}>
          <On surface={surface}><Ground><Line>
            <Button onPress={none}>Plain</Button><Button full onPress={none}>Full</Button>{surface === 'sun' ? null : <Button full sun onPress={none}>Sun</Button>}<Button on onPress={none}>On</Button>
            <Button sign="mic" onPress={none}>Sign</Button><Button sign="close" label="Close" onPress={none} /><Button busy onPress={none}>Busy</Button><Button disabled onPress={none}>Off</Button><Button onPress={none}>{LONG}</Button>
          </Line></Ground></On>
        </Group>
      ))}
      <Group title="Rows" foot="What one has to know about them."><Rows>
        <Row title="Plain" tail="Behind it" /><Row title="It opens" more="More about it" lead={<Face of={{ name: 'Kim' }} />} onPress={none} /><Row title={LONG} more={LONG} tail={LONG} onPress={none} /><Row title="It cannot be taken back" danger onPress={none} />
        <Row title="On or off" tail={<OnOff label="On or off" value={on} onchange={turn} />} /><Row title="One of three"><Switch<string> label="One of three" options={[{ id: 'a', label: 'First' }, { id: 'b', label: 'Second' }, { id: 'c', label: 'Third' }]} value={one} onchange={pick} /></Row>
      </Rows></Group>
      <Group title="Cards"><View style={{ gap: SPACE[3] }}>
        <Card title="Card">Words in it.</Card><Card title={LONG} onPress={none}>It opens.</Card><Card title="It stands still" needs actions={<Button full onPress={none}>Go on</Button>}>Until you do something.</Card>
        <Card ask title="Shall we go on?" actions={<><Button full sun onPress={none}>Yes</Button><Button onPress={none}>No</Button></>}>The reason in one sentence.</Card>
      </View></Group>
      <Group title="States"><View style={{ gap: SPACE[3] }}>
        <Empty title="No tickets yet" action={<Button onPress={none}>Write one</Button>}>The Tech Lead writes them.</Empty><Trouble title="It could not be shown" why="Nobody answers." onagain={() => new Promise((done) => { setTimeout(done, 800); })} /><Waiting what="your tickets" />
        <Bar label="Memory" part={0.3} says="1.1 of 4 GB" more="Enough for two more." /><Bar label="Room" part={0.95} says="19 of 20 GB" needs /><Line><Badge count={1} /><Badge count={120} /></Line><Dots label="Working on it" />
        <Line><Face of={{ name: 'Agenity', itself: true }} /><Face of={{ name: 'ada', team: 'shop', lead: true }} /><Face of={{ name: 'kim', state: 'works' }} /></Line>
      </View></Group>
      <Group title="SayBox"><SayBox label="Message" placeholder="Message" value={text} onwrite={write} onsend={none} voice={<Button full sun sign="wave" label="Talk" onPress={none} />} /></Group>
      <Group title="Signs"><Line>{(Object.keys(LINES) as Sign[]).map((name) => <Icon key={name} name={name} color={c.ink} />)}</Line></Group>
    </ScrollView>
  );
}
