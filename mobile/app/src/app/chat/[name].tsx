import { useLocalSearchParams } from 'expo-router';
import { Conversation } from '../../parts/Conversation';

export default function Chat() { const { name, at } = useLocalSearchParams<{ name: string; at?: string }>(); return <Conversation name={name} at={at} />; }
