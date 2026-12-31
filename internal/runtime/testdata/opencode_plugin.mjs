// Runs the plugin with a session as OpenCode has it, and prints what it does. Its argument is the
// plugin, and on the input comes the case: {session, background, all, answer}, and in then what
// of that is different when OpenCode asks once more.
import { readFileSync } from "node:fs"
import { pathToFileURL } from "node:url"

const { session, background = [], all, answer, then } = JSON.parse(readFileSync(0, "utf8"))
let now = all
const did = { said: [] }
globalThis.fetch = async (url, { headers, body }) => {
  const { name, arguments: input } = JSON.parse(body).params
  Object.assign(did, { url, agent: headers["X-Chepherd-Agent"], sign: headers.Authorization, name, input })
  did.said.push(input)
  if (!answer) throw new Error("nobody is there")
  return { json: async () => ({ result: { content: [{ type: "text", text: JSON.stringify(answer) }] } }) }
}
let idle
const plugin = (await import(pathToFileURL(process.argv[2]))).default
await plugin.setup({
  options: { url: "http://agenity/mcp", agent: "ada" },
  session: {
    hook: async (name, callback) => {
      if (name === "experimental.idle") idle = callback
    },
    get: async ({ sessionID }) => ({ id: sessionID, ...session }),
    context: async () => now,
    synthetic: async ({ text }) => {
      did.hears = text
    },
  },
})
await idle({ sessionID: "s1", background })
if (then) {
  now = then.all ?? all
  await idle({ sessionID: "s1", background: then.background ?? [] })
}
console.log(JSON.stringify(did))
