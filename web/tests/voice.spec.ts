// With which voice a person talks: the choice in Settings (SetupVoice, which the setup shows too),
// and the browser that steps in when the chosen voice is not there.
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test, expect, type Page } from "@playwright/test";
import { agent, standIn, type StandIn } from "./stand-in";
import { paleTexts } from "./contrast";
import { agenity, dashboard, endAll, listening, notBuilt, soon } from "./program";
import { MICROPHONE, voice, withVoice } from "./browser-voice";
import { wav } from "../src/lib/speech.js";

let api: StandIn;
let pageErrors: string[];
const NONE = "No voice", BROWSERS = "Your browser's voice", NATURAL = "Natural voice", PRIVATE = "Private voice", RENTED = "Natural voice on a rented card", OWN = "Your own service";
const IOGRID = { place: "iogrid", voice: "better" }, SMALL = { voice: "small", place: "here" }, BROWSER = { voice: "browser", place: "browser" }, NOBODY = { voice: "", place: "" };

test.use(MICROPHONE);
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent("lead", { team: "shop", role: "orchestrator" })];
  pageErrors = [];
  page.on("pageerror", (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  await endAll();
  expect(pageErrors, "errors on the page").toEqual([]);
});

const box = (page: Page) => page.getByTestId("setup-voice");
const card = (page: Page, name: string) => box(page).locator(".card").filter({ has: page.locator("b", { hasText: new RegExp(`^${name}$`) }) });
const radio = (page: Page, name: string) => card(page, name).getByRole("radio");
const pick = (page: Page, name: string) => card(page, name).locator("b").click();
const more = (page: Page) => box(page).getByText("More voices").click();
const press = (page: Page, name: string) => box(page).getByRole("button", { name, exact: true });
const state = (page: Page) => page.getByTestId("voice-state");
const at = (voice: string, place: string) => api.voice.voices.find((v: any) => v.id === voice).at.find((p: any) => p.place === place);
/** The account that pays is there already. */
const connected = () => { for (const f of ["needs_key", "connect"]) delete at("better", "iogrid")[f]; };
const pale = (page: Page) => paleTexts(page, '[data-testid="setup-voice"]');

/** Opens Settings, Voice. */
async function choice(page: Page) {
  await page.getByLabel(/^(Account menu|More controls)$/).click();
  await page.getByRole("menuitem", { name: "Settings" }).click();
  await page.getByRole("button", { name: "♪ Voice" }).click();
  await expect(card(page, NONE)).toBeVisible();
}
async function opens(page: Page, can = {}) {
  await withVoice(page, can);
  await page.goto(api.url + "/app/");
}
/** What the chosen voice does with a sound and with a sentence. */
async function chosenOne(page: Page, words: string) {
  const said: string[] = [];
  await page.route("**/api/v1/speech/listen*", (route) => route.fulfill({ json: { text: words } }));
  await page.route("**/api/v1/speech/say", (route) => { said.push(route.request().postDataJSON().text); return route.fulfill({ contentType: "audio/wav", body: Buffer.from(wav(voice(0.5))) }); });
  return said;
}

test("one question with three answers, and the first voice is there already", async ({ page }) => {
  await opens(page);
  await choice(page);
  await expect(box(page).getByRole("radio")).toHaveCount(3);
  await expect(radio(page, BROWSERS)).toBeChecked();
  await expect(press(page, "Try it")).toBeVisible();
  for (const word of ["key", "Address", "Model", "apart"]) await expect(box(page), "nothing that a person has to know first").not.toContainText(word);
  await expect(box(page).locator("input:not([type=radio])")).toHaveCount(0);
  await more(page);
  await expect(box(page).getByRole("radio")).toHaveCount(6);
  expect(api.voices).toEqual([]);
  expect(await pale(page)).toEqual([]);
});

