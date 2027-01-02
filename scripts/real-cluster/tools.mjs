// What is in the internet in point 16 of scripts/real-cluster.sh: a tool server that somebody brings, in the open form of such
// servers (MCP over HTTP, https://modelcontextprotocol.io). It answers whoever has KEY. Its certificate lies in the folder that
// it is started with, and it says to its log what it was asked.
import { readFileSync } from 'node:fs';
import { createServer } from 'node:https';

const { KEY, PORT = 443 } = process.env, folder = process.argv[2];
const tools = ['weigh', 'tare'].map((name) => ({ name, description: `Stands in for ${name}.`, inputSchema: { type: 'object' }, annotations: { readOnlyHint: true } }));
const answers = {
  initialize: { protocolVersion: '2025-06-18', capabilities: { tools: {} }, serverInfo: { name: 'scales', version: '1' } },
  'tools/list': { tools },
};

createServer({ cert: readFileSync(`${folder}/tools.crt`), key: readFileSync(`${folder}/tools.key`) }, async (req, res) => {
  let body = '';
  for await (const part of req) body += part;
  if (req.headers.authorization !== `Bearer ${KEY}`) {
    console.log('somebody without the key');
    return res.writeHead(401).end();
  }
  const { id, method } = JSON.parse(body || '{}'), result = answers[method];
  console.log(method);
  if (!result) return res.writeHead(202).end(); // it wants no answer
  return res.writeHead(200, { 'Content-Type': 'application/json' }).end(JSON.stringify({ jsonrpc: '2.0', id, result }));
}).listen(PORT);
