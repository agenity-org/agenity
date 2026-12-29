import { Redirect } from 'expo-router';
import { state } from '../store';

export default function Index() { return <Redirect href={state().phase === 'ready' ? '/chats' : '/phone'} />; }