test("what this browser cannot do stands there before the choice", async ({ page }) => {
  await opens(page, { hears: false });
  await choice(page);
  await expect(card(page, BROWSERS)).toContainText("This browser reads the answers to you, but it cannot listen. Chrome, Edge and Safari can.");
});

test("a click is enough: no voice, and the one of the browser again", async ({ page }) => {
  await opens(page);
  await choice(page);
  await pick(page, NONE);
  await expect.poll(() => api.voices).toEqual([{ listen: NOBODY, speak: NOBODY }]);
  await expect(press(page, "Try it"), "there is nothing to try").toHaveCount(0);
  await page.keyboard.press("Escape");
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(page.getByTestId("transcript-compose")).toBeVisible();
  await expect(page.getByTestId("talk-aloud")).toHaveCount(0);

  await page.reload();
  await choice(page);
  await expect(radio(page, NONE)).toBeChecked();
  await pick(page, BROWSERS);
  await expect.poll(() => api.voices.at(-1)).toEqual({ listen: BROWSER, speak: BROWSER });
  await page.keyboard.press("Escape");
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(page.getByTestId("talk-aloud")).toHaveAccessibleName("Speak with your lead");
});

test("the natural voice asks for one click and a yes at ioGrid, and nobody types a key", async ({ page, context }) => {
  await context.route("https://iogrid.example/**", (route) => route.fulfill({ contentType: "text/html", body: "<h1>Agenity asks. Code ABCD</h1>" }));
  await opens(page);
  await choice(page);
  await expect(card(page, NATURAL), "the price stands there before the choice").toContainText("GRID for an hour of talking");
  await pick(page, NATURAL);
  await expect(card(page, BROWSERS), "this one goes on until then").toContainText("In use");
  await expect(box(page).locator("input:not([type=radio])")).toHaveCount(0);
  const opened = context.waitForEvent("page");
  await press(page, "Connect ioGrid").click();
  const theirs = await opened;
  await expect(theirs.getByRole("heading")).toHaveText("Agenity asks. Code ABCD");
  expect(await theirs.evaluate(() => window.opener), "that page cannot reach ours").toBeNull();
  await expect(card(page, NATURAL)).toContainText("Say yes on the page of ioGrid. It shows the code ABCD.");
  await expect(card(page, NATURAL).getByRole("link", { name: "Open that page again" })).toHaveAttribute("href", "https://iogrid.example/yes?code=ABCD");
  expect(await pale(page)).toEqual([]);
  api.connects("no");
  await expect(card(page, NATURAL).getByRole("alert")).toHaveText("The answer at ioGrid was no.");
  expect(api.voices).toEqual([]);
  await press(page, "Connect ioGrid").click();
  await expect(card(page, NATURAL)).toContainText("Say yes on the page of ioGrid.");
  api.connects("yes");
  await expect(state(page), "the yes is enough").toHaveText("It is ready.");
  expect(api.voices).toEqual([{ listen: IOGRID, speak: IOGRID }]);
  await expect(box(page)).not.toContainText("In use");
});

test("a page that is loaded again while ioGrid asks still sees the yes", async ({ page, context }) => {
  await context.route("https://iogrid.example/**", (route) => route.fulfill({ body: "" }));
  await opens(page);
  await choice(page);
  await pick(page, NATURAL);
  await press(page, "Connect ioGrid").click();
  await expect(card(page, NATURAL)).toContainText("Say yes on the page of ioGrid.");
  await page.reload();
  await choice(page);
  await pick(page, NATURAL);
  await expect(card(page, NATURAL)).toContainText("Say yes on the page of ioGrid. It shows the code ABCD.");
  api.connects("yes");
  await expect(press(page, "Switch it on")).toBeVisible();
  await press(page, "Switch it on").click();
  await expect(state(page)).toHaveText("It is ready.");
});

test("who picks another voice while ioGrid asks keeps that one", async ({ page, context }) => {
  await context.route("https://iogrid.example/**", (route) => route.fulfill({ body: "" }));
  await opens(page);
  await choice(page);
  await pick(page, NATURAL);
  await press(page, "Connect ioGrid").click();
  await expect(card(page, NATURAL)).toContainText("Say yes on the page of ioGrid.");
  await pick(page, NONE);
  await expect.poll(() => api.voices).toEqual([{ listen: NOBODY, speak: NOBODY }]);
  api.connects("yes");
  await page.waitForTimeout(2500);
  expect(api.voices.length).toBe(1);
  await pick(page, NATURAL);
  await expect(state(page)).toHaveText("It is ready.");
});

test("a voice that cannot connect an account asks for its key, which goes only where keys are kept", async ({ page }) => {
  Object.assign(at("better", "iogrid"), { connect: undefined, get_key: "https://iogrid.example/keys" });
  await opens(page);
  await choice(page);
  await expect(card(page, NATURAL), "the price stands there before the choice").toContainText("GRID for an hour of talking");
  await pick(page, NATURAL);
  await expect(card(page, BROWSERS), "this one goes on until then").toContainText("In use");
  await expect(card(page, NATURAL).getByRole("link", { name: "Get one at ioGrid" })).toHaveAttribute("href", "https://iogrid.example/keys");
  await expect(press(page, "Connect")).toBeDisabled();
  await box(page).getByLabel("Your ioGrid key").fill("bad");
  await press(page, "Connect").click();
  await expect(box(page).getByRole("alert")).toHaveText("the key was refused");
  expect(await pale(page)).toEqual([]);
  expect(api.voices).toEqual([]);
  await box(page).getByLabel("Your ioGrid key").fill("good");
  await press(page, "Connect").click();
  await expect(state(page)).toHaveText("It is ready.");
  expect(api.voices).toEqual([{ listen: IOGRID, speak: IOGRID }]);
  expect(api.vault.map((v) => v.provider)).toEqual(["iogrid-api"]);
  await expect(box(page)).not.toContainText("In use");
});

test("with an account that is there already the natural voice is one click, and says when it is away", async ({ page }) => {
  connected();
  await opens(page);
  await choice(page);
  await pick(page, NATURAL);
  await expect(state(page)).toHaveText("It is ready.");
  expect(api.voices).toEqual([{ listen: IOGRID, speak: IOGRID }]);
  for (const half of ["listen", "speak"]) api.voice[half] = { ...api.voice[half], state: "failed", reason: "No computer at ioGrid has this voice at the moment." };
  await page.reload();
  await choice(page);
  await expect(state(page)).toHaveText("No computer at ioGrid has this voice at the moment. Until it works, your browser does it.");
  await press(page, "Try again").click();
  await expect(state(page)).toHaveText("It is ready.");
});

test("an installation that brings a voice asks nobody for an account", async ({ page }) => {
  api.voice.voices.unshift({ id: "provider:ours", name: "Our voice", about: "The speech service that this installation brings.", listens: {}, speaks: {}, at: [{ place: "service", about: "What you say goes to this service." }] });
  const ours = { voice: "provider:ours", place: "service", name: "Our voice", languages: [], state: "ready" };
  api.voice.listen = api.voice.speak = ours;
  await opens(page);
  await choice(page);
  await expect(box(page).getByRole("radio")).toHaveCount(3);
  await expect(radio(page, "Our voice")).toBeChecked();
  await expect(state(page)).toHaveText("It is ready.");
  await more(page);
  await expect(card(page, NATURAL)).toBeVisible();
});

test("who changes their mind while a choice is on its way gets the last one", async ({ page }) => {
  connected();
  await opens(page);
  await choice(page);
  let release = () => {}, puts = 0;
  const held = new Promise<void>((done) => { release = done; });
  await page.route("**/api/v1/voice", async (route) => { if (route.request().method() === "PUT" && !puts++) await held; return route.fallback(); });
  await pick(page, NATURAL);
  await expect.poll(() => puts).toBe(1);
  await pick(page, BROWSERS);
  release();
  await expect.poll(() => api.voices).toEqual([{ listen: IOGRID, speak: IOGRID }, { listen: BROWSER, speak: BROWSER }]);
  await expect(radio(page, BROWSERS)).toBeChecked();
  await expect(box(page)).not.toContainText("In use");
});

for (const size of [{ width: 1280, height: 900 }, { width: 390, height: 800 }]) {
  test(`the private voice: what it needs, how far it is, and a person tries it, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    const said = await chosenOne(page, "The coffee is hot.");
    await opens(page, { hears: false, speaks: false });
    await choice(page);
    await page.screenshot({ path: info.outputPath("choice.png") });
    await more(page);
    await pick(page, PRIVATE);
    await expect(card(page, PRIVATE), "what it needs, before it starts").toContainText("2 GB of memory");
    await expect(card(page, PRIVATE)).toContainText("What you say stays on the machine");
    expect(api.voices, "nothing starts before the person says so").toEqual([]);
    expect(await pale(page)).toEqual([]);
    const wide = await box(page).evaluate((e) => [e.scrollWidth, e.clientWidth]);
    expect(wide[1], "there is room to read, on a phone too").toBeGreaterThan(300);
    expect(wide[0], "nothing sticks out").toBeLessThanOrEqual(wide[1]);
    expect((await card(page, NONE).boundingBox())!.height, "the cards are short").toBeLessThan(80);

    await press(page, "Switch it on").click();
    await expect(state(page)).toHaveText("It is starting. It fetches its models, only this once: 12 of 708 MB are here. Until then your browser does it.");
    expect(api.voices).toEqual([{ listen: SMALL, speak: SMALL }]);
    for (const half of ["listen", "speak"]) api.voice[half] = { ...api.voice[half], state: "ready", reason: undefined };
    await expect(state(page), "it looks again by itself").toHaveText("It is ready.");

    await press(page, "Try it").click();
    const tries = page.getByTestId("voice-try");
    await expect(tries).toContainText("You hear: “Hello. This is how I sound.”");
    await expect(tries).toContainText("Now say a sentence. Private voice turns your speech into text.");
    await expect(tries).toHaveText("You said: “The coffee is hot.”");
    expect(said.join(" ")).toBe("Hello. This is how I sound.");
    await page.screenshot({ path: info.outputPath("tried.png") });
    expect(await pale(page)).toEqual([]);
  });
}

test("a rented graphics card: what it costs, the account, and what it waits for", async ({ page }) => {
  await opens(page);
  await choice(page);
  await more(page);
  await expect(card(page, RENTED)).toContainText("also when nobody talks");
  await pick(page, RENTED);
  await expect(card(page, RENTED)).toContainText("It belongs to somebody else.");
  api.voiceWaits = "It waits for a computer with a graphics card at ioGrid. No computer is free now.";
  await press(page, "Connect ioGrid").click();
  await expect(card(page, RENTED)).toContainText("Say yes on the page of ioGrid.");
  api.connects("yes");
  await expect(press(page, "Switch it on"), "it costs by the hour, so the yes at ioGrid is not enough").toBeVisible();
  expect(api.voices).toEqual([]);
  await press(page, "Switch it on").click();
  await expect(state(page)).toContainText("It waits for a computer with a graphics card at ioGrid.");
  expect(await pale(page)).toEqual([]);
});

test("what does not fit cannot be chosen, and says why", async ({ page }) => {
  at("small", "here").missing = "This machine has 1.0 GB of memory. It needs 2.0 GB.";
  Object.assign(at("better", "iogrid"), { missing: "ioGrid does not answer.", needs_key: undefined });
  await opens(page);
  await choice(page);
  await more(page);
  for (const [name, why] of [[PRIVATE, "This machine has 1.0 GB of memory. It needs 2.0 GB."], [NATURAL, "ioGrid does not answer."]]) {
    await expect(radio(page, name)).toBeDisabled();
    await expect(card(page, name)).toContainText("Not possible here yet: " + why);
  }
  expect(await pale(page)).toEqual([]);
});

test("a service of one's own, and what it cannot do the browser does", async ({ page }) => {
  const own = { voice: "own", place: "service" }, field = (label: string) => box(page).getByLabel(label, { exact: true });
  await opens(page);
  await choice(page);
  await more(page);
  await pick(page, OWN);
  await expect(press(page, "Switch it on")).toBeDisabled();
  for (const [label, text] of [["Address", "https://voice.example.com/v1"], ["Key, if it needs one", "my-key"], ["Model that listens", "ear"]]) await field(label).fill(text);
  await press(page, "Switch it on").click();
  await expect(state(page)).toContainText("Listening: It is ready.");
  await expect(state(page)).toContainText("Reading out: Your browser does it.");
  expect(api.voices.at(-1)).toEqual({ listen: own, speak: BROWSER, own: { address: "https://voice.example.com/v1", listen: "ear", speak: "", voice: "", key: "my-key" } });
  await expect(field("Key, if it needs one")).toHaveValue("");

  await page.reload();
  await choice(page);
  await expect(field("Address"), "it is open where it is").toHaveValue("https://voice.example.com/v1");
  await expect(field("Key, if it needs one")).toHaveAttribute("placeholder", "It is stored");
  await expect(press(page, "Save")).toHaveCount(0);
  await field("Model that speaks").fill("mouth");
  await expect(press(page, "Save"), "the name of its voice is missing").toBeDisabled();
  await field("Name of its voice").fill("anna");
  await press(page, "Save").click();
  await expect(state(page)).toHaveText("It is ready.");
  expect(api.voices.at(-1)).toMatchObject({ listen: own, speak: own });
  await field("Address").fill("https://other.example.com/v1");
  await expect(field("Key, if it needs one"), "the key belongs to its address").toHaveAttribute("placeholder", "");
});

test("a mix from before is said in words, and the next choice ends it", async ({ page }) => {
  api.voice = { ...api.voice, chosen: true, listen: { ...SMALL, name: PRIVATE, languages: ["en"], state: "ready" }, speak: { ...NOBODY, name: "", languages: [], state: "off" } };
  await opens(page);
  await choice(page);
  await expect(page.getByTestId("voice-mix")).toHaveText("Now Private voice listens, and nobody reads the answers out.");
  await pick(page, BROWSERS);
  await expect(page.getByTestId("voice-mix")).toHaveCount(0);
  expect(api.voices).toEqual([{ listen: BROWSER, speak: BROWSER }]);
});

test("one that does not come up says why, and can be started again", async ({ page }) => {
  const failed = { ...SMALL, name: PRIVATE, languages: ["en"], state: "failed", reason: "It ran out of memory. It gets 2.0 GB." };
  api.voice = { ...api.voice, chosen: true, listen: failed, speak: failed };
  await opens(page);
  await choice(page);
  await expect(state(page)).toHaveText("It ran out of memory. It gets 2.0 GB. Until it works, your browser does it.");
  await press(page, "Try again").click();
  await expect(state(page)).toContainText("It is starting.");
  expect(api.voices).toEqual([{ listen: SMALL, speak: SMALL }]);
});

test("when the daemon refuses a choice, or does not answer, the page says it", async ({ page }) => {
  await opens(page);
  let down = true;
  await page.route("**/api/v1/voice", (route) => (route.request().method() === "PUT" ? route.fulfill({ status: 400, json: { error: "Private voice cannot be used yet: podman does not answer." } }) : down ? route.abort() : route.fallback()));
  await page.getByLabel("Account menu").click();
  await page.getByRole("menuitem", { name: "Settings" }).click();
  await page.getByRole("button", { name: "♪ Voice" }).click();
  await expect(box(page).getByRole("alert")).toContainText("Agenity does not answer. Try again in a moment.");
  down = false;
  await box(page).getByRole("button", { name: "Try again" }).click();
  await more(page);
  await pick(page, PRIVATE);
  await press(page, "Switch it on").click();
  await expect(card(page, PRIVATE).getByRole("alert")).toHaveText("Private voice cannot be used yet: podman does not answer.");
  await expect(card(page, BROWSERS), "all stays as it was").toContainText("In use");
  await pick(page, NONE);
  await expect(card(page, NONE).getByRole("alert")).toContainText("podman does not answer.");
  await expect(press(page, "Try again")).toBeVisible();
});

test("what the daemon said before a choice does not come back after it", async ({ page }) => {
  await opens(page);
  await choice(page);
  await more(page);
  await pick(page, PRIVATE);
  await press(page, "Switch it on").click();
  await expect(state(page)).toContainText("It is starting.");
  let release = () => {}, asked = 0;
  const held = new Promise<void>((done) => { release = done; }), old = structuredClone(api.voice);
  await page.route("**/api/v1/voice", async (route) => {
    if (route.request().method() !== "GET") return route.fallback();
    asked++; await held; return route.fulfill({ json: old });
  });
  await expect.poll(() => asked, "it looks how far the voice is").toBe(1);
  await pick(page, NONE);
  await expect.poll(() => api.voices.at(-1)).toEqual({ listen: NOBODY, speak: NOBODY });
  const answered = page.waitForResponse("**/api/v1/voice");
  release();
  await (await answered).finished();
  await page.waitForTimeout(200);
  await expect(radio(page, NONE)).toBeChecked();
  await expect(box(page)).not.toContainText("In use");
});

test("while the chosen voice starts the browser does it, and the page says so once", async ({ page }) => {
  const starting = { ...SMALL, name: PRIVATE, languages: ["en"], state: "starting", reason: "Its program is starting." };
  api.voice = { ...api.voice, chosen: true, listen: starting, speak: starting };
  const said = await chosenOne(page, "The coffee is hot.");
  const comes = (body: string) => { api.messages.push({ id: "t" + body, author: "lead", body, created_at: new Date().toISOString() }); api.news(); };
  const line = page.getByTestId("talk-aloud-state").getByRole("status"), LISTENS = "Listening. A short pause sends what you said.";
  const read = () => page.evaluate(() => (window as any).read), ends = () => page.evaluate(() => (window as any).speechSynthesis.ends());
  await opens(page);
  await page.getByRole("tab", { name: "Talk" }).click();
  await page.getByTestId("talk-aloud").click();
  await expect(line).toHaveText("Private voice is still starting, so your browser listens meanwhile. " + LISTENS);
  await page.evaluate(() => (window as any).ears.at(-1).hears("Good morning"));
  await expect(line).toHaveText(LISTENS);
  comes("Good morning to you.");
  await expect.poll(read).toEqual(["Good morning to you."]);
  await ends();
  await expect(line, "it was said already").toHaveText(LISTENS);

  api.voice.listen = api.voice.speak = { ...starting, state: "ready", reason: undefined };
  await page.getByRole("button", { name: "Stop", exact: true }).click();
  await page.getByTestId("talk-aloud").click();
  await expect(page.getByTestId("talk-aloud-state")).toContainText("Private voice turns your speech into text.");
  comes("Now I sound better.");
  await expect.poll(() => said).toEqual(["Now I sound better."]);
  expect(await read()).toEqual(["Good morning to you."]);
});

test("it listens in the click already, and does not wait for the daemon", async ({ page }) => {
  await opens(page);
  await page.getByRole("tab", { name: "Talk" }).click();
  await expect(page.getByTestId("talk-aloud")).toBeVisible();
  await page.route("**/api/v1/speech", () => {}); // it never answers
  const began = await page.getByTestId("talk-aloud").evaluate((b: HTMLElement) => { b.click(); return (window as any).ears.filter((e: any) => e.on).length; });
  expect(began).toBe(1);
});

test("who switches it off in the middle of a conversation is not listened to any more", async ({ page }) => {
  await opens(page);
  await page.getByRole("tab", { name: "Talk" }).click();
  await page.getByTestId("talk-aloud").click();
  const ears = () => page.evaluate(() => (window as any).ears.filter((e: any) => e.on).length);
  await expect.poll(ears).toBe(1);
  await choice(page);
  await pick(page, NONE);
  await expect(page.getByTestId("talk-aloud-state")).toHaveCount(0);
  expect(await ears()).toBe(0);
});

test("the real program: a service of one's own, chosen in Settings, tried, and its key stays in the daemon", async ({ page }) => {
  test.skip(notBuilt, "the program is not built");
  const KEY = "the-key-of-my-voice", asked: { path: string; key?: string; body: string }[] = [];
  const port = await listening(createServer(async (req, res) => {
    const parts: Buffer[] = [];
    for await (const part of req) parts.push(part as Buffer);
    asked.push({ path: req.url!, key: req.headers.authorization, body: Buffer.concat(parts).toString("latin1") });
    if (req.url!.endsWith("/transcriptions")) return res.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify({ text: "The coffee is hot." }));
    res.writeHead(200, { "content-type": "audio/mpeg" }).end(Buffer.from(wav(voice(0.7))));
  }));
  const register = mkdtempSync(join(tmpdir(), "agenity-register-"));
  try {
    writeFileSync(join(register, "better.yaml"), `version: agenity.org/v1
kind: voice
id: better
name: Natural voice
about: It is not there in this test.
suggest: true
listens: {model: ear}
at: [{place: iogrid, address: "http://127.0.0.1:1", account: iogrid-api}]
`);
    const a = await agenity("local", { AGENITY_REGISTER_DIR: register }), seen: string[] = [];
    page.on("response", async (r) => { if (/json|script|html/.test(r.headers()["content-type"] || "")) seen.push(await r.text().catch(() => "")); });
    await dashboard(page, a, `http://127.0.0.1:${a.port}`);
    await choice(page);
    await expect(box(page).getByRole("radio")).toHaveCount(3);
    await expect(card(page, NATURAL)).toContainText("Not possible here yet: ioGrid does not answer.");
    await more(page);
    await expect(card(page, PRIVATE), "agents run without containers here").toContainText("Not possible here yet: ");
    await pick(page, OWN);
    for (const [label, text] of [["Address", `http://127.0.0.1:${port}/v1`], ["Key, if it needs one", KEY], ["Model that listens", "ear"], ["Model that speaks", "mouth"], ["Name of its voice", "anna"]]) await box(page).getByLabel(label, { exact: true }).fill(text);
    await press(page, "Switch it on").click();
    await expect(state(page)).toHaveText("It is ready.", soon);
    await press(page, "Try it").click();
    await expect(page.getByTestId("voice-try")).toHaveText("You said: “The coffee is hot.”", soon);
    const spoken = asked.filter((x) => x.path === "/v1/audio/speech").map((x) => JSON.parse(x.body)).filter((x) => x.input); // the others ask who is there
    expect(spoken.map((x) => [x.model, x.voice, x.input])).toEqual([["mouth", "anna", "Hello."], ["mouth", "anna", "This is how I sound."]]);
    expect(new Set(asked.map((x) => x.key))).toEqual(new Set(["Bearer " + KEY]));
    await page.reload();
    await choice(page);
    await expect(state(page), "it is kept").toHaveText("It is ready.", soon);
    expect(seen.join("\n"), "the key stays in the daemon").not.toContain(KEY);
    expect(seen.length).toBeGreaterThan(5);
  } finally { rmSync(register, { recursive: true, force: true }); }
});
