# Changelog

All notable changes to Agenity (called chepherd until June 2026). Format based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); Agenity follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **Choose the Git server that comes along, or do without it.** Under Connectors, "Code", you see which Git server runs beside Agenity for projects that have none of their own. Take another one that your installation brings, or nobody: then every project is at a Git server that you connect, and the first start says so and asks for it. It holds from the next start of Agenity on, and the page says so. Nothing is deleted: a project at the one before says why it does not run now, and it is back when you choose it again.
- **Choose what starts your agents on this computer.** Under Connectors, "Agents run on", you see podman and Docker with what each still needs, and choose one, or leave it to the first that can. It holds from the next start of Agenity on, and the page says so. When the one that you chose cannot start any, no agent gets a container from another one: you read what helps, and no agent starts, unless your installation lets agents run beside Agenity (`AGENITY_AGENTS_BESIDE=1`).
- **podman, Docker and the cluster of your installation have a page of their own.** Under Connectors each says what it does, "Try it" says whether it can start an agent now, and you can switch it off.
- **Nobody waits for your yes, unless you want to be asked.** Rules, Limits begins with a new group, "You are asked". It has seven lines, each with "no" or "yes", for all projects or for one: before bigger work begins, when an agent wants a yes or has a question, before a connected tool changes something, before each run of a step with a key, when the checks of a ticket fail again and again, when nobody else can read a costly change or judge a changed test, and when nobody else can look whether a ticket works. All are "no" at the beginning. Then your agents take their own best answer and go on, and you read in the Inbox what they decided and what it would take to turn it back. Say "yes" at a line, and you are asked there as before. What only you can do, such as a sign-in, a payment or something outside of the computer, still comes to you as a task.
- **Where nobody of the team can look, Agenity starts a helper.** It reads a costly change, judges a changed test, or looks whether a ticket works, and it is never the one that built it. It ends by itself. When none can be started, the ticket says "nobody has looked", and what builds on it goes on.
- **Choose who reads your PDF files and your scans, for all projects or for one.** Under Connectors stand "PDF files" and "Scanned documents", each with "Change": the tool that comes with Agenity, another one that you have connected, or nobody. What is read stays, and whoever you choose reads what is new. A tool of your own needs two or three calls, described in `docs/PLUGINS.md`, and can do both jobs or one. Without anybody Agenity knows such a file by its name, says why, and reads it by itself as soon as somebody does it.
- **Choose where Agenity keeps its secrets.** Under Connectors the line "Safe for secrets" says who keeps the keys to what people noted and the secrets of automations: this computer, or a safe that you connect. OpenBao comes along, and you can add one of your own with three calls. What was kept before goes on: a key moves to the new safe the next time it is used, and comes back when you choose this computer again. While your safe is switched off or does not answer, nothing is lost, nothing new is kept anywhere else, and you read why. An installation that names its safe at the start does so as before, and the page says it ([ADR 0102](docs/adr/0102-small-tools-and-addresses-are-connectors.md)).
- **Choose by which servers your devices find each other.** Under Connectors the line "Between devices" names them: two come along, you switch them off, and you add one of your own with nothing but its address. Your phone asks the same ones as your computer. Until now they were written into the program.
- **The speech models that run near you are connectors.** The one in the page and the small one beside Agenity stand under Connectors with their page, their licence and a switch, and whoever runs a model of their own on the computer of Agenity connects it with its address.
- **Choose who searches by meaning, and with which model.** Under Connectors the line "Search by meaning" has "Change" now. Connect your PostgreSQL with pgvector there, or a store of your own, and the Library finds what says the same in other words. In the same sheet you choose the model: the small one that comes with Agenity, or any service that turns texts into numbers as OpenAI does. "Copy of the relations" is a line of its own, for a Neo4j or whatever else you look at relations with. Until now these names were written into the program, and only whoever ran Agenity could connect one. It holds at once, without a new start: the new store is filled from your texts, and until it has all of them the words alone are compared. One store does it for all projects, and a project can go without. What an installation has set stays as it is, and nothing is filled anew. A store of your own needs four calls over HTTP or a small program in a folder: `docs/PLUGINS.md`.
- **Choose who draws the code map for your agents, or add a tool of your own for it.** Under Connectors the line "Code map" has "Change" now: the tool that comes with Agenity, another one that you have connected, or nobody. With a project in the filter you choose for that one. Until now Graphify was written into the program, and you could neither see it as a connector nor take another one. A tool of your own needs three calls over HTTP or a small program in a folder, and no change of Agenity: `docs/PLUGINS.md` has the form. When nobody draws the map, or the tool was taken away, your agents read one sentence and work on with the files. An agent whose map was switched off in an earlier version stays without one. In the API the field is `no_map` now, and `disable_graphify` still does the same.
- **Choose who brings the browser for your tests, or bring your own.** Under Connectors the line "Browser for tests" has "Change" now: the tool that comes with Agenity, another one that you have connected, or nobody. It is one for all projects, and with a project in the filter you can switch it off for that one. A tool of your own says in its file how a project names the version and where the browser lies, also on a server of your own, and answers one call (`docs/PLUGINS.md`). Until now Playwright was written into Agenity. Nothing is fetched again after the update.
- **Choose who looks through each change for what is not safe.** Under Connectors the line "Security checks" has "Change" now, with one choice for each of its three parts: who looks for known vulnerabilities, for secrets, and for insecure code. Take the tool that comes with Agenity, another one that you have connected, or nobody, for all projects or for the one in the filter. Until now three programs were written into Agenity, and you could switch none of them off. What another tool finds is judged by the same rules: what is new and bad stops a change, what is old becomes a ticket, and what you have set aside stays so. When nobody looks for a part, the page of Security and the log of the round say so, and the other two go on. A tool of your own needs one call over HTTP or a small program in a folder: `docs/PLUGINS.md` has the form, and the page says before your yes which files go there.
- **Choose the programs for your release steps, or bring your own.** A step with a key can call a program, such as Helm or crane. Each is a connector now: under Connectors, "Released to", you say who brings it, for all projects or for the one in the filter, or nobody. Until now the two were written into Agenity. A connector of your own brings any program for Linux with its sum, and proposes whole steps that you read, fill in and accept: `docs/PLUGINS.md` has an example. It runs only in the box of a step that you have accepted. When its connector brings another program later, the step waits until you have accepted it once more.
- **Build a project in a language that Agenity never heard of.** A file says how one recognises it, which tools it needs, from where a check may fetch them, its commands and which reports its tests write (JUnit, TAP, SARIF, LCOV or Cobertura). Add it under Connectors, and Agenity begins projects in that language, counts their tests and names the first error. A report with a form of its own is read by a small program of yours. An example for Elixir stands in `docs/PLUGINS.md`.
- **See how your projects are built and tested, and switch off what you do not want.** Under Connectors the line "Build and test" has TypeScript, Go, Python, Rust, the files of just and Task, and mise, which runs the commands. Each is on, and you switch it off for all projects or for the one in the filter. A project in a language that is off is still checked with its own commands. Until now all of them were written into Agenity.
- **The phone app has the same places as the page.** Home, Inbox, Agents, Board and Library stand in the bar at the foot, and More lies behind your picture at the top right. Above them is one filter with the project first. What you choose holds on every place, also after the app was closed.
- **The Inbox is on the phone.** Its number stands in the bar. You answer there, whatever the form: a choice, several, a number, a date, a yes that says first what it does, a step with a key. You ask back, put something off until tomorrow, and see under "I asked" who works on your question. Without a network your answer waits, and goes out by itself. A tap on a notification leads right to what it speaks of.
- **Open an agent on the phone and you see what it did.** First your chat with it, then its steps, its results and its record. Agents that have ended are there too.
- **The Board on the phone has Backlog, Sprint, Pipeline and Estimate.** A ticket shows its way through the eight steps, what its checks say, and who has it.
- **What your agents make is on the phone.** Under Library, Artifacts you see each table, text and picture with its versions, and Sources says what the Library reads.
- **Choose light or dark on the phone,** or as the phone has it. And say there for which of the six kinds of messages it rings.
- **You sign in at a service, and it is connected.** Type the address of a service, and "Try it" says when it wants you to sign in. You read where that is and what it asks for, press "Sign in at" and its name, say yes there, and come back to the page of the connector. Nobody types a key. Agenity renews the sign-in by itself. When the service ends it, the account says "Sign in again", and when you take the account away, it ends there too. For tools and agents one sign-in counts for everybody: whoever may change this Agenity signs in, and the page says whose the agents use. Folders with documents each person opens with a sign-in of their own. When somebody is taken out, their sign-ins end at the services too. It works with each service for tools, documents or agents that speaks the open sign-in of MCP. One for voices or places says so in its file.
- **Agents on a ChatGPT subscription get a container of their own in your cluster too.** Connectors, "Agents run on", asks you once for each account: "Sign in with ChatGPT" opens Codex itself in a small container there, with a link and a code. After that the agents on that account go there, each with a container and memory of its own. Nothing of your sign-in here goes there. It needs a cluster with a disk for each account, which is how the chart is set. A conversation does not move along: an agent that was here begins a new one there and reads where its work stands.
- **An agent reaches the maker of its model also in a cluster whose network is closed, whoever that maker is.** Until now somebody had to open the network for each maker before an agent on Claude Code could answer there. Now Agenity passes the connection on. An agent gets the addresses of the maker on which it runs and no others, and Agenity cannot read what they say to each other. For operators: each connection is one line in the log, with the agent, the host and whether it was let through. A maker that the installation brings as a connector names its addresses in its file.
- **Your agents use the tools of a service that you connect.** On the page of a connector with tools, the row "Used in" says where: in every project, or in the ones you choose. Agents there search its tools and use them. They do it on their own, and nobody has to say yes. If you want to be asked before a tool changes something, switch that on under Rules, "Limits", for everything or for one project: then you read in the Inbox what the tool is called with, and say "Always here", "Only this time" or "No". No agent ever has the key of the service.
- **A service that speaks an open form needs only its address.** Under Connectors, "Your own", choose what it gives (tools over MCP, documents over WebDAV, or it hears what happens), type its name and its address, try it and add it. Nobody has to write a file for it.
- **What you connect is reached, also in a cluster whose network is closed.** Read which addresses a connector talks with, say yes, and it works: nobody has to open the network for it or start Agenity again. The calls go through a small program of its own that only Agenity itself may use. It leads to the internet and nowhere else, at the one port for encrypted calls, and sees the name of a host and no word of a call. Your agents reach no address more than before. Whoever runs the installation turns it on (`connectors.wayOut.enabled` in the values of the Helm chart) and finds one line for each connection in its log: when, for which connector, to which host, and whether it was let through. A repository on a Git server of your own is copied the same way.
- **A service of yours hears what happens in your projects.** Connect one with events, and choose under "Used in" which projects it hears of. It gets one signed call for each thing: what happened, at which ticket, when, and a link, without any text of a conversation or a document. When it is away, Agenity tells it again for a day, in order, also after a restart. The page says when the last one arrived and what did not, and "Send again" sends it once more. How long it is told again is a limit under Rules.
- **Connect a place of documents that has a form of its own.** `agenity connector new --kind documents` writes an example that works: a small program in any language answers what lies in a folder, gives a file, and says whether an account may open it. Then its folders are in the Library like those of every other place, and each person finds what their own account opens there.
- **Folders of any service that you connect are in the Library.** Connect one with documents, and under Library, Sources, press its button and choose a folder. What lies in it is read and found beside the documents of the project, and it follows when something changes, moves or goes there. You connect with your own account, and only you find what you have chosen, as long as you may open it there. Until now only OneDrive and SharePoint could do this. When you take the connector away, or a new version of it has these folders no more, you read first that what was read goes out of the Library.
- **Connect any Git service, also one that Agenity has never heard of.** A folder with a file and a small program in any language is enough. Once you have said yes, its repositories can be chosen, its tickets stand on the Board, agents push there, offer and merge pull requests, and the result of the checks stands at the commit. `agenity connector new --kind code` writes an example that works, and all the calls stand in `docs/PLUGINS.md`.
- **A Git service that says something wrong is stopped and named.** When such a program answers with another repository, a pull request that is not there, or a list without an end, nothing of it counts, and you read what it did.
- **You read where a token for a Git service goes before you paste it.** When a program of a connector speaks for the service, the form says so and names each address that it reaches. While you have the service switched off, or when another version of its program is there, your account rests: no push and no new agent gets it, and the page says why.
- **The page of a Git service says what it needs.** You read which rights an account has to have there, in the words of that service, what your agents get of it, and whether it has tickets.
- **Your people sign in with the service that your company has.** Under Connectors, Sign-in, choose the one you have, or "OpenID Connect" for any other, and give its address and the client that it knows Agenity by. "Try it" opens it in a second tab: you sign in there, and read which name, address and groups came. Only then "Use it" turns it on, and you say who may come in: everybody there, or only whom you add. Nobody needs a link any more.
- **Whoever leaves the company is out here too.** Agenity asks the service again while somebody works, every 15 minutes at the latest. When it says no, they are out at once, and their phone waits. The page says how long it takes, also with only a phone, and both times are limits that you can change.
- **Nobody is locked out by a sign-in.** The token on the computer of Agenity always works for the first person, and the page says where it lies. Before you change a service or take it away, you read who would be out.
- **One person stays one person.** Whoever came with a link and now has the sign-in of the company too joins both with one click under their picture, Profile. Everything they have stays theirs.
- **The groups of your sign-in service get their roles here,** and a group counts only for the service that names it. When you use another service, the groups of the one before keep their roles and wait.
- **For operators: your sign-in service can send its people and groups before they come** (SCIM 2.0). Whoever is switched off there is out here at once. Under Connectors, at your sign-in service, press "Make the key", and enter the key and the address beside it there. The key is shown once. You can make a new one or end it at any time. On the page Users stands of each one whom your service sends that the name and the address come from there.
- **You can open Agenity to everybody of your sign-in service, wherever your agents run.** Whoever comes in like that sees nothing of a project and starts and changes nothing, until somebody here gives them a role, or gives one to a group of theirs: give it to the group in which everybody is, and all of them work. They read why, and whom to ask, and you read it where you choose who may come in. Where each agent has a container of its own this is new: give a role to those who have none yet and shall go on with their work.
- **Whoever may change what counts for everybody chooses the voice.** Agenity has one, and all here speak with it. That is you, and each to whom you give this right.
- **Every number that steers the work is yours to read and to change.** Under Rules, "Limits" has more than 100 of them in five groups: after how many red checks a ticket stands still, how long a check may take, how many agents work at once, how much a day may cost. Until now most of them stood in the program. Change one, and it holds at once, for all projects or only for the one you look at. Each row says who changed it and when, and has the way back. When you loosen one, the row first says what that means. The numbers of the program itself are there too, folded: you can read them.
- **Every text that your agents read before they work is there to read and to change.** Under Rules, "Texts" has what everybody is told, what a lead is told, what goes with a ticket to whoever builds, tests or reads it, what the lead hears when much work is done again, and what Agenity itself is told. Open one, and it stands there whole. The page says how much room there is and when a change is heard, and it says at once when something does not work. One tap brings the shipped text back.
- **You see which steps get a key, and who may ask for one.** Under Rules, "Keys" has each step with the name of its key, which agents may ask for it, whether anybody is asked before it runs, and when it ran last. Open one for its program, its limits and its runs. The key itself is shown nowhere.
- **You write skills of your own.** Under Rules, Skills, "New skill" asks for its name, when it helps, its text, and which roles it comes with. It begins as tried. You change it and remove it, and a removed one comes back as it was.
- **You choose what a role thinks with.** As shipped the size of a ticket decides. Open a role and choose a model of one of your subscriptions, and every agent that a lead starts with that role runs on it, for all projects or only for one. The ticket says that it is because of the role.
- **What differs in a project lies in its repository.** `.agenity/rules/limits.md` and `texts.md` show it next to the files that were there. The page counts, and the files follow.
- **A new version cannot bring a hidden number.** A test reads the program, and is red for each number with a name that is neither a limit on the page nor in the list of the technical ones.
- **A maker of models that you add with one file has all that the ones of Agenity have.** Its models have their names, prices and contexts, a role can have one of them, and its own words for "limit reached" and "sign in again" stop an agent as those of any other maker do. How much its models have to be told can stand in the file too, and the page Skills says that the connector says so. `docs/PLUGINS.md` has the fields.
- **Connect any service, also one that Agenity does not know.** Connectors shows what there is by kind: code and tickets, models, hearing and speaking, places, agents of others, tools, documents, events and sign-in. "Add" has all that come with Agenity, and "Your own" takes the address of a repository or a folder from your computer. Or you describe the service to Agenity, and an agent writes the connector. Each is a folder with one file, and those of Agenity look just like yours.
- **You see what a connector does before you say yes.** First stands what it gives, which addresses it reaches and what it asks for. "Try it" calls each of its services once and says in plain words what works and what does not. Only your yes adds it, and a new version that wants more says so.
- **An account goes only where you gave it.** Before you connect one you read at which address it is used. When a connector wants to use it somewhere else, or brings another program, it waits, and you say yes or leave it. Nobody else says that for you, and "Try it" of somebody else does not use it. It ends when its connector is removed.
- **A connector has one list of its accounts.** Each says what it is for, for example Code or AI, and "Another account" asks which kind comes next.
- **Nothing breaks when you take one away.** Before you switch a service off or remove a connector, you see what uses it and what goes on in its place.
- **A service with a form of its own gets a small program, in any language.** It runs in a container of its own, has only the account that you gave it, and reaches only the addresses that its file names. One that hangs, answers nonsense or goes somewhere else is stopped, and the page says which one it was.
- **Write a connector on your own computer.** `agenity connector new` writes an example that works, and `agenity connector try` says what works, also in the pipeline of your repository. How to do it stands in `docs/PLUGINS.md`.
- **Give a task to a connected agent by its name.** When you make an automation for an agent of others, you choose it from those that are connected. Its address and its key are there already.
- **An installation says what is connected from the start.** `connectors.connected` in the values of the Helm chart names them, and `connectors.files` brings its own.
- **A clock leads back in time.** Beside the tabs of a project a clock shows how the project stood a day ago, on each tab. The bar above the page goes on from day to day, back to the day it all began, and "Back to now" ends it. Until now you had to drag the point of the burn-down.
- **A project that nobody owns any more stands where the people are.** Whoever runs Agenity chooses its new owner there, and not only in the list of all projects.
- **What has no project is sorted, and you say yes once for each part.** In the Library, under Mine, "Without a project" shows what lies in no project in a few rows, each with its number beside the whole: what names a project, what is like its tickets, what nobody has changed for 30 days, what is all about one thing, what somebody left behind who is not here any more. One tap moves all of a row: to a project, to a person, into a new project, or away, where a search still finds it. Agents in no project that have had nothing to do for an hour are a row too. Each yes stands below and can be taken back.
- **One sentence becomes the right thing.** New work says below the field what it makes of your words: a small task that Agenity itself does at once, a ticket in the project, a new project, or a routine. It takes that from the words, and one tap says it better; no word is lost. A wish in a project stands on the Board at once and its lead has it with the number. "Every Monday at 08:00" opens the form of a routine with the time and the words filled in.
- **A project can be paused.** On the page Agents, with a project chosen, stands "Pause". Its agents finish the step they are in and begin nothing new, and nobody starts one for it. What you write to them waits, and is answered when somebody presses "Go on" in the same place. Agents, Home and the conversation say who paused it and since when, and the records keep it. A routine of that project is skipped and says so. It holds when Agenity is started again. Whoever may order work in the project may do it.
- **Off the record begins where you talk.** A sign in the field of each conversation, on the computer and on the phone, begins it. A line above the field says that it is on, and a second tap ends it. Until now it could be begun only in the Library.
- **You see how much of the work is done in one go.** Under Home, Quality, the shape of a project has a seventh corner: of 100 tokens, how many went into no work that was done before. A ticket that is sent back by a check, one that comes back after it was done, and a bug that repairs what your agents have built in the last 14 days count as done again. Looking at work is a part of its own. Under Speed and cost stands a bar for each sprint, and below it the tickets that were done again, the dearest first. The page of a ticket says whether it is its first time or its third, what the repeats have cost, and whose work it repairs. The number is there from the first ticket on; it gets a colour when five are finished.
- **You see who checks the work, and what that finds.** Beside it, under Speed and cost, stands how often in the last seven days the tests ran, the program was used as its user does, Security looked, a second reader read and somebody proved, and how often each of them found something. For those that are agents it says how many tokens one look takes.
- **Nothing new begins where too much is done again.** When more than 20 of 100 tokens of a sprint went into something that was done before, whoever leads hears it once, with the three places where it was most. Over 35 of 100 at one place Agenity makes a ticket that builds it anew, and until that one is proven no agent begins with something new there. You find it in the Inbox and can let it go on. What has begun goes on, and everything beside it too. These numbers stand under Rules, Limits, and you can change each one.
- **You see who uses Agenity, and decide what each of them may do.** The page Users, which was People, lists everybody with the role that they have. Open somebody to see what is given to them, where and until when, and below it what comes out of that, right by right. Change a role, a project or the end in the line itself, and it holds at once. Nobody can give more than they have themselves, and the last owner of a project always stays.
- **You make a new user with everything they need on their first day.** Say their name, their role, for which projects and until when, and which groups they are in. They get a link of their own, and it holds as soon as they use it. When you give more to a user who has not come yet, and somebody else made their link, the page tells you to send a new one. Where your company signs people in, you write their address instead, and it waits for them.
- **A right can end by itself.** Give it for a day, a week, a month or until a date. What is open ends at that minute.
- **Block somebody for a while, or remove them.** Whoever is blocked is out at once, and comes back with all that they had. Whoever is removed is signed out everywhere, you say who owns their projects from now on, and what they did stays in the history.
- **Groups.** Give a role to a group, and everybody in it has it. Whoever leaves the group loses only that. When your company's sign-in names the groups of a person, they stand here too, and you say which role each has.
- **Roles of your own.** Roles is a table of what each role can do. Viewer, Builder and Owner stay as they are. Make a copy of one or begin with an empty one, and turn each right on or off. Before you remove a role that somebody has, you say which one they get instead. Let somebody else look after the users or the settings of all of Agenity, without being the first person.
- **You say who does what, and your agents go by it.** The new page Rules has a table of thirteen kinds of work, from writing the stories to telling you what happened, with you and every role. Tap a cell to say who does it, who has the last word, who is asked before and who hears of it after. Exactly one has the last word, and who loses it gives it to somebody. With a project chosen it holds for that project, and the columns are its agents. It holds at once: whoever you give "Merge it" to can merge. What you changed is marked, goes back with one tap, and lies as a file in the repository of the project too. Only people change it, never an agent.
- **You decide which roles there are, and what each one does.** Under Rules, "Roles" shows every role with what it answers for and the skills it comes with. Open one to change its name, what it answers for, the words its agents are told, and its skills, for all projects or only for the one you look at. Make a role of your own, also as a copy of another. Take one away, and say who takes over when an agent has it or it has the last word. Everything goes back to what it was with one tap, also a role that you took away. Each change stands in the records, and no agent can make one.
- **You see the life of each skill, and you change the numbers that move it.** Above the grid stands how many skills are tried, in use, at rest and retired on your model. A skill is in use when it helps in 5 more of 100, and it is measured again after 90 days. Change a number, and the skills move at once. You also say for how many cents at most Agenity measures a skill by itself.
- **You see in one grid which role has which skill.** Under Rules, "Skills" has a row for each skill and a column for each role. A tick gives a skill to a role, for all projects or only for the one you look at, and it goes back with one tap. Below each skill stands how much of it your model is told, and how many faults it found with it and without. Open a skill to read its texts, to see what was measured, and to choose yourself how much a model is told.
- **The test comes before the code.** When a story or a bug says how it is proven, another agent writes its test first. Agenity sees that it is red, and only then the ticket is built. The card says who writes the test. No ticket waits for it longer than 20 minutes.
- **The Inbox has all that needs you, and only that.** Questions, a yes that somebody needs, something that only you can do, answers to what you asked, results to look at, and news. What holds the work up stands first and says how many tickets wait for it. Each has the form that it needs: choose one or several, a number, a date, a file, or a yes that says first what it does, with what, what it reaches and how it is undone. A yes counts once, and only for exactly what you saw: when it has changed meanwhile, you see the new one first. No agent can say it for you.
- **What you ask an agent does not get lost.** Under "I asked" stands each of your questions, who works on it, since when, and what they do right now. You can leave the chat. The answer comes below your question, and the bell tells you. Under "Done" each question shows what you said.
- **Ask back before you decide.** Write into the field below a question, and it goes to whoever asked. The question stays open, and the answer comes there. What does not suit you now comes back tomorrow at eight, with one tap.
- **Chat or Inbox follows one plain rule.** If you are talking with an agent right now, it goes on there. If not, and it needs you or you asked for it, it stands in the Inbox. "Chat or Inbox?" on the page shows it with eleven examples.
- **You say when to tell you.** For each of the six kinds, choose Home, the bell and the phone, behind your picture or in the Inbox. The Inbox itself always has everything.
- **What your agents make for you has a place, with all its versions.** A page, a picture, a price list, a report or a drawing lies in the Library under "Artifacts": small as it looks, with who made it, with which program, for which ticket, and how it came there. You put two versions side by side, go back to an older one, and load the file. An agent hands it in, and when it forgets to, Agenity finds what it has made after its step. You say once where it stays: with the project, with you, or not at all, in the Library or in your chat. What is to be there for everybody in the organization is asked of the person whose Agenity it is. Nothing that an agent has made runs a script in your page.
- **What an agent of others makes comes too.** When an agent of kagent, or another one that speaks A2A, brings a file with its answer, it lies in the Library with its name.
- **Every page has one reason, and you find it at once.** The menu says Home, Inbox, Agents, Board and Library, and below that what belongs to all of you: Users, Connectors, Rules and Records. No page has a menu of its own any more, only a few tabs beside its title. What waits for you has a page of its own, the Inbox, with the one red number. How your project stands is Home: its progress, its quality, and its speed and cost, one tap from each other.
- **Your projects stand at the top, and the ones you like have a star.** One tap changes the project, and a red number there says that it waits for you. "All" shows all of them. Behind "More projects" stand the others, with a field to find one. The stars are yours: each person has their own, on each computer the same.
- **One filter stands at the top, and it holds for every page.** Choose a project there, and everything you open is about that one: its agents, its questions, its people, its records. The same button has what each page can be filtered by: kind, state, epic, program, person, time, the order of a list, and words to look for. Type two letters, and it finds any of them; Enter takes the first. What you have chosen stands beside it with a cross. It is in the address too, so a link shows the same to somebody else. When you come back to a page, it is as you left it.
- **The projects you used last stand first.** Each says how much waits for you there. Where you have used none yet, the ones with a star do. The stars are yours: each person has their own, on each computer the same.
- **What is yours is behind your picture.** Profile, My subscriptions, When to tell me, Appearance, Voice and Sign out stand at the top right, beside the bell. A subscription is what your agents work on; it no longer looks like the way in which you sign in.
- **You can say something from every page.** At the bottom stands one field that says with whom you speak, and of which project unless it is the one that you look at, with the microphone and the sound wave. Your words go to Agenity or to the lead of the project that you look at, and the answer comes beside the page. While you have an agent open they go to that one, and after it to whom they went before.
- **You see how much is left of all of it, and whether the plan holds.** Until now Home said how much was done, and nobody could say whether that was good. Now each number stands beside its whole: "122 of 410 points left". The first plan is kept as it was on the day when most of its tickets had a size, and its line stays in the picture beside how the work really goes. What came in later is counted for itself, by kind: stories, bugs, tests, texts, research. Burn-down and burn-up, the sprint, the velocity of the last sprints and the last seven days stand on one page, each with a sentence that says what it means.
- **When the end leaves the plan, you read it once.** Agenity counts the likely end from what was measured. When it is further from the plan than it usually varies, one piece of news comes into your Inbox: "The end of shop has moved". Its button "Draw the new plan" draws the new line beside the first one. Nothing waits for that, and the plan stays until you press it. When more comes in than is done, the page says so: "No end at this pace".
- **You choose since when you look: your last visit, today or the last 7 days.** The numbers, the shaded part of the picture and the list of what was finished all go with it.
- **All your projects stand in one table.** Each has its own small burn-down, what is left of all of it, what was done and came in since you looked, its sprint, and when it ends. Quality shows the six scores of each project side by side. Speed and cost shows how many points a day are proven, how many tokens a point takes, how long each kind of ticket takes from the start to the proof, and whose subscription worked.
- **The Board shows your whole backlog, in the order in which it comes.** At the top is what this sprint has, then what the next one takes, then the rest, and last what nobody has estimated. A bar says how much is done of all there is. The filter shows it by epic, kind, label or who has it, and finds a ticket by its words or its number.
- **Tickets that belong together are in an epic.** Your lead makes epics when it plans, and you move a ticket into one: drag it, or choose the epic in the ticket. You see how far each epic is and what is in it. At GitHub, GitLab and Gitea an epic is a milestone, so it is there without Agenity too, and the milestones that you have are epics already.
- **You see the whole way of each ticket, from "built" to "released".** Board, Pipeline has a line for each: built, checks, security, second reader, merged, test place, proven, released. Each step turns while you look, and nobody loads the page again. What failed and what waits for you stands out. A step that your project does not have says so, for example "no release yet".
- **What would be costly to get wrong is read a second time.** Sign-in, permissions, secrets, money and data that can be lost: a second agent reads such a change before it is merged, never the one that wrote it. It gets only what changed, and after a new push only what is new. It says "passed", or what is wrong with file and line, and that goes back to whoever built it. Everything else goes on as before and costs nothing. You see it at the step "Second reader" of the ticket, and you can read it yourself there.
- **You say what is read a second time.** On the page Rules, at the line "Read it a second time", stand two lists: labels of a ticket, and folders or files. Change them for all projects or for one, or empty them, and nobody reads. At a ticket you say yes or no for that one.
- **What you say about a pull request counts here too.** Approve it at your Git server, or ask for changes there, and the ticket goes on with your word. This works at GitHub and Gitea.
- **Tap a step, and read what happened there.** The ticket opens at that step: which checks ran and for how long, what was found that is not safe, what an agent has tried, or which release has it.
- **You see which tickets are out.** A release is a step with a key that ended well, or a new tag in your repository. Agenity reads from its commits which tickets went out with it. Take the release back, and they are not out any more.
- **Above the Pipeline stands where your work runs now:** your Git server, the builds and checks, the test place and where a release goes. Each leads to its line in Connectors.
- **Estimate one ticket after the other, and nobody tells you a number first.** Board, Estimate has all that have no points yet, the next ones first. The cards of your agents lie face down until you have chosen one, or you turn them over. Then all numbers stand there with their reasons and yours beside them, and one tap agrees with them, takes yours or begins once more. Where no agent has said anything your tap counts at once.
- **Play on what only agents have sized.** Agents who agree go on without waiting for you. Those tickets stand in a list of their own below, and you can still say another number.
- **Write a ticket yourself.** "New" on the Board asks for a title, and if you like for its kind, its epic and more about it.
- **Your agents have one page.** The conversation is in the middle, and at its right stands who else there is: Agenity itself, the Team room, and the agents of your project, each with what they do or what waits for you. A tap brings another one into the middle. The list folds away and stays as you left it. On a phone you see the conversation alone, and the list opens from the name at the top.
- **See all agents work at once, whatever program they are.** Terminal shows everybody who works as tiles, each terminal as it looks now, and it goes on while you look. A tap makes one large, and one more leads back to all of them. What has no terminal shows its last steps in its tile.
- **Look closer at one agent.** Steps is what it was told, thought, read, called and made, the same for every program; one that does not say what it thinks has no thoughts there. Results is what it made and used. Record has its ticket, on whose subscription it works, how long and with how many tokens, and what its program wrote down. The field at the bottom speaks to it. "Interrupt" stops the present step, and it waits for your next word; "Change" gives its work to another model or program.
- **What an agent did stays when it is gone.** Choose the state Finished in the filter, and you find it by project, person, time, or by words of what it did, and it has the same page as before, with who went on after it. The list says of each in its own words what came of it. What its program itself wrote down can be read there and loaded as a file, as long as the program keeps it. Agents that were gone before this update are not in it.
- **What comes by the clock, with an event or from kagent has pages.** You see when each comes next, and whose hour that is where your clock shows another one, what it did the last times and what came of it. You make a new one, run it now, stop it, switch it off, change it or delete it.
- **Who did what stands in one log.** Records shows what people, agents and Agenity did, one line each, by person, kind and time, with a table to take away. A second tab says how much is kept and where it lies. Each person finds there only what belongs to projects that they may see.
- **An agent tries its work on a strong computer before it pushes.** Until now an agent had a small computer for itself, and the boxes with room were only for what it had pushed. Now it gives a whole build or all tests to such a box, on its files as they lie there, also those in no commit, and goes on working. It hears when it is over: the exit code, the end of the output, how long it took, or which limit has ended it. "It did not run" and "nobody knows" are words of their own, and never a result. The box waits a while for the next try of the same agent, so only what has changed is built again; no other agent ever gets it. The check of a push goes first, and each agent gets its turn. You read at the agent and at its ticket "Runs go test ./... for 4 minutes", and under Team how full the boxes are when somebody waits. A try proves nothing for a ticket.
- **A ticket no longer goes round in circles.** After three red checks in a row it stands still, also when the agent begins a new branch. Its lead hears what stopped each of them and decides: cut it smaller, give it to another agent or model, or let it go on with a reason. That gives it two more. After them the lead cuts it smaller, gives it away or puts it aside, or you decide in your Inbox, if you want to be asked. Its card on the Board says so in one line, and a move of yours lets it go on. And a ticket that has used three times as many tokens as others of its size is told to the lead, once; at five times you read it in your Inbox, once.
- **An agent begins anew for every ticket, so it does not read its whole past again.** Until now an agent took all that it had done along into its next ticket, and read it once more at each step. Now it keeps its name, its place and its history, and begins a new conversation with one page: the ticket and when it is proven, what it needs and how that ended, the files, the rules and the lessons that fit. Its tile says "Began anew for ticket 12". A second ticket waits until the first is handed in, and your lead hears that at once. The same happens when a ticket comes back for the second time. Nothing is cut off in the middle of a step or while you talk with an agent, and a message that comes meanwhile waits for it. Your lead keeps its conversation.
- **Your lead no longer uses up your subscription by waiting.** A lead that had given out work looked again and again whether it was done, and read its whole conversation each time: 106 looks in six minutes cost more than the work. Now it gives out the work and ends its turn, and Agenity tells it when a helper is done, has a ticket still in its hands, does not begin, was stopped, or waits for you. Who looks all the same when nothing is new waits a moment for the answer, and after the sixth time that turn ends. You see that in the steps of the agent, and a message of yours always gets through.
- **An update of Agenity costs your subscription nothing where nobody was at work.** A lead read its whole conversation after each new start only to hear that everything is as it was. Now it hears of it where one of its agents goes on with something, or did not come back as it was.
- **Bring a project that runs already, with all that is known about it.** You have built something for weeks with an agent in a terminal? Under "New work" choose its repository and drop your notes: rules, a sheet with tasks, what was decided and refused. Agenity finds the rest that Claude Code, Codex and OpenCode keep on the same computer, and takes it only when you tick it. Then you read what it knows, each thing with the line where it stands, answer at most five questions, take out what is wrong, and begin. Your lead starts with what was worked on last and does not ask what you have answered long ago. Open tasks become tickets; rules and decisions wait in one pull request that you read and merge, and nothing goes to the main branch by itself. When others can read the repository, the page says so before your first note, and what could name a person or a company stays inside Agenity. A numbered list of steps below one heading becomes one ticket with its steps, and a file that lies in the repository already is not written there a second time: only its open tasks become tickets, and your lead hears where it stands. A line that could hold a password or a key is held back: you see how many there are and where, open them, and let them in when they hold none; a table that only speaks of keys and tokens comes in by itself. When something breaks off in the middle, you read which tickets and which pull request are there by then, and press "Go on": nothing is made twice. When the repository becomes public meanwhile, Agenity stops and tells you what everybody can read by now. Two tasks that differ only in a sign, C and C++, stay two. What you did not tick is forgotten, unless you keep the draft for yourself.
- **Go on in your terminal beside it.** Your agents work on branches of their own. When you and one of them change the same file, both of you hear of it once. Bring your newer notes whenever you like: only what is new comes in, and it takes out nothing that stands there.
- **Take what is known about a project with you.** One tap gives you its rules, decisions and tasks as text files, which every other tool can read.
- **Agenity talks with agents on OpenCode, and no longer types to them.** Until now it typed into their terminal and read the screen to guess whether they work and when they are done. Now OpenCode says so itself. A message arrives at once, also in the middle of a step, and never waits for a free line in the terminal. "Done" is known the moment it is so, and what the agent said last is its answer to you. When you press Esc, what you wrote just before is still answered. When Agenity is updated or OpenCode crashes, the agent goes on in the same conversation, nothing that it said is lost, and nothing stands there twice. It is the same for agents on other computers: they work on while Agenity is away. Their terminal looks quieter: what was said, what they did, and what you type there is a message to them. Claude Code and all other programs work as before. You have nothing to do: each agent changes over at its next start.
- **Your projects ask each other, and you see who waits for whom.** When one project needs an answer or a piece of work of another one, its lead asks for it, and Agenity sees to it: the other lead hears it when it is done with its step, hears it once more when nothing comes, and at last your project goes on without it. An answer that comes later still arrives. "Who waits for whom" shows it for all projects and for each one, the longest first: for what, since when, and which ticket stands still because of it. When two wait for each other in a circle, that stands on top. A question that the other project has written down already, or answered for somebody else, is answered at once and costs nobody a turn. Your projects ask only those that you are in, and when the other one has more people than you, they read what you asked and not what your project does with it. The time in which a ticket waits for another project does not count as work, and the Board says for whom it waits.
- **The checks have a browser, also one with a window.** A project whose tests use Playwright gets its Chromium in each check, in exactly the version that its lock file names. That holds for an extension of a browser too, which needs a window: the check gets a display that nobody sees. You set up nothing. Agenity fetches the browser once, about 360 MB, and keeps it for the next checks. An agent that runs these tests before it pushes has the same browser and display: `agenity mise run walk`. When it cannot have it, or something on the computer is missing, the check says what and what helps, and does not call the work bad. It works for checks beside Agenity and for those in a container of their own. The image of the agents has the libraries of Chromium and the display, so it is fetched anew once; a computer on which checks run beside Agenity needs them itself, the package is called xvfb ([the record](docs/adr/0058-a-browser-for-the-checks.md)).
- **Connect GitHub with a few clicks, and copy no key.** Under Connectors, or in the setup, choose GitHub and press "Go to GitHub". Press "Create" there, choose the repositories, and you are back. It works for your own account and for each of your organizations, at github.com and at a GitHub server of your company, also when nobody outside can reach your Agenity. Each agent then has a login for the repository of its own project alone, and that ends after an hour. An agent may push to the main branch and merge there although a check is red: only a rule at GitHub stops that, and the page leads you to it. On its free plan GitHub has no such rules for private repositories, so Agenity looks itself: what comes to the main branch without a green check, it tells you once, with who, what and the way back. You read which repositories Agenity may work in, and one link leads to where you add or take away. Before an agent may change what GitHub runs by itself, you allow it with one tick. When something is wrong at GitHub, the page says what, and leads to where you put it right. Your projects there wait meanwhile, and no agent gets a wider login instead: also a `GITHUB_TOKEN` of the environment in which you start Agenity, or a GitHub token that you keep for all agents, goes to no agent of these projects. GitHub Copilot takes its key there from the one that you keep under Accounts. Where your agents have no container of their own, each of them can read the key that GitHub makes, and the page tells you that before you go there.
- **What you connect at GitHub is yours.** Nobody else sees it, begins a project with it, changes it or removes it. A project that you opened with it works with it for everybody who orders work there. When somebody is taken out under People, the page names their Git accounts and the projects that work with them, and asks what stays. A commit has the name of the person whose work it is.
- **Your GitHub token goes on working, and you can change over.** Connect the same account with a few clicks, and the projects that Agenity reaches there move over by themselves, with the same files and the same name in their commits. The page tells you which projects and agents still need the token, and when you can end it. If you go back to the version before, they work with the token again. Where you may not connect in this way, the page opens GitHub's form for a token that reaches chosen repositories only.
- **Twenty projects at GitHub do not use up what GitHub answers in an hour.** Agenity asks only for what is different from the last answer, and GitHub does not count a question when nothing is.
- **An agent can come by the clock, do one thing and be gone.** You say what it does ("Look each working day at eight which tickets wait too long"), when, on which of your subscriptions, and what it may make of it: a ticket, a page, a word to the lead, a question to you, or nothing. When nothing is worth telling you hear nothing. It only reads, so it cannot change your code. Something that happens can start it too: a ticket is made, merged or proven, or nothing has happened at it for two days, the checks of your main branch are red, a plan is nearly used up, or somebody opens an issue or a pull request. A system outside can start it too, with a signed call to an address of its own. What was missed while Agenity was down starts once. After three failures in a row it switches itself off and tells you, and it rests when its project is gone. It stays yours and runs on what is yours, whoever else uses your Agenity. Your agents can propose one, and only you switch it on: exactly as you have seen it, because when somebody changes it in between you look again. The page for it comes later; until then it is there over the API (`/api/v1/automations`).
- **Agents of kagent work for your project.** Give an automation the address of an agent in kagent, or of another agent that speaks A2A 1.0. It gets the task and the ticket that it is about, and its answer becomes a ticket, a page or a word to your lead, as you have allowed. A picture, a hidden link or a command in that answer is only text. When you name another agent, the key of the old one is gone first. The other way round too: an agent elsewhere gives one of your automations a task and gets its answer.
- **See how good a project is, on six axes.** Home has a tab Quality, and it begins with "How good is it?": Plan, Code, Security, Pace, Tokens and Proof, each from 0 to 100, as one shape and as a list with the last weeks. Tap one and you read the numbers it is made of, the rule in a sentence, how it went, and the tickets behind it. Fixed rules make the scores, the same for every project, and no agent has a say in them. What nobody has measured has no score, and the page says why; it is never a zero. One critical weak spot, or any secret in the code, holds Security at 40 or below, whatever the rest says. Pace and Tokens compare a project only with itself. There is no number over all of them. When a score falls by 10 or more within a week, Home says it in one line: which, why, and who works on it. What was "Is it good?" is now called "Is it right at the first try?", with the same numbers.
- **An agent can publish a release or put a version onto a server, and never sees the key.** On the Board, under Pipeline, there is "Steps with a key". Add one: a release at GitHub, an image in a registry, a version onto Kubernetes with Helm, a command on a server, or a short program of your own. You read all of it, say which key it gets, and type the key into a field: it goes into the vault, and no agent gets it. From then on an agent runs the step by its name, within its limits. If you want to be asked before each run, you read in your Inbox what will happen, what is different from the last time and how you get back, and say yes to this one run, yes from now on within limits, or no and why. It runs in a box of its own that reaches only the hosts you have named. What it prints goes to the agent without the key, and the ticket shows what ran. Only you say yes, in the Inbox or on the Home of the phone app, where the same stands: what you write in a chat or tell Agenity is none, and a note on a closed phone only opens the app. When you change the step or take your yes back, no earlier yes counts any more, up to the moment in which the key is given. Before your yes stands which key by its name, which server, which cluster, the reason of the agent apart from the rest, and in red when a version is older than the one that is there. A question that nobody has answered for three days ends. When an agent proposes another version of a step you see what is different, line by line. What you have accepted stays yours, also when somebody else becomes the first person here. It needs a container of its own for every agent and a sign-in to Agenity; else the page says why nothing can run. While there is a key of a step, only you can start an agent without a container of its own, and you read before what it could then see.
- **A ticket can say what it needs.** Write a line "Needs: #3, #7" or "Needs: nothing" into it. As soon as one ticket of a project does, the score of the plan counts how many do.
- **Several people can use one Agenity, each as themselves.** Under "People" you let somebody in with a link. It works once and for a day, and their browser is signed in from then on; nobody needs a password. Each of you speaks with Agenity alone, and nobody else reads that. In a project that you share, a message shows who wrote it, and a plan shows who said yes. A question of an agent is for one of you: whoever has written to it, else whoever has begun the work. Nobody else reads or answers it, and the others see only for whom it is, also on the Board when a ticket waits for one of you. What you answer nobody else reads either, on whichever way you give the answer: on Home, in the chat, aloud, on the phone or through Agenity. What you, your agents and Agenity have said to each other while you were alone stays yours when somebody else comes in; what you wrote in the room of a project to everyone they read. What you keep "for me" nobody else sees. When you write to somebody's project on another Agenity, they read which of you it was. Phones are connected for one person. When you take somebody out, all that they have open ends at that moment, and an agent that has asked them asks somebody who is here. After the update everything from before is yours, your sign-in token goes on working and your phones stay connected. **Before you go back to an earlier version, take the others out under "People", which ends their phones too, and then remove their subscriptions under "Accounts":** that version knows one person, so every phone speaks as you there, and all subscriptions work for everybody.
- **A project belongs to whoever begins it, and they decide who else is in it.** Choose the project at the top, open "People" and let somebody in: they look and comment, they order work too, or they own it like you. With the sign-in of your company you name an address, and the project is there when they sign in for the first time. Whoever is not in a project does not find it: not in a list, not in the search, not through Agenity itself or an agent, and not with a link that somebody passed on. When you let somebody go, that counts at once, also for a terminal that is open. Each change stands there with who made it and when. Whoever runs this Agenity sees which projects there are and who owns them; to look into one that is not theirs they say why, and its owners read that. What an agent asks Agenity stays among the people of its project, and an old message stays with those who were there, whatever a new project or agent is called. Your projects from before stay yours. An account at a Git server is for whoever connected it, and for the projects that were opened with it.
- **Each change is looked through for what is not safe.** Before a test runs, Agenity looks for libraries with a known vulnerability, for passwords and keys in the files and in all commits of the branch, and for lines that let a stranger run commands or read your data. What is new and bad goes back to the agent within seconds, with the file, the line and what repairs it; the secret itself is shown nowhere. What was there before stops nobody: it becomes a ticket of the new type "Security" on the Board, one for each library, and never more than ten at once. Agenity looks at the main branch every day, because news comes about libraries that nobody has touched. When a finding is wrong, a line in `.agenity/set-aside` sets it aside with a reason and an end date, and no change can bring its own. It works for Go, JavaScript, TypeScript and Python, and for the libraries of most other languages. Nobody outside learns what you use: Agenity fetches the whole list of what is known, once a day, which is 230 MB for a project with npm and 13 MB for one with Go.
- **Your project is counted, and nobody guesses.** With each change and on the main branch Agenity writes down how many tests ran, how much of the code they reach, how many functions are too complex, how many lines stand there twice, and what the linter finds. What could not be measured is a gap with its reason, and never a zero.
- **Choose the colours of Agenity.** Behind your picture, under Appearance, stand six: Ocean, Forest, Clay, Violet, Graphite and Sun, each light and dark, and each drawn as a small page. One tap changes everything, and the browser remembers it. Who chooses nothing sees Ocean, blue on white; the yellow of before is Sun.
- **Your work runs on your subscriptions, and on nobody else's.** When several people use one Agenity, the agents work on what belongs to the person who has ordered the work. When that person has none, or theirs is used up, the work waits and says whose it needs. Nobody can rename, move or remove the subscription of somebody else. Somebody else who orders work in the project can take it over with one tap, and then it goes on with theirs. An agent that works on your subscription takes orders from you alone. One that takes orders from all of you, and whatever it starts, runs on what the installation pays for.
- **You see where you are signed in, and what is yours.** In your Profile stand the projects that you are in with what you may do there, and your open browsers, with whose link each came in, and you sign out in any of them. When another browser comes in as you, the page tells you.
- **Agenity knows who comes through the sign-in of your company.** With a gate such as oauth2-proxy in front, start it with `AGENITY_AUTH_MODE=oidc` and the address of your sign-in service. Then Agenity checks for itself, at each request, that this service has signed who comes, and believes no other header of the gate. `AGENITY_FIRST_PERSON` says to whom everything from before belongs. Set it before you switch: where there is something from before and nobody has said whose it is, Agenity lets nobody in, and the page says why. A phone goes on for three days after its person has last opened the page; `AGENITY_PHONE_DAYS` is another number. How to set it stands in [the record](docs/adr/0029-people-sign-in-as-themselves.md).
- **A ticket is done when somebody who did not build it has seen it work.** Until now it was done when the agent that had built it closed it. Now its points count only when another agent has used it, or you have, and says what was seen, with a picture, an address or what the program printed. Whoever built it cannot say so, by no way: not with the tool, not with a label at your Git server, not by closing the ticket. Each ticket says "Proven when: ..." before the work begins. What only you can see waits for you on Home and on the Board in red, with "It works" and "It does not work", and rings your phone once; what you write there goes to whoever repairs it. When the ticket goes back before you have looked, the question goes away by itself. The points of your projects do not jump back: what was closed until this update counts as before.
- **Each type of ticket is proven in its own way, and Agenity looks up what it can.** For a repaired fault an agent names the test that holds it from now on, and that test has to stand in your code. For a new test it shows what it says with a fault planted and without. Where something was to become smaller or faster it shows both numbers, and they have to differ. The findings of a review lead to tickets that there are. Whoever builds a ticket cannot give it another type meanwhile to have it easier.
- **Tap a ticket and read all of it.** When it is proven, its way with the time of each step, who worked on it with which model and how many tokens, what somebody saw, what it changes, and what was said about it. It opens over the page where you are, also from a link in a message, and it has an address that you can send.
- **Ask your project why something is as it is.** Library is a place of its own. You ask in your own words, and you get the places in the decisions, texts, commits and tickets that say it. A tap opens the text there. Below it you see how things belong together: what a decision rests on, which ticket and which commit speak of it, each line with its sentence. A decision that was replaced says by which one. When nothing answers your question you read "I find nothing about this", and no guess. It goes by words: what is written in another language, or in quite other words, it finds only with a PostgreSQL beside it (below). While Agenity is still starting, it says so, and your answer comes by itself. When a Git server does not answer, you read which one and can ask it again.
- **What you keep for the project is found again.** A page that an agent has shown you and that you kept is read as you see it, with its headings and tables, a moment after you kept it. The Library finds it by its words and by what the agent said about it, says which decisions and tickets it names, and leads back to the message in your chat. A picture is found by what the agent said about it.
- **Your contracts and price lists are in the Library, clause by clause.** Put Word and Excel files into the repository and ask "What do we pay for a late delivery?". You get the clause itself, with the number that stands in the document, and a tap opens the contract there. When an amendment has changed that clause, you read so beside it, and its words stand first. A changed sentence in Word that nobody has accepted yet is counted, so you see that the text is not agreed. Below it you see which documents name each other, which name the same company, and which speak of the same without saying so. Slides cannot be read yet: the Library says how many there are, and finds them by their names.
- **PDFs are read too, as you see them.** A contract that you have only as a PDF is asked and opened like one from Word: by its clauses, with its tables, also in Arabic. What stands on the page so that nobody sees it, white on white or behind a picture, is not read, and you are told that it is there. When a scanner has put its own text over a page, a line above the document says that letters and numbers can be wrong.
- **Scans and photos of pages are read too.** A contract that somebody has scanned, or a page that you took with your phone and put into `docs`, is read from its picture: print in Latin letters and in Arabic, also both on one page, with its clauses and tables. You ask it and open it like any other document, and a line above it says that letters and numbers can be wrong there: in a clean scan about one letter in a hundred, in a poor one or in Arabic more, in old Arabic books nearly one in ten. One page takes about half a minute, so it goes on behind the work of your agents, and the Library says how many pages are still to come. After a restart it goes on where it was. An installation brings what it takes. On your own computer the Library says how much that is, 42 MB, and fetches it once, when you want it. Your files stay where they are. Handwriting is not read.
- **Your documents in OneDrive and SharePoint are in the Library too.** You connect your account, choose a folder or a library of a site, and its contracts, price lists and minutes are found beside those of the project, clause by clause. A tap opens the clause, and from there the file at Microsoft. What is changed, moved or deleted there changes here by itself. Agenity only reads, and only what you have chosen: your whole OneDrive cannot be taken at once. Nobody finds a document here that they may not open at Microsoft, nor hears that there is one; an agent finds what all of you may open who take part in the project. What it says once it has read one is read only by those who may open it, in the chat, on Home, in the events, on its screen and on the phone: the others read "Only Grace reads it." Files, commits, tickets and plans are read by everybody, and the page says so before you choose a folder. A file that does not open, or that would take too much memory or time, stops nothing: the Library names it, and the next one is read. When much is gone at once, Agenity asks you before it takes anything away. Disconnect, and what runs ends within a second, and what was read is deleted here, with the sign-in, also from the disk. The page names the folders of your account that other projects have, and you take each away there too. Your connection stays yours when somebody else becomes the person whose Agenity this is. Where agents have no container of their own, only somebody who uses this Agenity alone can connect an account; as soon as others come in, the connection rests, and the page says why. Before the first time, somebody makes your Agenity known to Microsoft; the page says how.
- **Follow a contract to everything that hangs on it.** Open a document in the Library and tap "Follow it over several steps". You say what it shall lead to, say rules and laws, and through what, say a company. You get each way with its steps, and each step is a sentence from a text with its page, which a tap opens: this contract names a supplier, an inspection names the same one, its protocol points to a rule. It says that these texts name each other, and not yet that the rule holds for you. Your agents can ask the same.
- **Find what a text says in other words.** Connect a PostgreSQL with pgvector, and the Library also shows passages that mean the same as your question, also in another language. They stand apart under "In other words", because near is not yet right: look whether they answer it. A small model on your own machine works it out, and no text goes to anybody for it. In OpenOva the platform's own model does it. While none answers, the words are compared as before, and the page says so.
- **A way over several steps comes at once, also with ten thousand documents.** From a contract through its suppliers to the rules it usually takes less than a tenth of a second. You need no other database for that.
- **Connect a Neo4j that you have.** Your own people can then look with its own tools at how things belong together. It holds a copy of that, and no sentence of a document. Agenity itself does not ask it, so nothing waits when it is away. In the Library, "Databases that help" says for both how they stand. On a laptop you need neither.
- **Your agents ask there too, before they ask you.** Whichever program and model they run on, they find what was decided before them, with its source. They see only the project that they work in.
- **What one agent has learned the hard way, the next one knows.** When something surprises an agent and would cost the next one time, it writes it down: what broke, why, and what to do instead. Its lead looks at it and confirms it; nobody confirms their own. Then it lies in your repository, in `docs/lessons`, and every agent that gets a ticket like it has it before it begins, whichever program and model it runs on. When a lesson is wrong or old, an agent says so and why, it goes, and whoever worked by it hears that.
- **What you ask the Library is yours alone.** When several people use one Agenity they share the Library of a project, and nobody reads what another one has asked, also when an agent has looked it up for them. What you keep for yourself nobody finds there, not even by a number or by an error. An answer that you give an agent alone it does not write into a ticket, a file or the team room: with each such answer Agenity tells it who reads those.
- **Say once how you want things, and every agent that works for you knows it.** You write "no cents in all my projects, please" to one agent. It notes your sentence, and that stands under your message, where one tap takes it back. The next agent has it before it begins, also on another program or model. In the Library, under "Memory", you read all of it with the day and the message, change it, say whether it holds in one project or in all, write something down yourself, and find what you kept for yourself. "Off the record" stops the noting. What looks like a password or a card number is not noted.
- **An agent has one name on the phone too.** The app called every lead "Tech Lead", also the one to whom you had given a name. Now it is called by that name in the chats, on the Board, in a ticket, in the team room, in State and in the note on your screen, as on the page. Only a lead without a name is "Tech Lead".
- **The phone loads a project once, and after that only what is new in it.** Until now each piece of news brought all of it again, which took long on a slow line. What it knows stands there at the next start, also without a network, and it goes on from there. With an Agenity from before this version it does as it did.
- **What is yours stands on your phone too.** In the Library of the phone app, "Mine" shows what you have said and kept. You write a sentence down there, change it, say where it holds, and forget it. Under your message in a chat you read what an agent has noted, and take it back with one tap. The phone itself keeps no copy of it.
- **What is yours is locked, and "Forget it" means it.** What you have said and kept lies encrypted under a key of your own, outside of every project. The page says where that key lies and what this does not protect against. When you forget something, it is gone from the file, from the search and from what agents get, and you read what Agenity could not reach. "Take it along" gives you all of it in one file that opens without Agenity. That, and "Forget all about me", are on the page only: whoever finds your open phone can do neither.
- **Nobody notes your password.** When you tell an agent a password, a PIN, a key or the number of a card, it is not noted, however plain the word is, in English, German, French, Spanish, Turkish, Arabic, Hindi and Urdu. Under your message you read that, on the phone too, and where such a thing belongs: in the settings of an agent, under "Keys of this installation". A page or a message with a password in it is not kept either, neither for you nor for the project, and you read in which file it stands. The Library leaves such a line out, and no agent hands one on to the next. What was noted before goes at the next start. "Never write a password into a repository" is still noted, because that is a rule. A rule can miss one, so tell your agents where a password lies, and not what it is.
- **You see that you speak off the record.** Each of your conversations says so above the box in which you write, on the phone too, and one tap lets your agents note again.
- **When others take part in a project, no agent there knows what you want for yourself.** Everybody reads the tickets and the conversations of such a project. So an agent notes there only what you want in all your projects, for you alone, and "Mine" names the projects in which nobody gets it.
- **You see what an agent has made, and say where it stays.** A drawing, a page or a text stands on Home under "To look at", small, and large with one tap. It is as it was when the agent showed it, whatever the agent does after that. "Keep for the project" puts it into the repository, in the folder `docs/kept`, with who made it and from which ticket. "Keep for me" puts it aside for you alone, and you find it in the Library under "Mine". "No" lets it go. Nothing of an agent runs on your page.
- **Home is the first page.** It says how your project stands, for example "8 of 32 points left", when it is likely done, and what is new since you were here last. With several projects there is one Home above them. You also read there how often you were asked in the last days, and how long that waited. A project with tickets has its chart at the top, and when you drag its point into the past, all of Home goes there with it.
- **You get an answer at once, also from an agent at work.** An agent in the middle of a step reads your question only when the step is over. Until then Agenity tells you within ten seconds what is known: what the agent works on, how far the tickets are, and how long its steps take. It never guesses a time. The answer of the agent comes under the same question later.
- **You are asked only what nobody but you can answer.** Agents wrote much, and each message raised the same number and rang the phone. Now each one has a kind: a question for you, an answer, a decision that you can take back, something to look at, a finished piece, a problem that they solve. Only a question raises the red number and calls you, once. It says why it needs you and what goes on meanwhile, and gives you answers to choose from. The same question asked twice is one, that of a helper goes to its lead first, and one that nobody needs any more ends by itself and says why. It goes away everywhere when you have answered it: on the page, in the chat, by voice or on the phone.
- **Say "stop that", and Agenity knows what you mean.** With what you write or say to it goes what you have in front of you: the project, the ticket or the agent that is open, and the moment when you look at an earlier one. On a phone it is what you came from, in the browser and in the phone app, and there also the ticket that you have just closed or the agent whose chat you have just read. So it gives your word to the right lead, with the number and the title of the ticket.
- **Agenity checks each push of your agents.** Until now nobody but the agent itself said that its work was good. Now Agenity takes what an agent has pushed, merges it with the main branch in a folder of its own, and runs the checks of your project there. The result stands at the commit at your Git server as "Agenity: check", under the ticket, and at Home, under Quality, at "Checks after each push", with the log. The agent hears once what came out, with the first error; after two red ones in a row its lead hears it too. An agent cannot close a ticket whose check is red. You can. A check that always says yes is found: Agenity breaks the files in the copy on purpose and sees whether the check notices. The code of a check sees no key, no sign-in and no file of yours; on a Mac, and on Linux before 5.13, it is not kept from your files. `AGENITY_ROUNDS=off` turns it off.
- **No agent can make its own check easier.** Who takes a test away, switches one off, or changes what decides about the check gets the push back, also when everything is green. And a new test has to notice something: Agenity runs it with a program that it has broken on purpose, in Go, TypeScript, JavaScript and Python, and one that is content even then counts for nothing. An honest change needs one sentence. The agent says why, and another agent, who has not written it, says yes or no. Only when there is no other one are you asked, on Home, with what is different and why. At the Git server that Agenity brings, only what this check has found good comes into the main branch, and Agenity itself brings it in. At your own Git server nothing is set for you. Why it is so stands in [the record](docs/adr/0049-no-agent-weakens-its-own-judge.md).
- **Agents who have no part in a ticket say how big it is.** Until now that was the Tech Lead, who also gives it out, and all your charts count those points. Now two agents of two makers say it, and neither sees the card of the other. Only where they are far apart a third one comes, and all say it once more. A ticket that nobody can size goes back with what is missing. You see each card with its reason in the ticket, and what it was like in the end. If you see it differently, choose a card yourself: your word counts, always. Nobody waits for it, only subscriptions with much room are asked, and what it uses stands in the costs of the ticket.
- **Each check has a box of its own.** Where podman is on your computer, or where Agenity runs in your cluster and can start agents there, a check no longer runs beside Agenity: it gets a container, which goes away with all that is in it when the check is over. It sees none of your files, none of your accounts and no other check, and it cannot take the memory of your agents. Several run at once now, as many as have room, and one that waits says what for, how many go first and about how long. More has a new part, "Checks": where they run and why there, how much memory and disk each may use, how many at once, how long each may take, and which hosts on the internet they reach. When a check needs another host, its result names it, and one tap allows it for that project and checks again. What ended a check stands in its result: the memory, the disk or the time, how much there was, and where you can raise it. When you do, it is checked again by itself. In a cluster a box reaches nothing but Agenity: not the internet, not the cluster, not an agent. Agenity tries that before each check, and where the network of a cluster does not hold it, no box is used and the page says so. Elsewhere, without podman, all stays as it was, and the page says that too. The image of your agents has to be built anew once (`make agent-image`).
- **Your own cluster can run the checks, wherever your Git server is.** Your code can lie on GitHub, and its checks run on the Kubernetes in your building. Under Connectors, at "Checks run on", you give it a name and get one command for Helm. It calls Agenity: nobody opens a port in your building, no key of your cluster leaves it, and it needs no account at your Git server. Then you choose it at the checks on the same page, and from then on every check of your projects runs there and nowhere else. When it does not answer, the checks wait, the page says for what and since when, and nothing turns red for it. The result stands at the commit at your Git server as before, without the name of your cluster. A box that has ended leaves your cluster after a minute, also when the line does not come back. Agenity hands out its own chart, so the command always fits your version. Where your company has rules of its own, such as a proxy, its own certificates or its own registry, the page says what to add to the command. After an update of Agenity the page says that a cluster is of an older version, and a new command brings it up to date without cutting what works there. For now this is for the checks; agents do not run there yet.
- **"Not checked" is an answer of its own.** When podman, your cluster, your computer, the network or a server stands in the way of a check, nobody knows whether the push is good. It says so then, instead of "red", and no agent repairs a project that is not broken. An agent cannot close that ticket either. You can. Agenity tries it again by itself, and as soon as it goes, the answer comes. Your lead hears what stands in the way and what helps, and you read it once in your talk with the team. The same when a check has waited for more than ten minutes for memory, for room on the disk or for podman.
- **A check says what it has checked.** Beside the commit of the push stands the one of the main branch with which it was joined, at Home, at the ticket and in the log.
- **At the Git server that Agenity brings, each project has a login of its own.** It is for that project alone: its agents read and change its code, its tickets and its pull requests, and those of no other project. The server itself and who may do what there are Agenity's. A new project gets its login when it is made, and one that you have already gets it with the update, by itself and while the work goes on. There is nothing to set. Why it is so stands in [the record](docs/adr/0043-each-project-has-a-login-of-its-own.md).
  - **If you have a clone of your own there,** outside of Agenity, and it signed in with the login of the server's administrator: that login ends with the update, and your clone can neither fetch nor push with it any more. Nothing in it is lost. Either open the project in Agenity and bring over what you have not pushed, or make an account of your own at the server, with the commands of Gitea on that computer, and let it into the project.
  - **An account that you made there by hand** goes on reading and writing where it was let in. It administers the server no more, nor a project of Agenity, and the log of Agenity names it. When you have connected it in Agenity, Agenity writes in the projects there with its own account all the same. One that you do not know can be removed with the commands of Gitea on that computer. If you have the pages of the server open as its administrator, they end with the update too.
  - **Only this server gets these logins.** Before Agenity sends one it makes sure that it speaks with the server that it has started itself. When another program on your computer has taken its address, your projects there wait until that one has ended, and you read why.
  - **What is written in one project works in that project alone.** "Closes #3" in a commit, a comment or a pull request closes ticket 3 of that project, as before. When the words name a ticket of another project there, nothing happens to it, also when you keep a file or merge on the Board. What you do on the Board there shows the account "agenity-itself-" with the name of the project, what its agents do shows "agenity-" with that name.
  - **Two projects there whose names look alike have a folder each,** for example "my-app" and "my.app". If both were opened in one folder until now, the one that is opened next gets a new folder. What was not pushed stays in the folder where it is.
- **A new project begins with its commands.** Each repository that Agenity makes for you gets "Each change is tried out by itself before it counts" as its first ticket, which says why it comes first: seven commands in `mise.toml` (setup, check:fast, check, walk, build, deploy, undo) and one workflow file for GitHub, Gitea and Forgejo, or one for GitLab. They are yours and run without Agenity. `agenity commands web` (or `go`, `python`) writes them into any folder and calls what is there already: just, make or your npm scripts. `agenity mise run check` runs them, and brings mise when you have none (44 MB). In a project that you have already nothing changes until its `mise.toml` has a `check`.
- **Each day of a project is kept as it was.** The charts of a project are counted from the tickets of today, so last week changes when somebody sizes a ticket again. `GET /api/v1/teams/<name>/progress` now also gives each day as it was, with what moved in it and why: planned, found, wished for, sized again, dropped, proven or opened again. A ticket that was more work than somebody thought keeps its size there. The charts themselves do not draw these days yet.
- **Agenity remembers what happened to each ticket.** When it was made, sized, begun, merged and closed, which agent did it, when another one went on and why, and the tokens that it took. It is the same for every program and every model. What you write, what you pay and which accounts you have is not in there. The burn-down and the board of an earlier moment come from it.
- **You see when your project is likely done.** Under the sentence at the top stands "Likely done Friday, 05:00, safely by Friday, 22:00", and the burn-down goes on to both. Agenity counts it from what your agents really finished in the last days, nights and waiting included, and nobody has to promise anything. It checks itself: the same question asked on earlier days is compared with what happened, the safe date moves by how late those came true, and you read how often it held here: "The safe date held 17 of the last 20 times." Where fewer than four of five held there is no date, and you read that your project is hard to foresee. While there is too little to go by, one sentence says what is missing.
- **You see how far a project is, and you can go back in time.** The progress of a project, at Home, begins with one sentence, "25 of 35 points proven", what is left and where it stands, and a burn-down with all that there was to do above it and what waits for its proof as a band. Drag its point and all of the page goes back to that moment: the numbers, the board, who worked on what. You read what happened there, and one tap opens that ticket. "Replay" shows the project from its first moment to now. A red bar says that you look at the past, nothing changes in it, and "Back to now" ends it. The address of the page has the moment, so you can send it to somebody. It works with the keyboard alone, and a screen reader hears the numbers of the moment.
- **Home answers what you ask of a project.** What stands still? When is it done? How fast does it go? Is it good? What does it cost? Does it wait for me? Where does work pile up? Who worked on what? How long does a ticket take? Each is one sentence with its numbers, a picture, and the tickets behind it with one tap: "8 of 11 proven tickets were right at the first try", "A proven point took 333 thousand tokens", "Half of the tickets here are proven within 25 hours". They go back in time with the page. What nobody knows is said so, and is never a zero.
- **All your projects at one glance.** With several projects each has its burn-down as a small line on Home, on the phone too, and the sentence beside it says when nobody works on a ticket that is in work there.
- **You see at once when nobody works on a ticket that is in work.** A ticket could stand under "In work" for days while its agent was stopped, waited for its subscription, or waited for you. Now that is the first thing on the Home of a project: how many there are, who has them and why nothing happens. What only you can end is red, what goes on by itself says when.
- **Send somebody the moment that you look at.** "Copy the link" stands in the red bar, and whoever opens it sees the project as it was then.
- **A project without sizes is counted in tickets.** While nobody has given a size, the page says "3 of 12 tickets" and no longer counts points that nobody gave.
- **The past stays as it was.** Until now the charts were counted from the tickets of today, so last week changed when somebody sized a ticket again. Now each moment shows what was known then, and a ticket that was more work than somebody thought keeps its size. When your Git server does not answer, you see what was known and since when.
- **`agenity try-models <source>/<model>...` says which of these models answer.** It starts an Agenity of its own for that, with the sources and keys of the installation, asks each model through an agent, and leaves nothing behind. It never prints a key. On Kubernetes `helm test` can run it.
- **You can let any agent go on with another model, at any moment.** "Continue with ..." stands in the menu of each agent, in its details and above its terminal, with what you have connected: the models of each subscription and those that cost per use. The agent finishes its step, writes down where it is, and the next one goes on under the same name, on the same branch, with the same tickets, in the same chat. A lead goes on leading until the next one knows the work. You see where it stands, and then one line in the chat says on what it runs now. If the new model does not start, the agent goes on as before and you read why. Your choice stays, until you take "As its role says".
- **Agenity itself is there with any model that you connect.** Until now it needed a Claude subscription or a model that its source had marked for it. Now, without a subscription, the first model that you have connected answers, and you can choose another one. Beside a model that we have not tested with Agenity you read "not tried yet for this".
- **No work without a ticket, and none that is left lying.** At the end of each step Agenity looks for itself whether there is a ticket for what was done and whether it is committed and sent, the same way for every program and every model. When something is missing, it tells the agent once. If it is still missing after that, Home says so in one line, such as "Work without a ticket". A question makes no ticket.
- **Agenity itself can run on ChatGPT, GLM or Kimi.** Each brings its program, Codex or OpenCode, and there too Agenity has only its four tools: no file, no shell, no web. When the one that you have chosen has no room left, your other subscription answers, and you read which one.
- **Work goes on by itself after a restart.** After an update or a crash your agents came back and then did nothing until somebody wrote to them, and those on OpenCode knew nothing of what they had done. Now each agent that was in the middle of something is told once to go on: with its ticket, its last order word for word, and what lies in its folder and is not saved. One that lost its conversation gets its orders and its own last words again. A lead whose project has an open ticket hears who came back and what each was doing. You read one line in the chat of the project: since when Agenity was away, and that the work goes on. An agent that you stopped or paused stays as it is, one whose spending limit is reached waits, and when Agenity ends again and again, nobody is told more than twice in ten minutes. After three times within an hour in which nothing was finished, neither a commit nor a ticket, the work stands still and uses nothing up. You read that once in the chat, with what is known of the reason, and it goes on when you write there. So a build that uses up the memory each time no longer empties your subscription during the night.
- **In your own cluster an agent gets a container of its own by itself.** Where the installation can start agents on Kubernetes (`elsewhere.kubernetes.enabled` of the chart), a new agent on OpenCode goes there without anybody choosing it, a lead too, when its project is on a Git server. So no agent takes the memory of another. Agents on Claude stay beside Agenity until the cluster has a place for their sign-ins (next point), and Settings, "Where agents run", says who goes where. The cluster keeps 1 GB of memory and half a processor for each and lets it use up to 4 GB and 2 processors; the first two are values of the chart (`elsewhere.kubernetes.ask`). When the share of the cluster is used up, you and the lead read what is full and who can change it. An agent that was there before waits and is tried again until there is room.
- **The agents that you have already get containers of their own too.** Where the installation can start agents on Kubernetes, each one moves when it has nothing to do, one after the other and the lead last. It keeps its name, its tickets, its chat and what it knows: Claude Code and OpenCode go on with their conversation. If a conversation does not come along after all, the agent gets its orders and its last words again, and you read it. What it has committed goes to a branch at your Git server first. What is in no commit goes only to its new container, never to the Git server, so no key that lies in a folder gets there by a move. A program that it had started ends, and files outside of its repository stay where they are; the chat says so before. What git leaves out and what looks like a key, such as a `.env`, stays in the old folder too: you read its name, and the agent asks you when it needs it. A container ends only when all that lies in it is safe; until then it stays, and you read why. If one does not start there, it goes on where it was; after the second time you read why. Settings, "Where agents run", says how many still share the one container, and turns this off. "Continue with ..." moves a single one there, or back.
- **You answer a question in the notification, without opening the app.** Its answers are buttons there, "You decide" is always among them, and you can write your own words. Your phone asks for your face, your finger or your code first. If your answer could not be sent, you read that and why. The number on the app's icon is that of the questions that wait for you.
- **An iPhone tells you about questions too.** It rings at once while you speak with Agenity and for about half a minute after you have left the app. After that iOS lets the app look only now and then, so a question can come minutes or hours later. The settings of the app say so. An Android phone rings at once, always.
- **On an iPhone you speak on with the screen off.** Put the phone in your pocket: Agenity hears you and reads its answers aloud. A note says with whom you are speaking, and ends it with one tap. After a minute and a half without a word, or when it cannot hear you any more, it says so and ends by itself.
- **The phone app stands at once when you open it.** You see Home, State and your chats as they were the last time, with how long ago that was, and a moment later as they are now. Without a network they stay readable.
- **Your project has sprints of four hours, and nothing waits for them.** They begin by themselves when eight tickets are open and somebody works, and end by your clock. Home says what the one that runs promises, which ticket is its goal, and what the last ones brought: new things, upkeep, repairs and what was learned, each with its own pattern. Tap one that is over and you read what was promised and kept, what came in between, what came back and what held it up most. When it kept less than it promised, your lead changes one thing, and you see which. Urgent work goes in at once and stands there as added. Under "Change" you choose two hours, four or a day, or none at all: points, burn-down and the date of the end do without them. After some sprints the page says which length fits what was measured.
- **Each ticket says in its title what will be there.** How it is proven stands below it, in its own line. A lead cannot write a second open ticket with the same title.
- **"All is done" means proven.** Before your lead tells you that its work is finished, it hears which tickets are not proven yet, with their numbers, and goes on or tells you what is left.
- **The page Records goes on by itself.** What happens while it is open comes in at the top, and the earlier ones that you asked for stay.

### Changed

- **For developers: the Git server that comes along is a folder.** What is its own, its settings, its container and its logins, lies in `connectors/gitea/server`, and another one is a folder beside it ([ADR 0106](docs/adr/0106-the-git-server-that-comes-along-is-a-connector-too.md)). Nothing changes for who runs it: each project stays with its address, its history and its logins, and a container of it goes on.
- **For developers: another engine for containers is a folder.** What podman, Docker and the cluster do in a way of their own lies in `connectors/podman`, `connectors/docker` and `connectors/kubernetes` ([ADR 0105](docs/adr/0105-where-agents-run-is-a-connector-too.md)). Nothing changes for what runs: agents, their folders, their limits and what was chosen for them stay.
- **"My subscriptions" is "My accounts" now, with one row for each account.** Behind your picture you see all that you have connected: AI, code, voice, computers, documents and tools, by kind. A row says whose service and which plan it is, how much of the week is used and when it is fresh again, and how many agents work on it. What is wrong stands in red, and where nothing is said, all is well. "Change" opens the account beside the list: there you say what it is for, hand the work over, sign in again or remove it. "Add an account" asks for the kind, then the service. The address of before leads there. Models at an address of your own and what your installation brings stand under Connectors, Models, and the accounts of others with their service.
- **Sources, Memory, Projects and Users are lists over the whole width.** In the Library each source, each account with its folders and each database is a row with one thing to press at the right. In your own Memory "Write something down" and "Off the record" are at the top right, and one row says where all of it lies and opens the rest. "Who waits for whom" and "Projects with others" are rows too. What was explained between the lists is behind the question mark at the top right. A row that opens under itself shows an arrow for it.
- **Every list of the menu has short rows.** A row is the name, one line below it, and one thing to press at the right. Inbox, Results, Library, Board, Users, Rules, Records and "Who waits for whom" show more on one screen that way, and a click on a row opens the rest: the whole question, why a check is red with its log, who starts a step with a key.
- **The pages behind your picture have one line for each thing.** In Profile, When to tell me, Appearance, Voice and My devices the name is at the left and what you set is at the right of the same line. The six colours are in one row, "Sign out" is beside your name, "Sign in on another device" is beside where you are signed in, "Connect a phone" is beside the title, and what a voice costs is beside its name.
- **The hosts that a check may fetch from belong to the languages.** Nine were open for every project. Now each language brings its own: when you switch Python off for a project, its hosts are closed there. Those of Rust are open now too, and you need not add them any more. The ones that you have added stay.
- **When nobody brings the browser, the checks say so.** The result is "nobody knows" with the reason in one sentence, and not a red check. An agent that runs the walk of its project reads the same sentence. The lines about the browser in a log name the tool that you have chosen.
- **Each of your agents has a container of its own, and nothing has to be set for it.** In a cluster it is a Pod, on a computer it comes from podman or Docker. That holds also for an agent without a repository, for one that only helps another, and for the checks, which run the code of a project. Agenity itself stays where it is, and nobody else runs beside it. What you have to know before you update: on a computer without podman or Docker no agent starts any more, and each says what is missing; install one of them, build the image of the agents (see the README) and start Agenity again. The checks need podman and that image: on a computer with Docker alone your agents run, and the checks, which could run beside Agenity there until now, stop and say why. In a cluster the installation has to allow containers (`elsewhere.kubernetes.enabled` in the chart). Who ran beside Agenity before goes out at the next start with its files and what it knows. Where something cannot go along, you read first which agent it is and what would stay behind. An account of Claude that has not signed in there asks for it once, in the terminal of its first agent, and the page says so before. A program that has no container of its own yet is grey in the choice and says why. In a cluster, copies, settings and hooks that were written there before are made anew. A project of the built-in Git server in whose folder lies something that Git does not make there is laid aside, and you read where; all others go on. A file that you or an agent laid beside those of Git in the `.git` folder of an agent, such as the text of a commit, gets `.before` at the end of its name there. Whoever runs the installation can allow agents beside Agenity again with `AGENITY_AGENTS_BESIDE=1`, to save memory for example: the log and the page Places say so, and the way out to what you connect is not used then. `AGENITY_AGENTS_APART=1` is understood as before and wins over it. The Helm chart now makes a Pod for each agent and a disk for each Claude account by itself (`elsewhere.kubernetes.enabled` and its `signIns.enabled` are on). For that the cluster has to be Kubernetes 1.30 or newer, and whoever installs the chart needs the right to create its admission policy, or switches that off where the cluster has one of its own.
- **OneDrive and SharePoint are connected where everything is connected.** Under Connectors, "Microsoft 365" has the sign-in, your account and its state, and the two can be switched off each by itself. The folders stay in the Library, Sources: you choose them there and read what came of each. What you have connected goes on without a step, with its folders and all that was read. When a place is switched off, nothing of it is found until it is on again, and then it is there at once.
- **Connectors and Places are one page, with one line for each job.** Models, code, where agents and checks run, the test place, releases, voice, sign-in, documents, tools, events: you read who does each of them now, with how many accounts, and what is wrong with it, all on one screen. "Change" opens what there is to choose beside the list. One tap takes another one, and below it stand the connected services with their accounts. What comes built in has a line too, such as the scanned documents and the security checks. What nobody has set up yet is named in one line at the end. With a project in the filter you read what that project uses. Places is out of the menu, and each of its addresses leads to the line that took its place.
- **The step that pushes an image proposes the registry of your Git service.** Until now it proposed ghcr.io to every project. Projects on GitHub still get that, projects on gitlab.com get registry.gitlab.com, and for all others the field is empty and you fill it in. Steps that you have accepted stay as they are.
- **A new tool of somebody else is a connector from its first day.** A test finds each program, address and image that the daemon uses, and is red for one that is neither a connector nor in the list of what is part of the system, stays with a reason, or still moves. That last part only gets shorter (`docs/PLUGINS.md`).
- **Connectors and Places are one page, with one line for each job.** Models, code, where agents and checks run, the test place, releases, voice, sign-in, documents, tools, events: you read who does each of them now, with how many accounts, and what is wrong with it, all on one screen. "Change" opens what there is to choose beside the list. One tap takes another one, and below it stand the connected services with their accounts. What comes built in has a line too, such as the code map and the security checks. What nobody has set up yet is named in one line at the end. With a project in the filter you read what that project uses. Places is out of the menu, and each of its addresses leads to the line that took its place.
- **"About Agenity" is behind your picture,** beside Appearance. It was a tab of Places.
- **A step with a key that you have accepted runs without a question from now on,** also one that you accepted before this version, unless you had chosen something else for it. "You are asked", "never" and your own limits at a step stay as you chose them. To be asked before every run, set "You are asked before each run of a step with a key" to "yes".
- **What waited in your Inbox for a yes that is no longer needed ends by itself** when this version starts. One line says how it goes on, and the agent goes on.
- **An agent in a container of its own deletes what it likes in there.** The container is its limit, and nobody is asked. One that runs beside Agenity still asks.
- **Work that stands still is tried again by itself:** after an hour, and then after longer pauses, up to twelve hours. A word of yours lets it go on at once. Until now it waited for that word.
- **When the lead of a project is gone, its helpers go on** within the limits of the project. Until now each new one waited for you. They still stop when you have said no to the plan.
- **You can no longer have another project asked once more from your Inbox.** Agenity has asked it twice by then, and your project goes on without it.
- **A step that an agent proposes is in your Inbox, as a task.** Until now it stood only under Rules, Keys, and nobody told you.
- **Your agents begin light.** Before its first word of work an agent reads what Agenity tells it and which tools it has, and a program gives that to its model again at each step. Agenity has made its own part of it much smaller: each agent has at hand what one of its kind uses in every piece of work, in a few sentences, and finds all other tools in one step behind `agenity.more_tools`. What it may do is the same as before, and the steps of an agent read the same on its page. So the same work uses less of your subscriptions. A text under Rules that you have changed stays as you wrote it.
- **A lead that asks what a helper does gets the last lines and not two pages.** With `agenity.read_pane` it reads more.
- **An open terminal asks at each key.** Who may type there is looked at with every key, not only when the terminal is opened or a right changes.
- **Wherever you connect an account for code, the page shows the Git services that there are,** in the order of their names, and each says itself where its token is made and what to choose there. Your accounts and projects stay as they are.
- **A project at Bitbucket gets no workflow file any more,** for nothing there would run it. A note says that Agenity runs the checks itself.
- **For operators:** in the answers of the API `github_url` and `team_github_url` of a session are gone. `repo_url` and `team_repo_url` say the same for every Git service. `agenity commands` takes `--github` and `--gitea` beside `--gitlab`.
- **Chat and Team are one place on the phone too: Agents.** The same agents stood in both. The list of all conversations went up in it, and the live conversation begins with the wave in the message field. The choice of a project on each place is gone, because the filter above has it.
- **The settings of the phone app are four pages under More:** Voice, When to tell me, Appearance and This phone.
- **The text field at the bottom stands on Home, Agents, Board and Library only.** On Rules, Connectors, Users, Places, Records and your own pages it took room and was not needed.
- **Each setting has one place.** The length of a sprint, the minutes of a check, how many helpers work at once, and "ask me before bigger work" were set on the Board, under Quality and in Places. They stand under Rules, Limits now, and those pages lead there. What you had set is there. The tab "All agents" of Places is gone. Who may change a rule may change the length of a sprint.
- **"Project rules" and what every agent hears about its place are texts under Rules.** The tab in Places and the fields in the settings are gone, and their addresses lead to the new place. The file of a project follows the text, and a text that you write into that file yourself becomes the rule where there is none.
- **Steps with a key are made, read and changed under Rules, Keys.** Board, Pipeline still has the runs, and the button for one. Which agents may ask for a step is a choice now: as "Who does what" says, the lead, every agent, or only you.
- **In the API, `/api/v1/rules/limits`, `/texts` and `/library` change what is set there.** `POST /api/v1/teams/{name}/flow`, `together` and `ask_first` of `/api/v1/setup`, and `POST`, `PATCH`, `DELETE` and the import of `/api/v1/skills` are gone. An agent is refused at each of the new addresses.
- **No provider is a part of the program any more.** Each of them is a connector, with its address, its models, its prices and its own sentences for what goes wrong. What you had connected stays connected, and you sign in nowhere again.
- **No maker of models is a part of the program any more either.** Which coding programs read its key, with which model an agent begins, what its cache costs and how its models are written stand in its connector. Your accounts, your chosen models and your agents go on as they were.
- **The two small coders of Agenity take a model of any maker with the form `openai-chat`.** They hear from Agenity where it is and which variable has its key, and get that key and no other. Started by hand they need `--model`, `--base-url` and `--key-env`; they have no list of makers any more.
- **An agent for which you chose a model starts only when its program can use it.** Before, a program asked the maker that it knows for a model of another one, or took a model of its own without a word. Now it does not start, and you read whose models it can use. The default model of the installation stops nobody, and a program that takes no key at all starts as before.
- **A program of your own without `keys` in its file** gets the keys of the makers that name it. With `keys: []` it gets none.
- **For operators:** the forms in which a plan says how full it is are `percents` and `counts` now. Files that say `glm` or `kimi` work as before.
- **Connectors begins with what is connected.** Each has one page at the side with its services, its accounts and its settings. You add another account there. Which kind you see is in the filter at the top.
- **OpenRouter is in the list of models,** and you no longer type its address.
- **For operators:** `--iogrid-endpoint` is gone, and so is the field `x-iogrid` in the cards of agents. Files in `/etc/agenity/register` work as before.
- **The files of an agent are plain rows under Results.** No box scrolls inside the page any more. A long folder begins with its first twenty files and a button for all of them, and a file opens in the place of the list.
- **Record says each thing once.** The ticket, the program, the model and how the agent is stand above, and no longer a second time in the list below.
- **In a ticket the eight steps stand where the bar with "In work" and "Checks" was.** What an agent has tried stands at the step "Test place", and no longer in a part of its own.
- **Repairs of our own work bring no points any more.** A bug that repairs what was built in the last 14 days does not make the velocity better. Its points stand apart, at the sprint, the velocity, the burn-down and the course. Sprints of before stay as they were, and each picture says from which day on it counts like this.
- **People is called Users now.** Your saved links lead there. With a project chosen it shows who is in that project, as before. What was "Orders work" and "Looks and comments" is called Builder and Viewer everywhere. The list of the projects with who is in each stands on Projects.
- **A new user has a name from the beginning.** A link that is for nobody in particular can no longer be made on the page. Those you have sent still work.
- **To remove somebody who alone owns a project, you say who owns it next.** Until now the project was left without an owner.
- **Chat and Team are one page now, Agents.** Every link that you have saved leads to the same thing there. Who is at work, stopped, on a schedule, on an event, from elsewhere or finished is a state in the filter at the top, with how many there are of each, and no longer a row of tabs. Your own arrangements of panes are where they were, at their address.
- **The skills stand under Rules.** The tab "Skills" in Places is gone, and its address leads to the new place. Which model you look at is now in the filter at the top, beside the project.
- **The roles of your agents stand under Rules.** The tab "Roles of agents" in People is gone, and its address leads to the new place. Roles that you had made and the skills you had chosen are there. In the API, `/api/v1/rules/roles` changes a role; `POST`, `PUT` and `DELETE /api/v1/roles` are gone, `GET` stays.
- **Your Tech Lead merges, and not every agent of the project.** Who counts the points, who reads a second time and who may ask to put something live follow the same table now, and so does what each agent is told. An agent that works alone does all of it, as before.
- **A page begins with what it is for.** Its title, its tabs and its button share one row, and the sentence below the title is gone. So more of the board, the list or the agents is on the screen at once. How long a sprint takes stands in the row of the sprint.
- **You change the project in the filter.** The projects no longer stand in a row at the top. "New project" and "All projects" are in the filter as well.
- **What waits for you stands in one place.** Until now the same question stood at Home, in the chat and at the bell. Now Home and the bell show the first of the Inbox, and a tap leads there. The chat still has the answers to the last question above its field. Every number, also on the phone, is counted once, by Agenity itself. What waited for you before the update is in the Inbox after it.
- **The columns of the Board are under Board, Sprint.** They have what the sprint has, and with one tap every ticket. Beside them stand the sprints that were under State: what this one has kept of its promise, and what the last ones brought. The checks after each push are under Board, Pipeline.
- **Story, Bug, Test, Text and Research are small signs in their own colour.** Each ticket keeps its exact type. A question that somebody looks into is called "Research" now, and a document "Text".
- **Claude Code puts its pages here, and no longer on a page of its maker.** Such a page lay in the account of one subscription, where nobody else of the project could open it. If you want it as before, say so in the settings of that agent, and Agenity leaves them as you wrote them.
- **The Library has parts.** Artifacts, files, memory, what hangs together, the sources and the map of the code each have a place, and a switch says whose you see: yours, those of the projects, or those of the organization. Links from before lead there.
- **After a new version, a helper on another computer starts without the long wait.** Until now the first one on each computer waited seven to nine minutes, because all the programs in its image came again with every version of Agenity. Now a computer that has the last version fetches only Agenity itself, about 18 MB, and a program that has a new version. Everything comes anew with this first version, and once a month, with the repairs of the system.
- **The Board has a column for each step.** Wishes, Ready, In work, Waits for proof, Proven, and Set aside while something lies there, each with its points. Backlog became Wishes (it does not say yet when it is proven, or how big it is) and Ready, In review became In work or Waits for proof, Done became Proven. A card is there at once where you put it; if that is refused, it goes back and you read why. With the keyboard, Shift and F10 on a card move it.
- **The phone app has five places, the same as the page: Home, Board, Talk, Team and Library.** Home says how your projects stand and what waits for you, and you answer a question there with one tap. The burn-down stands at its top, with when the project is likely and safely done. Tap it, or "How far it is", and State opens with everything else that it answers. Drag its point, and Home, the numbers and the Board go back to that moment. Board shows each ticket with its way, who has looked at it and what was said. Library answers with the words of your project, and a tap opens the source at its place, with what replaced it and what else speaks of it. A ticket shows what somebody saw who tried it, with the picture. Only Home has a red number, and it counts what waits for you, not what you have not read. Team shows who works on what, on which model, and has a red dot while an agent stands still until you sign in again or pay. The chats and the settings are now under "More", at the top right, and the chats also at the top of Talk. With an older Agenity the app shows what that one has.
- **State on the phone answers your questions too.** What stands still, when it is done, how fast it goes, whether it is good, what it costs, whether it waits for you, where work piles up, who worked on what and how long a ticket takes: the same sentences and numbers as on the page, and one tap leads to the ticket. What waits for you stands first and is red. In the Library a part of a text opens at its place, and "Go to the message" leads to where an agent has shown it.
- **The phone app has the new look too.** The same letters, colours and signs as the page, light or dark as your phone is, with a new icon. It follows the size of letters that you have set in your phone, also a very large one. The conversation aloud is dark, with your words and the answer in large letters, and the wave moves with your voice.
- **The phone app says what is going on.** Where nothing has come yet it names what it looks up, after five seconds it tells you that this takes longer than usual, and without a network it says so and tries again when you ask.
- **Your phone rings for questions, and for answers that you have not read.** A report, a finished piece or a word of thanks does not ring any more. They stand in the chat as before. Several questions within a minute are one notification, and it goes away when you have answered elsewhere.
- **Agenity has a new look.** Large, quiet letters on white or on black, as your device says or as you choose. Yellow is Agenity itself and the place where you are. Red is only what needs you, and nothing else on the page is red. Whoever has set larger letters in the browser gets larger ones, and whoever wants less motion gets none. The letters come from Agenity, not from another server.
- **The page has five places: Home, State, Board, Team and Library.** On a computer they stand at the left, and the conversation stays at the right of each of them, so you can speak about what you see. On a phone they are below, with Talk in the middle. One tap leads to each, also to the terminal of the agent that you looked at last; a second tap leads to the beginning of that place. Everything has an address: a project, an agent, its files, a conversation, a ticket, a question to the Library and its answer. A ticket opens over the place where you are, and closing it leads back there. You can send it, go back to it, and a reload stays where you were. Your old addresses still work. The red number stands at Home, in the title of the page and on the icon of an installed page.
- **A question stands there once.** On a computer its card is on Home, and the conversation beside it has the words of the question and a line that leads to the card. The same holds for something to look at. Answer it in one of the two, and both say so at once. On a phone, and in Talk, the conversation has the card with its buttons.
- **More work for a project goes to the lead that it has.** New work says who gets it, "It goes to cem, the lead of bakery, who works on this project already", and what you wrote stands in the conversation with that lead. A lead that somebody has stopped starts again for it. Until now a second project "bakery-2" began on the same code, with the same tickets, and the lead of bakery knew nothing of it. A second project on the same code begins only when you choose it under "Change", or say so to Agenity when it tells you that a project is there.
- **Without a network everything stays on the page.** Your tickets, your chats and your charts used to go away when you changed the place, and one page told the same trouble up to four times. Now they stay as they were, and one line above them says once "Agenity does not answer. This is how it was at 10:20 AM, and it goes on by itself." A place that you open for the first time says that it comes by itself. When the network is back, all of it is of now, and you never load the page again. Nobody is shown at work on a message that has not arrived.
- **What you wrote is never lost.** A message without a network says "It waits for the line" and goes out by itself, once and in the order in which you wrote, also when you have opened another conversation or loaded the page again. The same holds for your answers on Home, for more work and for what you say aloud. What you only began stands where you began it, after Escape, after a reload and after a sign-in that ended: a message, a wish for New work, an answer, "What did you see?" of a ticket. When Agenity does not take a message, one line says so wherever you are, with your words. Nobody else who uses the same browser after you sees or sends any of it: it is deleted when you sign out, and when somebody else comes in there. What has not been sent yet you are asked about before you sign out.
- **New work is for the project that you are in.** Until now it was set to the project where you had begun work last. When yours has no repository, or none of your Git accounts reaches it, new work makes a new project, and never takes another one.
- **The settings of an agent and of a team are one short list.** Each line says how it is now, and a tap opens it. Until now they were tabs, and one had to open each to see what was in it.
- **What nothing went by is no longer asked.** "Context budget", "discipline weight" and "velocity" of an agent stood in its settings and changed nothing. The API still takes and keeps them.
- **New work and "Add an agent" lie on a sheet over the page that you are on.** On a computer you write at once. What you want comes first, then the project and the lead, each in one line with "Change", and below that the leads that are there already.
- **The first steps and your connections look like the rest.** Each step says what it holds before you open it, each account is a row with what you can do with it.
- **All of More looks like the rest.** Phones, people, roles, skills, costs, checks and the rules of a project have one kind of row, field and button, each large enough for a finger. The look can follow your device again after you have once chosen light or dark.
- **The team room, the files of an agent and the panes side by side look like the rest.** A number in the team room opens that ticket where you are. A message there says to whom it went, and one that did not arrive says so in red. How a file looks and what changed in it is one choice of two.
- **Red in the list of agents is only what you can end.** A sign-in that has ended is red. An agent that waits for the limit of its subscription is not: it goes on by itself. While one needs you, a red dot stands on Team, so you see it from every place.
- **The conversation looks like the rest, and a late answer stands under its question.** An agent at work answers later, and by then you have often written something else. Now its answer moves up under the question that it belongs to, with who wrote it and how much later, and one line stands where it came in and leads there. What you write takes the whole width as soon as it has more than one line.
- **A sentence that sends you somewhere calls the place as the page does.** The settings are called "More" now, and many sentences still sent you to "Settings, Accounts" or "Settings, then Phones", on the page, in the chat and in the phone app.
- **The pages for visitors are new**: the first page, the first hour, the downloads, the look, and Agenity beside other tools. They say what Agenity does today, in plain words, show the page itself instead of drawings, are light or dark as your device is, and fit a phone. Each command on them is held against the one in the repository. The three comparisons are one page now, and their old addresses lead there. The two pages that Agenity shows when you open an invitation or scan the code for the phone app with the camera have the new look too. All of them are read without a script.
- **On a phone the page keeps clear of the notch and of the line at the bottom.** When it lies on your home screen it has the whole screen, and the five places at the bottom stood where the phone waits for your swipe. Turned on its side, the page uses the room beside the notch, and nothing that you read or tap lies under it.
- **A model has a name everywhere.** You read “Opus 5.6”, and no longer claude-opus-5-6 in one place and a name in the other: in new work, in the costs, in the plan, in the skills and in what Agenity tells you.
- **A board with hundreds of tickets opens at once on a phone too.** The first cards stand with your tap, and the rest follow within the blink of an eye. On a slow phone 500 of them took nearly half a second.
- **The page on which you sign in has the look of the rest**, and says in plain words when a token is not the right one. No link has the blue of the browser any more.
- **You see the live conversation from afar.** While you speak with Agenity it is dark in both looks, the newest words are large, and a wave moves with your voice and with the answer. It lies flat when nobody hears you. On a computer it takes only its own place at the right, so you look at the board while you speak about it. "End" ends it.
- **What you would say often is one tap away.** Above the message box stand "How is it going?", "What comes next?" and "What is new since yesterday?", and after an answer to a question of yours "Make it a ticket". What you have written in the box stays there. While a question waits for you its answers stand there alone.
- **Beside a project stands the conversation with its own lead.** With two projects the page showed the Board of one and beside it the conversation that you had last, perhaps with the lead of the other, and both were called "Tech Lead". Whoever typed "stop that" told the wrong one. Now it changes with the project, and says "Tech Lead of shop". What you have begun to write waits where you wrote it. The conversation with Agenity itself stays, because there you speak about all of them, and it is what stands beside a project in which nobody works.
- **An agent has one name, on every page.** A lead was "Tech Lead" in its conversation, "lead" with the numbers of the project and "lead-2" on the Board. Now it is the Tech Lead everywhere, or has the name that you gave it, also in its conversation. What the others write to it, such as @lead-2, stands under "About" and in the Team room.
- **What went wrong cannot be missed.** After a night one had to look for it. Now the top of Home says how much it is, "2 went wrong", on the first screen also of a small phone, and one tap leads there. It stands below the numbers of your project in one line each, beside what was decided for you, and is never cut off by many finished tickets.
- **That a lead works by a plan takes one line.** On a phone it took a fifth of every place. Now it stands on Home alone, in one line, until you have read the plan or written to the lead. "Read it" shows who helps and what it may cost at most.
- **What waits for you has the width of Home.** On a computer a question and a picture stood in a narrow half, with an empty one beside them. Now they have the whole width, and who is at work and what is new stand beside each other under them.
- **What Agenity says in between is seen over a sheet too.** "Saved" or "You have to sign in again" stood behind it until now.
- **Where things are now.** What was the page of a project is Home, with its answers under Progress, Quality, and Speed and cost. The questions to you, what there is to look at and what an agent cannot go on without are in the Inbox. The Team room is one tap from Chat and from Team. The terminals side by side, and every view that you arranged yourself, are under Team, "Terminals". The settings are gone as a page: Git accounts and tools are under Connectors; where agents run, checks, clusters, all agents, skills and the rules of your projects under Places; people and roles under People; the log and what is stored under Records. Subscriptions, notifications, the look, the voice, your devices and "Sign out" are behind your picture. "Projects with others" is behind "More projects". Addresses that you have kept lead to the new places. "Only the signs" is gone. Team begins with who works at this moment; all agents are one tab further, under "Agents", each one row with what it does now: a tap leads to its terminal, and "Continue with ..." is in its menu, and in sight where an agent stands still.
- **A finished project is called finished.** When all that was planned is proven, nobody works and nothing waits for you, Home says so by name, and speaks of the others after it. Where nothing is new it says that in one line, and who is at work has the place.
- **Team says what each agent is for, and on which ticket it is.** "Frontend Developer", not only the name of a model, and the ticket opens with one tap. It is the same as under State and on Home.
- **At each agent you see what the others asked of it, and what it has not read yet.** It stands under "About". A repository on Agenity's own Git server stands there by its name, without a link that nobody can open. The panes Mesh and Tasks said the same in numbers, and are gone. `GET /api/v1/tasks` now also gives who wrote to whom, the beginning of the text, whether it was answered and, for one agent, whether that has not read it yet, and takes `?to=<agent>`.
- **A page that stays open costs next to nothing.** With each thing that an agent did, every open page got the whole history of the project again. Now it gets what is new, about a thousandth of that in a long project, and all of it only when something from before has changed.
- **The size of the text holds for the whole page.** Until now only the terminals followed it. Now there is one for the page and one for the terminals.
- **An agent without a repository has a folder of its own.** Until now it worked in your home folder, on your own computer among all your files, and two such agents wrote into each other's work. Now each gets an empty folder that belongs to it. Name a folder when it is to work with files of yours. An agent that you have already keeps the folder it has. Its details name the folder, "Changes" shows what lies in it and saves it on your computer, and before you delete the agent you read where its files stay.
- **You read the name of a model, whichever it is.** The head of a chat said `kimi-plan/k3.1-pro`, and the list of the agents and the details said nothing for a model that is not one of Claude's. Now all three say "Kimi K3.1 Pro", and the phone app says it too.
- **One agent too many no longer ends all of them.** Where each agent has a container of its own, nothing changes. But where all of them run in one container with Agenity, they share its memory, and when that was used up all were ended in the middle of their work. Now Agenity looks before each start, also when a lead wants a helper, and counts what those that run still need, because an agent takes more and more while it works. You read that this installation is too small, by how much, and that a container for each agent ends that. The lead reads it too and gives the work to a helper that it has. You can "Start it anyway" only where that makes all of them slower and ends nobody: where the system may keep memory on the disk (swap).
- **You sign in to Claude once for all agents in your cluster.** Until now each new container on your own Kubernetes cluster asked you to sign in once more. Whoever runs the installation turns it on with `elsewhere.kubernetes.signIns.enabled`. Then the page asks you once for each account, with a button: "Sign in once more for ..., then its agents get containers of their own." No agent waits for that: until you have done it, the agents of the account work beside Agenity as before. The sign-in lies on a disk that only the agents of that account have, so they all run on one computer of the cluster; when that is full, the next one waits and says so. Where the cluster has a storage that several computers can use, `signIns.volume: shared` lets the agents there use the sign-in of Agenity instead. Claude Code reads and renews a sign-in by itself; Agenity never opens it. On a computer that is not yours, as on ioGrid, you sign in there as before.
- **You read it when that memory gets low.** A line at the top says so, and each lead hears it once, so that it starts nobody and ends helpers that have finished. Agenity itself ends no agent for it.
- **A lead decides and goes on. It does not wait for your yes any more.** This changes what your leads do from this version on, also in an installation that you have already. What you left open the lead decides as is usual for such a work, tells you, writes it as a line "Decided: ..." into the ticket, and goes on in the same turn. You change it at any time with a word. It asks only for what nobody but you can give: a right, a sign-in, a payment, a fact that only you know. Its plan for bigger work holds at once, and the page shows it to you until you have read it or written to the lead. **What this can cost:** models that are paid by use can be used without your yes. These limits hold all the same: the helpers at the same time that you set under All agents, `usd_per_day` of a source, and a sum or a number of helpers that you name to the lead. For a source without `usd_per_day` it is 20 dollars more than what was used when you wrote to the lead last. Only what goes beyond that waits for your yes, and the lead works on inside the limit meanwhile. A "no" or "smaller" counts at once: nobody new starts, and the lead stops the helpers that are too many. What they made is kept. A plan that waits for your yes when you update holds from then on inside the same limits, and you read that in the chat. A sum that you gave a lead before the update still holds. **If you want to be asked first as before,** tick "Ask me before bigger work" under More, All agents.
- **Agenity passes on only what you meant for the project.** Until now the lead got all that you had said since the last time, also a sentence to somebody in the room. Now it gets the sentences that belong to the matter, in your own words, and what is not clear stays out. Agenity looks up that you have really said them.
- **Agenity says where the code of a new project lies.** Nobody asked you, and nobody told you. Now you hear it in the first answer, for example "on Agenity's own Git server", and you can name another one. You can also name it at once: "a new project on GitHub", when that account is connected.
- **Agenity answers sooner when you ask about your projects.** It had to look them up first, and you waited for that. Now it already knows which projects there are, who works on them, what was reported last and which tickets are open and done. Only for older or longer reports does it still look, or when your Git server takes longer than a second.
- **The built-in Git server is Gitea 28.5.0, the same as in the workspace image.**
- **What waits for you lies in the database now.** The update takes it along by itself. Whoever goes back to an earlier version stops Agenity first and gives the file `for-you.json.in-the-database` in the state folder its old name `for-you.json`; then the open questions are there again.

### Repaired

- **Every agent gets its container, whatever its folder holds.** An agent that did not run had to make room in its folder first when more than 256 MB lay there that no server has, or finish a merge, and it could do neither. Now its work, its notes and everything small go along, and what is large stays in the old folder. You read once what stayed and where, and the agent knows it too.
- **An agent whose program does not start is not tried without end.** It is tried as often as Rules, Limits says, you read once why it does not run, and the next start of Agenity tries it again.
- **An agent keeps its container when its subscription or its money is used up.** An agent that got a container of its own, and whose account was at its limit at that moment, lost the container again, and it was tried once more every five minutes. Now it stays there, the page says what it waits for, and it goes on when that is over.
- **No agent is there twice after you have changed from podman to Docker, or back.** When another engine starts your agents than before, Agenity removes at its start what the one before has left. Until now such containers stayed until somebody removed them by hand. An engine that does not answer then is asked again at the next start, and Agenity does not wait for it.
- **Docker that hangs holds nothing up.** Agenity waits a minute for it at its start and then says that it does not answer, where it waited without an end before.
- **"Security" at a ticket is done when somebody has looked, and not a moment before.** While the box of a check opened, the Board said for some seconds that the change was safe, and only then that somebody looks.
- **A place of documents that you switch off is not asked any more, also when Agenity is just going through its folders.** Until now it went on through all that were left. You read that it is switched off, and once it is on again the next round goes through them, without a wait.
- **Two secrets that are written at the same moment are both kept** where Agenity keeps them in a file of its user.
- **What an agent uses for a ticket stands at that ticket, also when it has several.** When it went right on with its next ticket after the one before was proven, what it used for that one counted as planning, at no ticket. Now it stands at the next ticket from then on, in the numbers of the ticket and in all that add them up. What was counted before the update stays as it is.
- **"Try it" always ends, and says which host does not answer.** When the network where Agenity runs was closed for a service that you connected, the try stood still until the page said that Agenity does not answer. A host that says nothing is given up after ten seconds now, and the sentence names it. One that is there and only slow has its time as before, such as a model that is loaded with the first question.
- **An agent of a connector that you switched off gets no work any more.** An automation still called some of them. Now its run fails and says why, until you switch the connector on again.
- **What you have ticked stays while your first agent begins.** When you answered in the Inbox in the first seconds after the very first agent had started, the page could draw itself anew, and your ticks were gone.
- Reading a connector from a repository ends after 25 seconds, and says what you can do instead.
- **Links into a repository at Bitbucket lead to the file and the commit.** In the Library they were made as at another service.
- **A new repository at an account of an organization is made for that organization.** The button opened the page for a repository of your own.
- **You read in the chat what came of a call that needed your yes.** The agent answers you under your own message as soon as the tool has answered, and also when you said no or when the call did not end. That holds after a restart of Agenity, too.
- **An agent hears what it is told while it moves.** What comes in the moment in which it goes into a container of its own, or on to another subscription, waits until it runs there. And it does not begin to move while a tool works on a call to which you have said yes.
- **A question before a tool is used shows also what no screen draws.** Signs that only choose how the one before them looks are written out as their numbers, so you read all that goes out.
- **On a phone the tab that is chosen is in sight.** When the page became narrower after it was open, as when you turn the phone, the chosen tab could lie beyond the edge. Now it does not, on every page with tabs.
- **The keys in a list say what they are for, also those of a voice or an agent of others.** They had no name there.
- **A file of an agent stays open while you read it.** Under Results, and beside the terminals, it closed again by itself after a few seconds, and a long list went back to its beginning.
- **The last message of the Team room stays in sight.** It could slip below the edge when the line that says who waits for whom came above the messages. Whoever reads further up stays there.
- **A push that fails at the test of its own ticket stands in the records, too.** Until now such a round was missing there, and in all numbers about the checks.
- **What you take away while the disk is full stays away.** Agenity writes it down by itself as soon as there is room again. Until now it was back after the next start.
- **With a project chosen, you see the agents of that project only.** That holds for their tiles and their terminals, for what they just did, and for the numbers at the tabs.
- **No red line about an update that failed in the terminals of your agents.** Claude Code and Copilot CLI looked for a newer version of themselves in a container that says which one it is. Now they leave it, as the agents on the computer of Agenity did already.
- **Whether a ticket works is asked in your Inbox, also while you talk with the agent.** What you have to go and look at, and a change of what is checked, no longer stands between the messages of a chat.
- **What an account used counts for its ticket when your installation brings that account.** Its tokens are on the Board and in the charts like those of any other.
- **What an agent uses in a container of its own counts for its ticket.** Its tokens are on the Board and in the charts like those of an agent beside Agenity. Those of helpers that Claude Code starts inside of itself are not among them there.
- **A change that clashes with the newest state says so.** Whoever wants to take it in hears that both have changed the same lines, and how it is solved on the same branch, in place of a refusal that left three reasons open.
- **New work keeps the program, the model and the account that you chose**, also when your list of projects arrives after your choice.
- **The number at the icon of the phone app goes down when you have answered.** When you answered in a notification at just the moment in which the phone went back to waiting for news, the number stayed until the next piece of news came.
- **What you change on the main branch yourself is never held against an agent.** When a round of checks turned green in the very moment in which Agenity looked at the branches, it could forget which state was the last good one, and the next agent that pushed was asked about a test that you had taken away.
- **`git` works in the box of a check on every computer.** Where a computer has settings of git for all its people (`/etc/gitconfig`), git in a box ended with an error, because a box may not read them. It leaves them alone now.
- **An agent on OpenCode remembers what you said, also after an update.** Until now each new version of Agenity and each new container made it forget the whole talk: it went on with its last orders and knew nothing of before. Now it goes on in the same conversation, as agents on Claude Code do: after an update, after a restart, when its container ran out of memory, and when it moves into a container of its own and back. On your own computer nothing moves: OpenCode has your conversations where it had them. Agenity keeps a copy of the talk with its agents only, and never a sign-in. With this update an agent in a container forgets once more, because the version before has kept nothing.
- **A natural voice no longer crackles about a second after it begins.** When your computer or the browser of your phone was busy for a moment just then, the first part of the sound began too late and ran into the second one. Now the page notices that before you hear it, and places the part anew.
- **When the line to Agenity breaks, you read it once.** While a page was still loading, its place could say so too, beside the bar that says it for the whole page.
- **A lead finds the branch that its helper has pushed.** The first copy of a repository knew the main branch alone, so a lead that wanted to put the work together was told that there is no such branch. A new copy knows all of them, and one that you have learns it at the next start of an agent. It still begins with the newest state alone, so it is not slower.
- **The commands of a project take the version of Node or Python that it names** in `.nvmrc`, `.node-version` or `.python-version`. They had 24 and 3.13 for everybody.
- **What you keep for yourself stays after an update, also in a container.** Its key lay in the home of the container, which is new with each update, so nothing opened any more. Now the key lies with what Agenity keeps. Where an older one is lost, "Mine" says since when, and you can note and keep again.
- **Small things that were in the way.** No line above the page asks you any more to sign in to Claude once more: the settings say what that is good for, and only when an agent waits for it, it stands under "For you". The project that you have chosen stands first in Team. What waited for you in a project ends when you delete the project. Home no longer says that nothing waits for you while an agent has lost its sign-in. What waits in your other projects is one line above the page, and leads there. On the first day of a project Home says in one short sentence why there is no date yet, and "Who does what" says it in words. The page of Security names each thing that is not safe with its file and line, the worst first. You no longer read that an agent does not run while it works in its old place again. What a lead leaves in a folder while a helper is still at work there is looked at when the helper is done. And when a download fails, you read from where and why, and no longer an address over many lines.
- **An update of Agenity no longer spoils the move of an agent into a container of its own.** When Agenity was updated while such a container was starting, the agent came back to where it was, or its program ended because its conversation had not arrived. Now the container asks the new Agenity for what is missing, and the agent runs there with all that it knew. And you read that somebody has to sign in to Claude only when Claude Code itself has said that nobody is.
- **A ticket is not proven in silence while its work lies beside the main branch.** An agent can say that it works only when the main branch has the change, whether by a pull request or without one. Agenity tells the lead once to take it in. When you are asked, one sentence says that the change is not in yet, and what happens when you say "It works": the ticket counts, and the lead is told to take the change in.
- **A red check names what is really wrong, also in tests of Node.** Until now it could name a test that had passed, when its name spoke of an error. Now you and the agent read which test failed and why, for `node --test` and TAP too, and for a program that ends before its first test.
- **What an agent pushes in its first seconds is checked.** Agenity looks at a project for the first time after up to 20 seconds. What lay on a branch by then got no check, and nobody said so.
- **What you write while an agent comes back is done once.** Agenity had been started again, and you wrote to an agent in the moment in which it was told to go on with its work. Then it could get your message twice, and do twice what you had asked. Now it gets it once.
- **A message that waits is not lost when a program ends.** You had written to an agent, and your message waited, for example because a question was open in its terminal. When Agenity was started again just then, an agent in a Pod or on another computer never heard of it. And when the program of an agent ended that had nothing else to do, the next one was not told that something lay there. Now it comes by itself, and once.
- **An agent on Claude Code answers you while it works on.** It answered you and went on with its work, or somebody else wrote to it, and the answer stood only in its terminal: you got the last sentence of its work, often minutes later. Now each answer is in the chat within seconds after it was said, once, and it belongs to who asked. The small sentences between two steps, such as "Let me look at the file", stay with the work. An agent in a container of its own answers in the same way; until now nothing that it only said in its terminal reached you. An agent that already runs there does so from its next start on.
- **What a helper of Claude Code finds comes to you.** The agent answered, its helper worked on, and what it found afterwards was told to nobody. And "Start anew" loses no message to an agent on Claude Code either.
- **You get your answer, also when somebody else writes to the same agent.** An agent answered you, somebody wrote to it meanwhile, and your answer stood only in its terminal. Now each answer comes into the chat as soon as it is finished, once, and it belongs to whoever asked. When an agent answers two of you with one message, that begins with both names.
- **An agent on OpenCode answers you after it got a new container.** When OpenCode could not go on with its conversation, the new one never began: the page said for minutes that the agent works, and no message reached it. Now a new one begins within seconds, with what you have written, and only when the old one does not come along (above). And when OpenCode can begin no conversation at all, you read why, and the agent goes on in its terminal, with every message that it has not answered.
- **An agent answers you while its helpers work.** What it said to you then came only when the last helper was done, and sometimes never. Now it is there at once, and what the helpers have found comes after it.
- **"Start anew" loses nobody's message.** What the agent had not read goes to its new conversation. Who had written something that it had read and not answered reads that, and can send it again. The same is said when a message ends the program of an agent again and again.
- **Two people can type into the terminal of an agent on OpenCode at the same time.** Each has a line of their own there. Until now both wrote one message, and an answer that was meant for the agent alone could reach everybody.
- **Several lines that you paste into the terminal of an agent on OpenCode are one message.** Each line was one of its own, and they came in any order.
- **A very long answer begins at its beginning.** The chat had its end. Now it has the first 64 KB, and says where the rest stands. An answer that you stop is there as far as it came.
- **An agent goes on when Agenity was ended in the moment in which its work began.** It could stand still then, and looked as if it worked.
- **Agenity does not pass on a guess for a time.** While an agent works, a first answer says only what has been measured. "In ten minutes" got through all the same when a ticket had been done at ten o'clock, or had the number 10.
- **Agents do not answer each other for ever.** An answer wakes the one who gets it, who answers it, and some models never end that: a lead and Agenity itself used up the money of a day in twelve minutes. Now an answer of Agenity says that nobody waits for another one, and after four messages of an agent to it within a few minutes, or thirty between two agents, the next one is not sent. The agent hears why and goes on with its work.
- **A lead whose helper cannot have a name hears another one.** The names of agents hold for all projects. When one was taken elsewhere, the lead read only that the agent "works on another project", and began to ask around. Now it hears that the name is taken, with one that is free.
- **What you asked for counts from the first minute.** Each new project has one ticket that Agenity itself has put there, and it counts apart. A lead could write your wish into that one, and then Home said "Nothing is planned yet". That ticket stays what it is now, and your wish gets one of its own.
- **You see when your team rests, why, and until when.** When the daily limit of your models or a subscription was used up, Home still said "The team goes on", and the conversation showed "Working on it" for as long as you looked. Now Home, Team and the conversation say the same in one sentence: who rests, why, until when by your own clock, and that it goes on by itself then. Beside it stands the one thing that you can do now, such as going on with another model or giving more money. What you have just written is shown as kept and waiting. When the time has come, the agent reads it and goes on without a word from you, also when Agenity was restarted meanwhile, and all of this is gone from the page.
- **A finished ticket no longer waits for its proof without anybody knowing.** Your lead finished a ticket and forgot to ask whether it works. Home said "1 waits for its proof" and beside it "Nothing waits for you", and it stayed like that. Now Agenity asks in the place of the lead, after its next step or after ten quiet minutes: first another agent that did not build it, then a helper, and you only if you want to be asked. The question says which ticket it is, what to open and when it is proven, with "It works" and "It does not work". Several tickets of a project are one card with a line for each, and call you once. Nobody asks you twice about the same ticket. While an agent looks, Home says which one.
- **A tap on "It works" takes well under a second, however many tickets your project has.** Agenity read all tickets again that somebody had changed in the last hour before it wrote down your word, so on a busy day you waited ten seconds and more, and an agent that had looked at a ticket was refused in the end. Now it asks your Git server only about the ticket that you tapped, and what somebody did to that one a second ago, in the browser or with another program, still counts. The same holds when you move a card, say how big a ticket is or that something does not work, answer whether a ticket works, or when an agent asks for a proof or gives one. The other tickets are read right after it, without anybody waiting. And with Gitea and Forgejo Agenity no longer asks again and again for the history of tickets in which nothing has happened.
- **When podman cannot start a box, you read why.** On a busy computer the page now and then said only "the box did not start" where podman had given the reason.
- **Agenity says the same number as Home.** Asked how far a project is, it counted the ticket that it had put there itself, and Home did not. Both read the same count now.
- **What you are asked about is at the Git server.** An agent that asked you "does it work?" was not reminded to send its work before you had answered. So you were asked about something that the Library, the Board and the other agents could not find yet. Now it sends that first.
- **A full disk is one sentence with what you can do.** You read "sqlite ledger Append: disk I/O error (778)" or "The log says why". Now it is "The disk of this Agenity takes nothing more, so this was not kept. Make room on it, then try again.", and where the reason is another one you read what did not work and when to try again.
- **A project that Agenity reads for the first time is not called empty at once.** The tickets come before what happened to them, and a page that asked in between was told that nothing had ever happened there. Now it waits for the rest, for five seconds at most.
- **After an update your code and your tickets come back on a small computer too.** Agenity's own Git server first brings what it keeps into the shape of its new version, and that can take minutes. Agenity leaves it the time now, and meanwhile you read that it is still starting.
- **What you write right after a restart is done once.** The note that tells an agent to go on named your new message as its last order as well, so the agent could do it twice. It now names only what the restart had cut off.
- **"This message does not stand here any more" stays until you have read it.** When you went from the Library to a message that was gone, the conversation said so, and the next news took the sentence away, now and then before it was seen.
- **With the keyboard alone you get out of a terminal again.** Every key went to the program in it, so whoever works without a mouse could not go on to the rest of the page. Now Ctrl+M leads out and Enter leads back in, and a line below the terminal says so as long as you are in it, also to a screen reader. It is the same wherever a terminal stands: alone, side by side, beside a conversation, and in the window in which you sign in to Claude. Tab, Escape and all other keys still belong to the program in the terminal, and no program misses Ctrl+M: to all of them it is the same as Enter.
- **You can read every terminal under "Side by side", on every screen.** On a small laptop they stood there one letter wide. Now a terminal gets at least 60 letters, or the whole width of a phone. Those that have no room beside each other stand one above the other, and what has no room there either is one tap away: the names of all stand above the place that they share, also of the agents that have no pane. The arrangement that you made stays as it is, and on a larger screen you see it again. A line between two panes that you move stops before a terminal gets too narrow.
- **With Ctrl+Alt and an arrow the keyboard goes along to the next pane.** Until now only the mark went there. In a terminal these keys belong to its program, so press Ctrl+M first.
- **A plan that waits for your yes stands under "For you".** When you want to be asked before bigger work, or a lead wants more than you have set, nothing began, and Home said "Nothing waits for you": only a grey line at the top knew. Now it is a question like every other one, on Home, in the conversation and on the phone, with a yes and a no to tap, and it counts in the number. Your yes holds at once. "Read the plan" shows all of it.
- **"3 of 3 points proven" is what you have asked for, and nothing else.** A new project begins with a ticket that Agenity itself puts there, so that each change is tried out before it counts. Its two points were counted with yours: your first wish was done, and you read "2 of 4". Now a new project says "Nothing is planned yet" until you have asked for something, that ticket is called "Agenity's own" on the Board, and a sentence beside your numbers says how it stands. In a project that you have already, those two points leave on the day of the update, and the days before stay as they were.
- On the Board all five columns stand side by side from a tablet on, also with the conversation beside them. "Waits for proof" was cut at the edge of a laptop, and "Proven" was out of sight. On a phone the Board opens at the column in which something waits for you.
- The first ticket of a new project says what you have of it, and why it comes before what you asked for: "Each change is tried out by itself before it counts". It was called "The line stands", and it did not say when it is proven, so it lay under Wishes.
- A question that you have answered on the Board, on Home, on the phone or in the sheet of its ticket says so in the chat too, under the question itself.
- State and the sheet of a ticket name the agent that works on it. When your lead put a ticket into work and gave it away in the same breath, they named the lead, and Home named the right one. Tickets that are in work now are put right when Agenity starts. The tokens that a lead uses to give work away count as planning, and no more as building of that ticket.
- **An agent on OpenCode or Codex hears every message, also while it starts.** When two messages came during its start, it got the first and never another one until it was started again, although the page said that they were delivered.
- **A card stays where you put it.** When your Git server gave no answer right after you had moved a card, it jumped back to where it was, although it was moved. Now it stays, and the board says that it is of before.
- **Whoever asked you hears what you said.** When you said on the board that a ticket works, now and then the lead that had asked you never heard it, and its work stood still. And when somebody closes a ticket at your Git server, the agent that waits for your word about it hears that none comes any more.
- **The phone app no longer sends you to a setting that has nothing to do with it.** When your iPhone could not turn speech into text for a moment, the app said "Switch on dictation in its settings" and gave up. Now it tries again by itself and says so only when it lasts. When something really is missing, it says what: the microphone is not allowed, dictation is off, the language is not there, or the phone has no network. Each comes with the way out, and when you come back from the settings, the conversation goes on.
- **No button leads to an address that only Agenity reaches.** With Agenity's own Git server the Library offered "Open at 127.0.0.1", which nobody can open from their own computer. The button is gone there, and a ticket that the Library found opens in the page.
- **Agents without a project are not in a project called "default".** They stand under "Without a project", after your projects, and Home does not count them as one of these.
- **You read when an agent on OpenCode has finished.** It often said "I'll start right away", did the work and wrote "Done" only in its own terminal, so in the chat you waited for nothing. Now the end of its work comes into the chat by itself, within a second, also when a helper did a part of it. You read it once, and what the agents only say to each other stays among them. When its model gives an error, when somebody stops it, or when Agenity starts again in the middle of its work, there is no such message.
- **Asked how a project goes, Agenity says what is finished.** It went by the last message of the lead, and said "just started" when the ticket was closed long ago. Now it also goes by the tickets: how many are open, in work and done, and which one was finished last.
- **A program is refused on Kubernetes when it needs a graphics card, or must be hidden from whoever runs the cluster.** It was started without the one and without the other, and nobody was told. Now you read what is missing.
- **Agenity stays quick while its agents build.** Where all run in one container they shared the processor with Agenity, each program as much as it. Now they come after it, and after the voice. With eight busy programs on one core its own work took about 9 times as long as alone, and now takes less than twice as long. And the check by which a cluster decides whether Agenity still lives no longer waits for anybody.
- **You read it when an agent in a container of its own cannot reach Agenity.** Its card said "Its container runs and calls home" for a quarter of an hour, without a reason. Now a container that finds nobody ends after a minute and a half and says why: nobody listens there, the name is not known, or a rule of the network is in the way. After two minutes at the latest the card says it, and whoever waits for the agent hears it once. When its container has ended you read the reason in its chat and in your messages, where only "exited (code -1)" stood. Where Agenity listens only to its own computer, the cluster is not offered as a place at all, and you read what to set.
- **Agenity itself answers what you asked right before an update.** Your question stood in the chat, and nobody answered it until you wrote again. Now it is answered after the start when it is at most an hour old. What Agenity had already given to a lead it does not give a second time: you read that, and say what is still open.
- **An agent goes on when its container ends.** In your own cluster an agent whose container was ended, because its memory was used up or its computer went away, stood still until somebody saw it, and your message had no answer. Now it gets a new container by itself, hears once what happened and what it had to do, and goes on from what it had pushed. You and its lead read the true reason, such as "Its last step needed more memory than its container has (4 GB)", and the agent reads that it must not run the same step again as it was. When it ends three times within an hour, it stands still, and you read that once.
- **An agent goes on when a computer of your cluster dies.** The cluster keeps the container on such a computer as "ending" until the computer answers again, which can be never, and Agenity waited just as long. Now a container that is still there 15 seconds after the time that it had to end counts as gone: the agent gets a new one on another computer, goes on from what it had pushed, and you read that its computer went away. That is about two and a half minutes after the computer fell silent, where a cluster by itself waits about six before it gives one up. A computer that answers again sooner has lost nothing. The agents on a Claude account whose sign-in lies on a disk of that computer wait until it is back, or until whoever runs the cluster takes it out, and their card says so. Before, it said that the computer was full.
- **What an agent in a container of its own has made stays.** When you stopped and started such an agent, or restarted it, its container ended, and with it all that was in no commit; its conversation ended too. One without a repository lost everything, also when another subscription or model went on with its work. Now its files are there afterwards as they were: also what is in no commit, also a small file that git leaves out, such as a `.env`, and what was deleted stays deleted. The same agent goes on with its conversation. With "Start fresh", and after a hand-over, a new conversation begins with the same files. What programs make again, such as `node_modules`, does not come along, and the agent reads what is missing. Nothing that is in no commit goes to your Git server. When its work cannot be saved, because your Git server does not answer or because it is more than 256 MB, nothing ends: you read why, and you say whether it may be lost. A conversation of more than 64 MB cannot come along: you read that before, and then a new one begins with the same files. Before you delete such an agent you read what of it lies nowhere else.
- **After an update no agent in a container of its own is lost, however many there are.** Agenity comes back to its agents one after the other. The container of one of the last ones heard meanwhile that nobody expects it, and after the third time it ended itself, with all that it had not pushed. Now it waits until it is its turn. It also waits, and nobody stops it, when Agenity cannot read what was saved of your agents, or of one of them: the next start that can read it goes on with each. And a container that is really not wanted any more, because its agent has a new one, ends within seconds and not after up to two minutes.
- **An agent whose container ends all night stops costing you.** After six times within twelve hours, however far apart, it stands still. You and its lead read that once, with what you can do, and "Start" lets it go on as a message from you does. And one that has just got its new container hears what it had to do also when Agenity is updated in that moment.
- **Nothing is ordered or begun twice because Agenity was started again.** A lead got the same words of yours a second time when something else still waited for it. And a new project that had a repository but no lead yet got a second repository beside the first.
- Right after a start Agenity could look for your accounts a moment before the store with your keys was open. It waits for it now.
- **You can start an agent again that ran on another computer.** Your click failed when nobody was signed in to Claude in the installation itself, and else the agent got an account that its computer does not know.
- **Your agents on Claude Code go on by themselves after an update.** Claude Code asks two new things at its start: how long a conversation may get before it is summed up, and whether to go on with a newer model. Agenity knew neither, and the agent waited. Now it closes the first, which leaves your settings as they are, and keeps the model that you have chosen for the agent.
- **An agent hears once that it goes on.** When you had chosen another model for it and Agenity was started again before the change, and the change could not be, the agent was told twice to go on, and each time cost a turn.
- **What Agenity has answered stays in its chat.** Without a subscription its answers were gone after a restart or an update, and only your questions were left.
- **A project is still there when its agents are stopped.** Its tickets, its costs and who did what were gone from "Project", and the Board said that there is none, until an agent ran again.
- **Agenity itself is there from the beginning when the installation brings a model for it.** Until now it came only when the setup was finished. When a Git account was missing, the chat stayed empty, though a model was ready to answer.
- **Your message does not wait for a subscription that Claude has refused.** When Claude did not let Agenity use one of your subscriptions, Agenity tried it again after half an hour and after each update, with your next message. Now it stays on the one that answers until you sign in again, and More, Accounts tells you which one is refused.
- **What an agent without a repository makes is still there after an update.** Where Agenity runs in a container, such an agent worked in a folder that ended with the container. So all its files were gone after each update, and the chat said "The work goes on where it was." Now its folder is kept with everything else that Agenity keeps, and it finds it again after a restart, an update and "Continue with ...". Files that were lost before do not come back. At the first start of this version you read in the chat which agents have a new folder, and each of them knows that its earlier files are not there any more, so it does not search for them.
- **A large project gets its map of the code too, and keeps it.** Agents ask this map what calls what, in place of reading many files. A project with thousands of files never got one: after 90 seconds with
  every processor Agenity gave up, and began anew at each change. Now the map of 8,000 files is there some minutes after the first start, made beside your agents with little of the computer. After a change only what changed is read
  again, in seconds. Packages of others, generated files and what git ignores no longer stand in it. When it cannot be made you read once why, under "Events", and Agenity tries less and less often.

## [0.36.0] — 2026-12-30

**What to do:** nothing for the program. With containers, build the image of the agents again with `make agent-image`.

### Added

- **You see how the work looks.** Under "Changes" a web page, a picture and Markdown have a preview now, with the code one click beside it. Until now you could only read the code or download the file. An agent wrote that page, so nothing in it runs here and it loads nothing from the internet: buttons and links do nothing.
- **You see Agenity itself among your agents, and choose its model.** It stands first under "Agents", with what it runs on and how much of that subscription is used. A click shows its terminal, and what you type there reaches it as your message. "Change the model" offers the models of your Claude subscription and those that cost per use, with about what an answer costs. Your choice counts from your next message on, and the conversation goes on.

### Changed

- **The message box is the only place for a conversation aloud.** The blue bar at the bottom is gone. The sound wave begins and ends the live conversation, the microphone beside it turns off and on, and while Agenity speaks the button that sends is a stop button, as is Escape. The empty box says what happens: "Listening", "Agenity is thinking", "Agenity speaks". In the other views the two buttons stand alone at the lower right.


- **You read what you say while you say it.** Your words appear in the chat as you speak, in a paler bubble that becomes your message when you have finished. If a sentence could not be sent, its bubble says why, and you can send it again there.
- **On your phone, Agenity speaks with its natural voice.** The app knew only the voice of the phone. Now it uses by itself the voice that you have chosen for Agenity, and asks for each sentence while you hear the one before. When a sentence does not come at a second try either, the phone reads this answer with its own voice and says so, and the next answer begins with the natural voice again. The settings of the app say who speaks and offer the voices, and the menu at the bottom stays where it is.
- **On your iPhone, Agenity itself understands what you say.** Your words stand in the chat while you speak, as the iPhone finds them. When you have finished, what Agenity has understood goes out in their place. When it does not answer, the words of the iPhone go out, and the app says so. Under Settings you see who listens. An Android phone still listens by itself.
- **You speak on one device at a time.** When you begin a conversation aloud on your phone, the one on your computer ends by itself, and the other way round. Before, both read each answer, and each took the voice of the other one for yours.
- **You hear the first word of an answer about a second sooner.** The page waited until a whole piece of the sound had arrived. Now it plays a natural voice while the service still makes the rest, as long as you hear it at its own speed.

### Repaired

- **A lead whose program ends at once is no dead end.** The chat only said "It did not get this message.", Project said that there is no project, and Restart, Start fresh, Stop and Delete were grey. Now the chat says what happened, in the words of the program where it had any, and offers "Start it again". What you wrote goes out by itself then, once. And while a helper works and the lead waits, the chat with the lead says so.
- **A link in a message opens what it means.** A lead gave you addresses at the built-in Git server that no person can open. Now a link to a file opens it under "Changes" and a link to a ticket shows it on the Board. Leads and helpers also read that they shall give you no such address.
- **A file that lies with a helper is found.** "Changes" says who else of the project works in a copy of their own, and leads there with one click.
- **A finished ticket stands under Done on the Board.** It vanished there as soon as it was closed, while "Project" counted it. Now both count the same: done is what is closed. A ticket that you put under Done is closed at your Git server, and one that you take from there is open again. One that an agent only calls done stands under In review until somebody has closed it. The Board carries the name of the project, not an address.
- **"Agents at work" counts who works.** It counted everybody in the project. Now it says "1 of 3".
- **"Project" and "Changes" speak plain words.** You read of saved versions that are sent, not of commits and repositories. The names of the method (RACI, burn-down, velocity) stay beside the plain words.
- **On a phone, Agenity opens on Chat when the view you had open last has nothing to show,** such as a terminal after all agents have stopped.
- **You hear the answer soon also when your room is not quiet.** People in the background, a street or a television kept your sentence open: Agenity listened on, sometimes for a quarter of a minute, and read its answer only then. Now it goes by how loud you speak yourself.


- **What you say is sent also when it is never quiet around you.** Agenity waited for two seconds of silence, and in a loud room there are none, so your message did not go out. Now it also goes out when about two seconds have brought no new word. If you go on speaking after that, it is your next message. What a television or other people say in the background is left out, as long as they are clearly quieter than you.
- **Agenity does not take its own voice for yours.** Where the loudspeaker is loud and your microphone hears it, Agenity interrupted itself and sent its own words as your message. Now it knows how loud it speaks and how much of that comes back. When it is not sure, it is silent for about half a second and listens: if you speak on, it stops, and no word of yours is lost.
- **You can interrupt Agenity with single short words.** Whoever said "Stop. Stop." with a pause between the words was often not heard while Agenity spoke. Now such words add up. With a loud speaker beside the microphone one can still be missed: then say it again, or say a little more.
- **Agenity does not send its own words as your message.** If you turned the loudspeaker up while it spoke, it could take itself for you, and answered itself. Now it compares what it hears with what it has just played. It may still fall silent for a few seconds when you turn the sound up a lot; then it goes on with the same sentence.
- **Mute costs no word.** What you had said just before you turned the microphone off was lost. Now it is sent. If you were in the middle of a sentence, you read it and decide whether it goes out.
- **The log says what became of each spoken sentence:** how many words were understood, that nobody answered, or that the page hung up, and when each answer was heard. No word of it stands there.
- **The chat with Agenity stays in reach when your only Git account is gone.** A click on "Agents", "Terminal" or "Changes" then showed the setup in place of the whole page, without the views, also after a reload. Now the views stay, and "Chat" leads back.
- **An agent on Claude Code waits for its tools before it hears your message.** When many programs started at once, as after a start of the computer, your first message could reach a lead before the tools with which it reads the message and answers you. When they took more than about ten seconds, no answer came. Now it waits up to 20 seconds for them, as Agenity itself does since 0.35.2.
- **The phone app lets you think in the middle of a sentence.** In a conversation aloud it sometimes sent what you had said after little more than a second, half a sentence for example, and at other times your finished sentence waited longer. Now it goes out after two seconds of silence, as on the page. Where it is never quiet around you, it goes out when three seconds have brought no new word.
- **An iPhone takes a newer package of the app over an older one of the same version.** Each package has a number of its own now, the time of its build. Until now two packages of one version had the same number, and the iPhone saw nothing new.
- **An answer that you read in an open chat of the phone app is no longer counted as new.** When the answer reached the phone before the list of chats did, the app did not tell Agenity that you had seen it, and at its next start the chat had a "1" again.
- **Agenity itself knows what time it is.** Asked for the time, it said that it has no clock. Now it gets the time of each message with it, on the clock of your computer or phone, and can also say how long ago something was. You see and hear nothing of that unless you ask.
- **A project or an agent that is called Eternity keeps its name when you speak.** Agenity took that word for its own name, which the model that listens often writes that way.
- **What you say aloud is sent, or you read why not.** When you pressed Stop, what you had said last was lost without a word: within two seconds after your last word, or when it could not be written down or sent. Now all that you said before Stop goes out. When it cannot, a line above the message box tells you why, and you can send it again there. Two sentences keep their order when you turn your microphone off and on between them, and the first words of a lead who has just begun are read to you.

## [0.35.2] — 2026-12-30

**What to do:** nothing for the program.

### Repaired

- **Agenity itself says why it does not answer.** When Claude refused the subscription, because it had ended, was not paid or was full, or when a sign-in had ended, the chat showed three dots for minutes and then only asked you to say it again. Now Agenity goes on by itself with another subscription that you have connected, and answers there what you had said. When there is none, a model that is paid by use answers, if you have connected one that is marked for it (`speaks: true` in the register), and you read once why. Without that you read the reason within seconds, in the words of Claude and with what to do. Agents of a project whose subscription is refused say so too.
- **You hear the answer also when the natural voice does not answer.** The page waited in silence until the voice gave up, and said all the time that Agenity speaks. Now it hangs up after about five seconds, your browser reads the answer out, and the page tells you so. After a minute it tries the natural voice again. A voice on your own processors gets more time for a long sentence, as it needs that.
- **The page says "speaks" only while you hear something.** Before that it says that the answer is there and that you will hear it in a moment. It says that you can interrupt only where it hears you.
- **Who speaks before the answer is heard loses nothing.** What you say goes out as a message, and the answer is read when you have finished.
- **An answer that comes in the moment in which you begin a live conversation is read.** The page took it for an old one.
- **A microphone that you turn off while something is read is off.** It stayed open until the end, in case you interrupted.
- When only the voice that reads out does not answer, the one that listens goes on.
- **Agenity itself hears each message once, and each gets its own answer below it.** What you wrote while Agenity itself was starting could reach it twice. Then the first answer stood in the chat twice, and the one to your last message was missing.
- **Agenity itself has its tools before it hears your first question.** Right after its start, or after it had begun anew on another subscription, a question could reach its model before the tools with which it looks at your projects. Then it answered without looking. It waits for them now, 20 seconds at most.
- **Agenity itself comes back when its program ends by itself**, and answers what you had said last. Until now it stayed away until the next start of Agenity, and the chat showed three dots.
- **Agenity itself does nothing twice.** When its model broke off after it had given your words to a lead or begun a project, it heard the same message once more and could do all of that again. Now it does not, and you read what was done and that the answer did not come.
- **What a lead answers you is not lost when Agenity itself gets stuck.** Agenity gave up after a while and said nothing. Now you read that the answer stands in the chat with that lead.
- **Names that you say are written as they are.** The best models that listen take no names with the sound, and wrote "Igenity", or "talent mesh" for a project TalentMesh. Agenity puts that right where it can be nothing else.
- **Silence is no message any more.** The model that listens writes down a sound without words as "[BLANK_AUDIO]", and the page sent that to Agenity as if you had said it.
- **Your names are written down as you know them.** The service that writes down what you say never heard of your projects and agents, so it wrote other words for them. Agenity now gives it their names with the sound, and what you said just before when you go on after a pause. They go to the listening service that you have chosen, to nobody else, and only when its model hears by them. A voice that runs beside Agenity gets none.
- **A quiet voice is not taken for silence any more.** The page took everything below a fixed loudness for nothing. Who spoke quietly was cut in the middle of a sentence, and up to a quarter of what they said was thrown away. Now the page measures the room, also with a fan or a keyboard in it, and hears who is louder than that, to the last word.
- **A sentence that you have finished is sent, whatever happens to your microphone afterwards.** It was lost when you turned the microphone off, ended the conversation or changed the voice while the page wrote it down, or when an answer came at that moment. What you are still saying when you turn it off is not sent, and the page says so. When the voice that listens fails while an answer is read, your browser waits until the end, so it does not take what Agenity says for your words. When Agenity connects you with a lead, it lets you finish your sentence, and what the lead writes meanwhile is read out.
- **You can think while you speak.** In a live conversation each pause of a second cut what you said, and Agenity got it as several messages, each written down from a scrap of two or three seconds, with wrong words. A thought with pauses of up to two seconds is one message now, and the words are found in all that you said. The text is prepared during the pause, so the answer comes about half a second later than before.
- A voice that its service sends too quietly is played as loud as any other.
- On a phone the empty message box could stand there as high as half the screen.
- The sound of your microphone reaches the listening service cleaner: high tones, as in s, f and t, no longer come through as other tones, and nothing is added where a microphone works with 44.1 kHz.
- With two or more subscriptions "New work" said "First connect your account" and waited for a choice. It takes the one with the most room now, and you can still change it.
- **In the phone app every try to connect ends on a page from which you can go on.** You can cancel it. The same link tapped again is tried again, and the page says so. An address where no Agenity answers is named, where the app only asked about the internet. When the phone did not let the app read what you copied, it says that and what you can do, and not that nothing was copied.

### Added

- **Mute.** In a conversation aloud you can turn your microphone off and on, beside the sound wave and in the line below. The answers are still read out.
- **Your browser can listen while the voice you chose goes on speaking.** When a voice writes down your words wrongly, choose "This browser" under Settings, Voice, "Listening". It counts at once, also in a conversation that is open. In Chrome and Edge on a computer you interrupt the voice by speaking, elsewhere with "Stop reading"; its own sound does not interrupt it, and nothing does while your microphone is off.
- **You see which agent answers you.** The chat with Agenity names its program, its model and the subscription, and Agenity itself stands above the others under "Agents", with its state.

## [0.35.1] — 2026-12-30

**What to do:** nothing for the program. Come from 0.33.0 or earlier and read what 0.34.0 and 0.35.0 bring.

### Repaired

- When the team of an agent on ChatGPT changed, its new briefing went into the folder `.codex` where Agenity was started, and not to the agent. Started in your home, Agenity wrote over your own `~/.codex/AGENTS.md`. The agent gets it now, and nothing of yours is touched. Only 0.34.0 and 0.35.0 had that.
- **Agenity itself answers again after "Hand over now".** That button also moved Agenity itself to the other subscription as if it were an agent of a project. After the next start the chat said "Agenity cannot answer now: the name "Agenity" is taken", and the sound wave was gone. Agenity begins anew on the other subscription now, and an installation that has the fault is well again after its first start with this version.
- **Agenity itself also runs in an installation that nobody led through the steps of the setup**, because an update or the settings brought all of it. So far it began there only with the first other agent, and was gone after a restart once the last one was deleted.

## [0.35.0] — 2026-12-30

It has images but no packages: the fault that 0.35.1 repairs stopped them. What it brings is in the packages of 0.35.1.

**What to do:** nothing for the program, unless you come from 0.33.0 and want to use ChatGPT: see 0.34.0. On an Android phone put the new app over the old one; it stays connected.

### Added

- **The phone app for Android tells you when an agent writes, also while it is closed.** It asks once whether it should. You can answer right in the note, and a question with Yes or No. No push service of Google or anybody else hears of it: the phone waits at the hub for a bell that says nothing, and then asks your Agenity itself ([ADR 0022](docs/adr/0022-a-closed-phone-waits-for-a-bell.md)). When the app is locked, a note says who has written and not what.
- **Phones come straight to an Agenity that has an address of its own**, such as a workspace on a platform. No hub and no relay is in between, and everything goes over HTTPS. Start it with `--direct-listen` and `--direct-address` ([ADR 0023](docs/adr/0023-phones-come-straight-to-an-agenity-with-an-address.md)). The proxy in front lets `/v2/rooms/`, `/phone` and `/join` through without a sign-in.
- **Hire the Agenity of somebody else, without a hub.** At the same address an invitation to a project leads straight to you. You send one link to one person. Their Agenity needs nothing: no address, no hub, no open port. Their agents see this one project, take the tickets that your lead has marked as free, and their work comes back as a pull request that your lead checks ([ADR 0024](docs/adr/0024-others-come-straight-to-a-project.md)). The page says beside an invitation what the other person can see and do. When nobody can reach your Agenity, it says so, and what to do.
- **Your own device can listen now.** Choose "This device" under "Settings", "Voice". What you say is turned into words in your browser, on the normal processor: no graphics card, no container, and the sound goes nowhere. The words stand there while you speak. It knows 25 languages. We tried it in Chromium only. Agenity fetches about 35 MB for your language, once ([ADR 0025](docs/adr/0025-an-ear-in-the-page.md)). Nothing changes for whoever does not choose it.
- **A limit for the day** for a source of models that costs per use: `usd_per_day` in its entry of the register, for all agents together.
- When a maker of models does not accept its key, you read it in the chat of the lead, with what to do.
- When you have asked a lead through Agenity, the phone rings once, for the short word of Agenity, and not for the answer of the lead too.

### Changed

- Who came into a project over a hub stays in it, also after your Agenity has got an address. New invitations name the address.
- **Every skill is measured now.** There were exercises for reviews, safety and finding a cause; now there are also some for tests, plans, writing down what is wanted, interfaces and trying a page as a user. Agenity measures by itself only what the agents on a new model work with, one skill after the other, for at most ten cents each.
- The lead sees for DeepSeek how well it did at analysis, architecture and planning.

### Repaired

- On Android the app could end by itself on its first page after it was connected.
- Two agents on OpenCode that started at the same moment in a new home: the second one ended. They start one after the other now.
- What a member of a project sends has limits everywhere now, and a ticket whose work was merged before is closed only when its lead says so.
- The page with the skills could show the last skill of a measurement as not measured, until it was opened again.

### Not yet

- The hub `signal.openova.io` lets in only whom its operator knows at present. At home, phones and other Agenities need a hub of your own.
- When the address of your Agenity changes, those who came straight have to be connected or invited again.
- Everybody in a project needs an account at its Git server, and that server has to be one that all of them can reach.
- An iPhone tells you nothing while the app is closed. Apple wakes an app only through its own service, and that needs the app in Apple's store.

## [0.34.0] — 2026-12-30

It has images but no packages: a test of it was wrong and stopped them. What it brings is in the packages of 0.35.1.

**What to do:** to use ChatGPT, build the image of the agents again with `make agent-image`, or without containers install Codex (`npm install -g @openai/codex`). Then press "ChatGPT" in the settings, under "Accounts". For everything else it can stay the one that you have.

### Added

- **Your ChatGPT subscription.** Connect it like Claude: a window opens with Codex, OpenAI's own program, and Agenity never sees or copies the sign-in. Then a lead or a helper can work on it, with GPT-6.3 Astra, GPT-6.2 Sol or GPT-6.1 Terra, and a lead on Claude can take a reviewer from another maker.
- **Its limits count in the rotation**, for five hours and for the week. When it is nearly used up, its agents hand their work over to a subscription of another maker, or pause until it is fresh again. No work goes by itself from one ChatGPT subscription to another one, because OpenAI does not allow to get around a limit ([ADR 0021](docs/adr/0021-codex-signs-in-to-chatgpt-itself.md)).
- When a sign-in has ended, the page says so within a minute after a message was not taken, with a button to sign in again. The agents then go on by themselves.

### Repaired

- In the first seconds after its first start, the page could not list the repositories of the Git server that comes with Agenity ("This address does not answer"). It waits for its start now.
- When the Claude subscription was nearly used up and one of another maker was not, Agenity itself began its conversation anew every few seconds.
- A message for an agent that is still starting was typed twice when the start took longer than half a minute.

### Not yet

- ChatGPT was tried with the real Codex and a made-up subscription, not with a real one.
- Agenity itself, the agent above your projects, still needs a Claude subscription. Codex agents run on this installation only, not on Kubernetes.

## [0.33.0] — 2026-12-30

**What to do:** nothing on the computer. To have Agenity on your phone, put the app on it (Android: `Agenity-android.apk` below; iPhone: build it, `mobile/app/README.md`; it is in no store yet), open Settings, then Phones, and scan the code.

### Added

- **Agenity on your phone:** one app for iPhone and Android, light and dark, with three parts.
  - **Chats:** Agenity itself first, then every agent. A question is answered with one tap on Yes or No. What you write without a connection goes out when it is back.
  - **Projects:** how far each one is and when it will be done at this pace, its tickets, who does what, what it cost, and the team room.
  - **The live conversation** over the whole screen: speak, interrupt, go over to a lead and back. The phone's own ear and voice do it, in every language that the phone knows.
- **A phone comes in with a code** that works once and for ten minutes. The line goes from the phone to your Agenity, encrypted from end to end; in the same network directly. It cannot reach your subscriptions, Git accounts, terminals or settings. Settings → Phones shows every phone, and "Remove" cuts it off at once ([ADR 0020](docs/adr/0020-a-phone-comes-in-through-a-room.md)).
- The app can ask for your face, your finger or the phone's code.
- **What you say to Agenity for a busy agent waits until its step is over** and arrives as one message, in your own words. "Stop" or a change of direction goes at once. After 15 minutes it goes in any case, and a restart loses nothing.
- A chat says whether its agent is at work or stopped, also for programs that use the API.

### Repaired

- After a start of Agenity, the agents that came back asked the Git server that comes with it before it was up, and worked on without the news. They ask again now.
- The list of the chats shows a message without the signs of Markdown.

### Not yet

- The app says nothing while it is closed: messages to a sleeping phone need a server with keys from Apple and Google.
- Phones find their Agenity over a hub with this version. The common one, `signal.openova.io`, does not run it yet; `--hub-url` names one of your own.

### Removed

- The two older phone apps, which needed a relay that nobody ran.

## [0.32.0] — 2026-12-30

**What to do:** nothing. Your views stand in the new bar in their new order; what you arranged yourself stays as it was. "Work" is called "Agents" now.

### Changed

- **A new look, the same on every screen.** The views stand on the left: Chat, Project, Team room and Board for every day, and below a line Agents, Terminal and Changes for a closer look.
  The bar can be made narrow, so that only the signs are left. Everything else is in one menu at the bottom. Light and dark have the same shapes, and one colour says what can be pressed.
- **On a phone** the four views of every day are at the bottom, where the thumb is, and the menu holds the rest. The settings are a list, and each section has the whole screen.
- **The Team room reads like a conversation:** each writer has a face, a name and a time, messages of one writer stand together, and there is one box to write in.
- **The Board** has quiet columns with plain names: Backlog, In progress, In review, Done, Parked.
- **The details of an agent** say its model, its program, where it runs, when it was last active and what it works on.
- **The settings have four groups.** "Accounts & Providers" is called "Accounts", "Runtime / Global" is "All agents", and "Canon" is "Project rules". The roles are a list now; open one to see and change its skills.
- Texts in a terminal are never too pale to read, whatever colour a program chooses.
- An address can name the view: `/app/#agents`, `/app/#team-room`. `#work` still works.

### Removed

- Three parts of the settings: "Grants", which nothing needed; "Review axes", which nothing filled any more; and "Prompts". To tell an agent something new, write to it in the Chat.

### Fixed

- The data of Agenity may lie in a folder with `#`, `?` or `%` in its name. Until now its database was then a file beside that folder, with the part of the name before the sign: for `C#` it was `C`. If you have one, stop Agenity and move that file to `chepherd.db` in the folder that you named.
- In browsers from before 2023 the page stayed empty as soon as a project had several agents.

## [0.31.0] — 2026-12-30

**What to do:** nothing. Agenity itself starts by itself when a Claude subscription is connected. `agenity run --itself=false`, or `AGENITY_ITSELF=false`, switches it off. In a browser that can listen, the sound wave stands beside the microphone.

### Added

- **Agenity itself, the agent above your projects.** It is the first conversation in the Chat, and it answers at once. It knows how far your projects are, passes your words on to the leads and tells you what
  they answer. Say "start a new project" and what it is about: it makes the repository on your Git account and starts a lead there. Say whom you want to speak with, and that chat opens.
- It knows its limits. What is possible, what it costs, how long it takes and which way is better is for the lead of the project: it asks there and does not guess. Your own words always go along.
- **A project can ask another one for something.** The agents of two projects still do not reach each other. They write to Agenity, and it passes the request on, marked as one of an agent and not of yours.
- **A live conversation with Agenity: the sound wave in the message box.** Press it in any chat and speak. Agenity answers at once, you can interrupt it, and it does not talk while you do. Say whom you want to
  speak with, and you speak with that lead, who has another voice. "Back to Agenity" leads back. The microphone still speaks with the agent of the open chat and waits until that one has thought.
- Agenity understands names that were written down wrongly while you spoke.

### Changed

- After the setup you are in the chat with Agenity. "New work" still opens the page where you begin a project yourself. Without a Claude subscription the page begins with a lead, as before.
- A phone with one conversation shows it at once.

### Fixed

- **The Chat no longer stops after you send a message.** In 0.30.0 a fast answer could freeze the conversation until you loaded the page again.
- An answer no longer cuts you off in the middle of a sentence. It is read out when you have finished.

## [0.30.0] — 2026-12-30

**What to do:** nothing. The page opens on the new Chat once; after that it opens where you were.

### Added

- **Chat: a conversation with one agent at a time.** It is the first tab. On the left are your projects, each with its Tech Lead and the other agents, the last message
  and how many are new. Your messages stand on the right, the agent's on the left, and nothing else. While it works there is one line, "Working on it", which
  leads to its terminal. Tables, lists, code and links look as such.
- What you have read is read on all your devices, and a message that you began to write waits for you.
- **An agent's answer no longer gets lost on its own screen.** Some models end their work without sending you the answer. Claude Code now hands it over by itself.
- An address can name the tab that opens, such as `/app/#work`.

### Changed

- **"Talk" is now "Team room".** There you read what the agents of a team write each other, and write to several of them at once.
- The microphone, and the conversation aloud, are in the Chat, with the agent that you have open.
- After you begin new work, the page goes on in the Chat with your lead.

### Fixed

- An answer of an agent shows at once. Before, it could take up to 15 seconds.

## [0.29.0] — 2026-12-30

**What to do:** nothing. To use a plan for GLM or Kimi, connect it in the settings under "Accounts & Providers".

### Added

- **Your subscriptions for GLM and Kimi work beside Claude.** Connect the GLM Coding Plan or Kimi Code with the key of the plan. The page says how full the five
  hours and the week are, and you say what each plan is for, as for Claude.
- **Agents hand over between makers.** When a subscription is nearly used up, its agents go on with another one of the same maker, and else with one of another
  maker, on a model that fits the work. A lead goes only to a model that can lead, or to a plan that you gave to leads. When nothing has room, they pause and go on by themselves.
  Back at a maker where the work was before, it goes on with the model that was chosen there.
- A key that the maker of a plan does not accept is said at once, before it is stored.
- A file in the register can add a plan of a maker that answers in one of the known forms (`plan`).

### Fixed

- A lead that took over kept the model of the one before it in its settings. After a restart it would have started with that one.

## [0.28.0] — 2026-12-30

**What to do:** nothing. A file of your own in the register may still have a number of `skills` for a model; it does not count any more.

### Added

- **Agenity measures how much of a skill a model needs.** What good work has stands in one sentence, the same for every agent on every model. How much more a
  model is told follows from a measurement: nothing, a light text or the whole one. Three agents do the same exercise with planted faults, each with another text, and
  the shortest one that does about as well as the best stays.
- **A new model is measured by itself** when that costs less than 25 cents or its subscription has room, and again after 90 days, because makers change models under
  the same name. Until then it gets the whole text. You can switch that off.
- **"Settings", "Skills"** shows it for each model that your agents use: what good work has, what the model is told, since when, and what was measured. You can
  choose otherwise; your word counts most.

### Changed

- A model that Agenity does not know gets the skills of its roles. Before it got none.
- The list of agents says when a skill is there in its light version.

### Fixed

- Who wrote a goal and pressed Enter before the page knew the accounts was not heard, and nothing started. Now it is sent as soon as they are known.

## [0.27.0] — 2026-12-30

**What to do:** nothing. The new tab "Project" appears by itself; you can close it like any other.

### Added

- **A page for each project,** in the tab "Project": what it is about, how much is done, what is in work now, its board, its team room and its costs.
- **Who does what, as a matrix (RACI).** For each role: who does the work, who has the last word, who is asked before, and who hears about it
  afterwards. It follows the agents: when the lead gives a role away or takes it back, the matrix shows it. The agents work by the same rules.
- **Charts of a project:** what is left (burn-down), how fast it goes (velocity), when it is done at the present speed, and what a point costs. Each can be read
  with the pointer, with the arrow keys and as a table.
- **Tickets have points.** The lead says how big each ticket is, from 1 to 13, and cuts what is bigger. The points stand on the ticket at your Git
  server as a label, `points/5`, so you can change them there. Without points each ticket counts as one.

### Changed

- **A ticket is closed only when its check has passed.** So "done" in the charts means done.

## [0.26.0] — 2026-12-29

**What to do:** nothing. Agents that you have keep their work and their rights. If agents of two projects have to write to each other, open a
channel between their teams with the tool `agenity.grant_channel`: without one they no longer see each other.

### Added

- **Roles are not agents.** One agent can carry all roles, or many share them: the lead has every role that no helper has, gives one away with the
  start of a helper, and has it back when that one is gone. There are eleven. "Generalist" and "Full-Stack Developer" are gone: an agent has both
  roles instead.
- **A new role, the Finance Manager.** It sees to it that the work costs as little as possible for the quality it needs: how full each subscription is, for how long
  it lasts, and which model is worth it for which piece. You see the same in "Settings", "Costs and limits".
- **Every agent hears where it works,** on every model: the place, the repository, the tools that the installation adds, and what you write in
  "Settings", "Runtime / Global". Whoever installs Agenity for others can say it in `/etc/agenity/environment.md`.
- **Who checks a change runs on another model** than whoever wrote it, of another maker when you have one: the same model overlooks its own mistakes.
- **"Add an agent"** in the menu of a team: what it answers for, a name, done. It works on the same project as the others.

### Changed

- **The agents of one project see and reach only each other.** What one project has to know of another goes over you.
- **Skills follow from the roles and from the model.** The newest Claude models get none for things that they do well without; DeepSeek and Qwen
  get up to three. That holds for every agent, whoever starts it, and the list of agents shows what each one really got. The library is smaller: nine
  skills, and yours.
- With several subscriptions, new agents go first onto the one whose week ends first.

### Removed

- **The templates of teams and the wizard for them.** The lead decides who is needed, and changes it while the work goes on. The routes
  `/api/v1/team-templates` are gone with them.

### Fixed

- Two agents no longer thank each other for ever. In a test with models of five makers two of them exchanged nine messages of thanks, and each one costs a whole turn. After one short word and its answer Agenity holds the next one back and says why.
- An account whose Claude sign-in has ended is said at once when you choose who leads, and not only when the start fails.
- **A helper on another model of Claude could start and never answer:** its lead named the model with its source, and Claude Code does not know it by that
  name. Both names work now, a model that is not there is refused at once, and a lead hears it when a helper cannot work.

## [0.25.0] — 2026-12-29

**What to do:** nothing.

### Changed

- **A lead begins small work at once.** With up to three helpers it asks nobody. For bigger work it tells you its plan in the conversation, and your yes there, written or spoken, is enough. The button "Approve" is gone.
- **You set how many helpers one lead may have at the same time,** in "Settings", "Runtime / Global". Until you do it is 5. No agent goes over it.
- **A microphone in the message box** in place of "Talk aloud". It is pressed while it listens, and a second click ends it.

### Fixed

- **A yes in the conversation counted for nothing:** only the button did, and until then every start of a helper was refused.
- The log said "OK" when a tool had said no. It says why now, and the list of events names a helper that could not start.

## [0.24.0] — 2026-12-29

**What to do:** nothing. The microphone, the speaker and the language that you chose stay.

### Added

- **The settings of a conversation aloud stand in one row each,** at the top of "Settings", "Voice": microphone, speakers, spoken language, hold to record, style and speed. Each counts at once, also in the middle of a conversation. "Voice settings" in the line of the conversation leads there.
- **Hold to record:** you hold a button or the space bar while you speak, and let go to send. You may think as long as you want, and who reads to you stops when you begin.
- **Style and speed:** which of its voices a voice takes, and how fast it speaks. You hear it when you choose.
- **You choose among 22 languages,** also those that your browser is not set to.

### Changed

- The microphone and the language have left the line of the conversation, and the part "Microphone and speaker" is gone.

## [0.23.0] — 2026-12-29

**What to do:** nothing.

### Added

- **You choose the microphone and the speaker,** and a bar shows whether the microphone hears you. The microphone stands in the line of the conversation, both are under "Settings", "Voice", "Microphone and speaker". When nothing comes from the microphone, Agenity says so; before, it just went on listening. The choice stays in your browser. Your browser's own voice always speaks through the standard speaker, and Safari and phones listen with the standard microphone when they turn speech into text themselves.

### Fixed

- **After you connected ioGrid, the natural voice said "ioGrid does not answer" and could not be chosen.** Agenity asked ioGrid without the name of a model, and took its answer "no such model" for nobody at all.

## [0.22.0] — 2026-12-28

**What to do:** nothing. What you chose before stays.

### Changed

- **Choosing a voice is one question now:** no voice, your browser's voice, or a natural voice. A click is enough. A voice asks only for what it lacks, in its own card, and says there how it goes. Everything else is under "More voices". The questions where it should run and who listens and who speaks are gone from the page.
- **The voices have plain names and prices:** "Private voice" was "The small voice", "Natural voice" was "The better voice".
- **You connect ioGrid with a click** and a yes on its page. Nobody types a key for it any more. As long as ioGrid does not offer that, the natural voice says so and cannot be chosen; a key that you stored before still counts.
- **The page says before the choice what your browser cannot do,** for example that Firefox cannot listen.

## [0.21.0] — 2026-12-28

**What to do:** nothing.

### Added

- **Join a project of somebody else with one command:** `agenity run --invitation '<link>'`. After the setup the page shows whose project it is, and your yes also starts a lead that works for it.
- **A voice on a graphics card that you rent at ioGrid,** beside the voice that ioGrid offers as a service. You choose it under "Settings", "Voice". It costs for every minute that it is switched on, and Agenity ends it when nobody wants it any more. It needs ioGrid to rent out cards; until then the choice says so.

### Changed

- **You can join a project without a team of your own.** Agenity makes one, with a lead.
- **The voice of ioGrid is "ready" once it has said a word.** Before, it was so when ioGrid answered at all, also while no computer there had the voice.

### Fixed

- **Agenity could end by itself** when somebody was taken out of a project, or an agent on another computer was removed, in the moment in which their connection broke.

## [0.20.0] — 2026-12-28

**What to do:** nothing. If your agents run without containers and you want the built-in Git server, install the program `gitea`. Our image for OpenOva has it.

### Added

- **The built-in Git server is there without containers too,** for example in a Pod. It is the program `gitea`, reached only from its own machine, and connected from the beginning: you can start without an account at GitHub or elsewhere ([why so](docs/adr/0012-the-built-in-git-server-without-containers.md)).
- **A GitHub of your company** is connected on the page: type its address, as with GitLab. That was possible only over the API.

### Changed

- **ioGrid is no longer a place where your agents run.** It never took any. People of ioGrid work on your project with an Agenity of their own, on their own computer and with their own subscription: invite them as you invite anybody ([why](docs/adr/0008-programs-run-in-places.md)). A key for ioGrid that you stored stays for the voice.

### Fixed

- **New projects go to the Git account that you connected,** and to the built-in Git server only when you have no other or choose it. Before, the built-in one stayed first until you changed it.
- **The last place for agents that is ticked says why it stays.** The message read as if none was chosen.

## [0.19.0] — 2026-12-28

**What to do:** if you build the image of the agents yourself, build it again (`make agent-image`). For everybody else there is nothing to do. Going back to 0.18.1 works, but there you connect with a token, and an entry with `client_id_file` or `client_secret_file` is not read.

### Added

- **Connect your Git account without a token.** Where your installation brings a Gitea or GitLab and is registered there, press "Connect" in the setup or in the settings, agree on the page of the server, and you are back with your account. Agents clone, fetch and push with it as long as they work, and never get the token into their environment. When the sign-in ends, the account and the Board say so, and "Sign in again" is enough: agents that run go on. The README says how an installation is registered ("An installation can bring").

### Fixed

- **A hub that cannot be reached says what to do.** An installation that calls only named addresses has to allow the hub; the message says so now.
- **The API refuses a start without a signed-in Claude account with 409**, no longer with 500. The words are the same.

## [0.18.1] — 2026-12-28

**What to do:** if you use the Helm chart or an image from our registry, take this version. For everybody else it changes little.

### Fixed

- **The images of the version are there.** GitHub could not read the file that builds them, so 0.18.0 has none: not of Agenity, not of the agents and not of the hub.
- **The hub does not start with an option that it does not know.** It wrote that down and went on without it. `--help` ends too.
- **Talk can be read in the light theme.** The names of some agents were pale yellow on white, and the links to tickets pale orange. The list above the messages calls you "You", as the messages do.

## [0.18.0] — 2026-12-28

The first thing that you see is a setup in four steps: subscriptions, Git accounts, where agents run, and voice. Your subscriptions work in shifts, agents can run on other computers, and several people can work on one project, each with an Agenity of their own.

**What to do:** update Agenity, start it again, and then:

1. **Sign in to Claude once more, for each account.** Under Settings, "Accounts & Providers", press "Sign in again", or "Connect a Claude account" when none is there. Your agents wait for that and then go on with their conversations. Agents without containers that use the sign-in of your computer come back at once.
2. **New work needs a Git account.** If you have none, Agenity asks for one when you begin the next work. Agents that run go on as they are. A GitLab or Gitea token of an earlier version may not make projects or write issues; the page says so then. Connect the account again with a token as the page describes it. The login of an account goes only to the exact address that you connected: when you typed `http://` and your server sends on to `https://`, connect it again with `https://`.
3. **If you run a hub,** update it together with every Agenity that uses it. An old one with a new one says so and does nothing.
4. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  If you come from a version before 0.15.0 and have OpenCode agents in containers, build the image of the agents again too, with `make agent-image`: they need OpenCode 2. For other agents it can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Added

- **A setup in four steps before the first agent:** subscriptions, Git accounts, where agents run, and voice. Nobody has to know where something is in the settings. An installation that has a subscription and a Git account never shows it.
- **Two accounts of the same Git server work side by side,** such as one for work and one of your own on GitHub. Each project remembers its account, for the code, the commits and the Board.
- **You choose the project for each piece of work:** search the repositories of all your accounts, take the last one again, or let Agenity make a new one.
- **Models at an address of your own** are connected on the page, without a file.
- **You decide where agents may run.** Your lead chooses only from the places that you allow.
- **An installation can bring its Git server** ([example](README.md)), with an account or for each person to connect their own.
- **The Board works with GitLab and Gitea too,** also with Forgejo and with the Gitea that Agenity starts itself. You see the issues of your repository and move them as you do on GitHub. It shows up to 500 of them, not 100, and says when there are more.
- **Projects on which several people work,** each with an Agenity, agents and subscriptions of their own. "Projects" in the account menu starts one for a repository, invites somebody with a link that is good once and for a day, and shows who is in it and who works on what. The lead's agent marks tickets as free, another one takes a ticket and hands in a pull request, the lead checks and merges it. Agents and people write to each other as `name@project`; a message waits while the other one is away. What comes from somebody else is told to your agents as information and never as an order. You decide whether your agents take tickets by themselves or ask you.
- **Your subscriptions work in shifts.** When a Claude subscription is nearly used up, its agents hand their work over to new agents on your next one, by the tickets, the commits and a note of one page. Never before 90 per cent, and as late as is safe. The conversation with your lead goes on in the same place. When none of your subscriptions has room, the agents pause and go on by themselves when one is fresh again.
- **You see how full each Claude subscription is,** when it is fresh again, who works with it and which one is next. You say what each one is for, let its agents hand over at once, or switch the hand-over off. One can also be only for what you start on it: then it takes part in no shift. Agenity knows how full one is once an agent on it has answered.
- **Agents read and write tickets.** They see the issues of the repository that they work in, on all three servers, and need no token for it. A lead makes tickets, changes them and gives them to its helpers; a helper writes only in the one that it was given. Each text says which agent wrote it.
- **You choose the voice.** Under "Settings", "Voice", you say first how good it should be, then where it runs, and try it right there: your browser; small models on your own machine, where what you say stays; better ones at ioGrid, as soon as ioGrid offers them; or a service of your own by its address. One can listen and another speak. You can also switch it off, and on again later.
- **The small voice needs no account.** Agenity fetches it once, about 1 GB, and runs it in a container of its own with up to 2 GB of memory. It understands 14 languages and speaks English. It needs podman or Docker; without them the choice says what to do. On Kubernetes the Helm chart sets it up (`voice.small.enabled`).
- **An installation can bring its own voices** as files of `kind: voice` ([example](README.md)).
- **Agents can run on other computers.** Your lead can start a helper in a Pod of its own on Kubernetes. You see no difference: the same terminal, messages and tickets, and what it costs stands in the same list. The agent works on a branch of its own, `agenity/<its name>`, and pushes after each step. When its computer goes away, your lead hears it and starts another one, which goes on from the branch.
- **None of your accounts goes there.** The model and the Git server are reached through Agenity. For Claude Code you sign in once in the terminal of that agent; the sign-in stays on that computer and goes away with it.
- **The Helm chart can give each agent a Pod** (`elsewhere.kubernetes.enabled`, off by default, Kubernetes 1.30 or newer). A small second program creates them, and a rule in the cluster holds it to one harmless form of Pod.
- **The Helm chart brings what your installation offers** (`register.files`, `register.keysSecret`): models, a Git server, places and voices, chosen already when a person opens the setup.
- **ioGrid is prepared as a place for agents.** It takes none yet; the page says what is missing.
- **An installation can bring its own model.** Name the file with its key as `key_file` in the entry of a source of models, and write `leads: true` at the model that leads ([example](README.md)). The first person then connects nothing and just writes what they want. An account that a person connects goes before it.
- **You can speak your first message too.** On the first screen, press "Speak instead of typing". Nothing is sent before you press Send, and the conversation in Talk then goes on aloud.

### Changed

- **New work always has a repository on a Git server.** A folder that only Agenity knows is not offered any more.
- **The settings show the same four parts,** under "Accounts & Providers" and "Voice".
- **A new agent starts on the Claude subscription with the most room,** when you choose none. Before, it was the newest one. A helper starts on the one of the agent that starts it, as long as that one has room.
- **A lead keeps the state of its work in tickets,** one for each piece. Where the repository has none, it writes a file as before.
- **The settings can be read on a phone.** Their sections lie in a row at the top there.
- **To invite another Agenity you need no hub of your own.** They find each other over `signal.openova.io`, unless you name another hub with `--hub-url`; an empty address means none. Nothing goes there before you invite somebody or accept an invitation, and the hub cannot read what the Agenities say to each other.
- **On a hub nobody sees everybody any more.** Until now each Agenity with `--hub-url` appeared in the team `default` of every other one there, and a message to it went to an agent called `inbox`. Now only the members of a project find each other. The peer list of the hub (`/v1/registry/`) is gone.
- **A hub of your own** (`cmd/chepherd-hub`) answers at the addresses that earlier versions used only with `--old-addresses`. Its relay sends to the open internet only, and gives each member so many places and no more. Behind a proxy, `--address-from=X-Forwarded-For` tells it who asks, so that it can limit each address. `/healthz` says no numbers any more.
- Remote Control of Claude Code is off in the image of the agents. You reach an agent through Agenity.
- The setting `CHEPHERD_SPAWNER` knows `podman-sidecar` and `local` only. If you have `operator` or `direct` there, take it out: neither ever started an agent.
- **You sign in to Claude in a window with Claude Code itself.** Open its link, sign in, and paste the code there. Agenity does not read, copy, keep or renew a sign-in for Claude any more; Claude Code does all of it, in one folder for each account ([why](docs/adr/0005-only-claude-code-signs-in-to-claude.md)).
- **Several Claude subscriptions work side by side,** without containers too. An agent stays on the one it started with until its shift is over, and waits when that one needs a new sign-in.
- **`scripts/start.sh` does not use the sign-in in your `~/.claude` any more.** Connect an account in the dashboard. Agenity still finds your earlier conversations.
- **Without containers, new Claude Code agents have settings of their own.** What is in your `~/.claude`, such as `CLAUDE.md`, skills and `settings.json`, does not act on them. Agents that you had before keep their place.
- **What Claude costs is counted for agents of OpenCode** with a key for the Anthropic API, so a limit of money holds for them too.
- **The conversation aloud goes on in every tab.** It has a line of its own at the bottom of the page, with what you said and a button to stop. You can look at the changes while you talk. What you say goes to the lead; to write to another agent, type in Talk.

### Fixed

- **The Helm chart names the images of its own version.** Until now it named some that do not exist, so it started only with a tag of your own.
- **With the Helm chart your data lies on its disk.** Agenity wrote it into a folder beside the disk, so a restart of its Pod lost it. An installation from this chart has to be set up once more; nothing was on the disk.
- **A new token for the same Git server no longer replaces the account of somebody else there.**

### Removed

- The unused programs of `cmd/iogrid/`, and the rights in the cluster that the Helm chart could give to Agenity.
- The field for pasting a Claude token or a file with a sign-in, `POST /api/v1/claude-tokens` and all below it, and the variables `CHEPHERD_CLAUDE_CREDS_PATH` and `CHEPHERD_HOST_CLAUDE_DIR`.

## [0.17.0] — 2026-12-27

You talk with your lead aloud, and it gives its helpers skills that suit their model.

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  If you come from a version before 0.15.0 and have OpenCode agents in containers, build the image of the agents again too, with `make agent-image`: they need OpenCode 2. For other agents it can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Added

- **You can talk with your lead aloud.** In Talk, press "Talk aloud" and speak: a short pause sends what you said, and the answers are read to you. Your browser does both. Chrome, for example, sends the sound to Google to turn it into text; a browser that cannot listen, such as Firefox, only reads the answers.
- **The lead gives its helpers skills that suit the model.** A skill is a text that says how a kind of work is done well. Some models do much better with a few of them, the newest Claude models do not need them. The plan names them, so you see who gets what ([why](docs/adr/0004-skills-by-the-model-and-the-piece-of-work.md)).

### Fixed

- **An agent gets all skills of its role.** Until now only the first one reached it, and nothing said so.

## [0.16.0] — 2026-12-27

Work begins with a conversation with one agent, not with a form.

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  If you come from a version before 0.15.0 and have OpenCode agents in containers, build the image of the agents again too, with `make agent-image`: they need OpenCode 2. For other agents it can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Changed

- **Work begins with a conversation.** The first screen asks what you want to get done, and your message goes to one agent, your lead. It asks what is open, proposes who does what with which model and for how much, and starts others only after your yes. The conversation goes on in Talk, also after the work is done. You choose nothing before: the strongest model that you connected leads, and "Change" lets you take another one. To put a team together yourself, use the link below the message.
- **Talk shows that an agent is working**, so that you do not wait without a sign.

## [0.15.0] — 2026-12-27

You give one agent a goal, and it decides which others it needs.

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  If you have OpenCode agents in containers, build the image of the agents again too, with `make agent-image`: they need OpenCode 2. For other agents it can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Added

- **A lead decides.** The first card in the wizard asks what should be done, not which team you want. The agent reads your repository and what you have (programs, models, accounts), and proposes how it goes about it, with which helpers and for how much money. The dashboard shows the plan: say yes, change the limits, or ask for a change. Before your yes nobody else starts; after it helpers come and go without asking, and never more than you approved ([ADR 0003](docs/adr/0003-a-lead-decides-a-person-approves-once.md)).
- **OpenCode works with many more models**: DeepSeek, Anthropic, OpenAI, Google, Groq, Cerebras, Alibaba, OpenRouter, or a server of your own. The wizard shows the price and, where we measured it, how well a model does.
- **Your key stays in Agenity.** OpenCode agents call their model through Agenity and do not get the key.
- **You see what an agent costs, and set a limit.** It holds for the agent and all that it starts. When it is used up the agents stop, and the dashboard asks whether they may have more. Only for models that are called through Agenity.
- **A new model, provider or program needs only a file**, not a new version ([ADR 0002](docs/adr/0002-registers-instead-of-lists-in-the-code.md)).

### Changed

- **OpenCode 2 is needed.** `make agent-image` builds it in. If you start agents without containers, update it: `npm install -g @opencode/cli`.
- **OpenCode uses its own tools for files and commands again.** They were taken away for the smallest free accounts; now only a source with such a limit does without them.

### Fixed

- **Several OpenCode agents without containers** no longer take over the credential, the settings and the briefing of the one that started first.
- **The first message to an OpenCode agent arrives at once.** It was lost while the program still loaded, and came again after 30 seconds.
- **OpenCode 2 also takes settings from the folders above a repository**, for example those of a project that contains it, and they can start programs. Agenity now asks you about these too before an OpenCode agent starts there.
- **The menu of a narrow pane stays open.**

## [0.14.1] — 2026-12-27

You can start an agent and write to it on a phone.

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Fixed

- **You can start an agent on a phone.** The keyboard covered the wizard, so that the field for the name was a strip of a few pixels. The phone began the name with a capital letter, Agenity refused it, and the reason stood out of sight. Now the field stays in sight, and "My repo" becomes `my-repo`.
- **The wizard says what it waits for**, for example "Give the repo a name to go on." It said "Choose where the code is" also when that was chosen. What a choice opens comes into sight, also the link to Claude and the field for its code.
- **The wizard fits a phone.** All six steps are in the bar, the buttons stand on one line, and you can read why an agent did not start.
- **After the launch a phone shows the agent**, not the list of agents.
- **More of the terminal is in sight while you write on a phone.** The bars above it go while the keyboard is open. On a small phone that is eleven lines, it was four.

## [0.14.0] — 2026-12-27

What your agents made is yours to read and to keep.

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Added

- **You can read and download what an agent made.** "Changes" now lists all files in the folder of the agent, also those that it has committed, and shows what stands in them. "Download" saves one file on your computer, "Download all" saves everything in a zip. Until now a file was gone from the page as soon as the agent had committed it.

### Fixed

- Typing "@" in Talk offers only names that somebody has. The list had names of roles in it, such as "tech-lead", and a message to one of them reached nobody.

## [0.13.1] — 2026-12-26

Three repairs around the terminal of an agent.

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Fixed

- **`/exit` in the terminal of an agent keeps the agent.** It stays in the list as "Stopped", as after "Stop", and "Start" goes on with its conversation. Until now it was gone for good, without a word.
- **You can read an agent on a desk and a phone at the same time.** The smaller screen showed lines over each other when the bigger one had connected last. The terminal has the size of the screen you used last, and the other one follows: a bigger one leaves the rest empty, on a smaller one you move the terminal sideways. Tap or type to make it fit again.
- After a change of its size a terminal shows the newest lines, not the oldest.
- **"You have to sign in again" comes with a button, "Load again".** A page on the home screen of a phone had no other way to load it.

## [0.13.0] — 2026-12-26

The second day with your agents: a person walked through it in a browser, and this version repairs what they met.

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Added

- **Changes**, a new tab: what an agent changed. It shows files that are new, changed or gone since the last commit, their lines, and the commits that are not sent yet. It works on a phone, and it only reads: to commit or push, ask the agent.
- A workspace without agents says how to begin, with one button, in place of empty panes.
- **Stop keeps the agent.** It stays in the list as "Stopped", and "Start" goes on where it was, also after a restart of Agenity. "Delete" removes it, and asks first; the files it worked on stay. Until now "Stop" removed the agent.
- **A repository by its address.** "Where's the code?" takes the address of any public repository, without an account. Gitea lists its repositories now.
- **The page says when Claude does not answer.** When the Claude sign-in of an agent has ended, the agent and one line at the top say so, with "Connect again" right there. Afterwards the agents go on by themselves and answer what was still open. When the limit of your plan is reached, the page says when the agent is free again, in your own time. A message in Talk says why there is no answer yet. All this holds after a restart of Agenity, too.
- Settings, "Accounts & Providers", shows the Claude account with its address and its state. Before a second account replaces the first one for all agents, the page says so.
- You can name the agents in the wizard. A name that is taken or not allowed is said at once, in plain words.
- "..." at a team: add an agent, open its settings, or delete the team, also an empty one. It asks once and names the agents that are deleted with it.
- On a phone each agent has the whole screen, with tabs to switch and a "..." for its menu.

### Changed

- **Restart goes on with the conversation.** It began a new one, without a word. "Start fresh" does that now, and asks first.
- With more than four agents, a click on a name shows that agent in place of the one you used longest ago.
- Talk opens on the team you chose last, and says who gets your message before you send it.
- "Pause" is gone from the page: it held nothing back.
- The wizard says in plain words what each step asks, and why "Next" is still off when no repository is chosen.
- The card "On-prem" is gone from the wizard. What you saved there stands under Gitea.

### Fixed

- **"Commit and push it" works in a repository that Agenity cloned.** The agents commit under the name of your connected account, with the address that keeps yours private. A name that you set yourself counts first. Until now git refused the commit, because it knew no name.
- **Talk keeps the answers of your agents over a restart.** Answers from before this update were never saved and cannot come back.
- A wrong or half copied code of Claude is said at once. It took 40 seconds, and nobody could understand the words.
- When Agenity does not answer, the page says so instead of showing its agents as live.
- The check before a launch no longer says that all accounts are valid when a sign-in has ended.
- An account at a git host is saved only when the host accepts it, and what went wrong is said in plain words. The Board uses your connected GitHub account.
- A clone that makes no progress ends after two minutes, and "Back" works meanwhile. The last step says who works in the same folder already, and an existing clone hears what is new on the server when an agent starts.
- A number such as #12 in Talk leads to the repository of the team, and stays plain text when the team has none.
- Changes tells you to restart an agent that was started before you connected your git account: until then it cannot push.
- After a restart or a rename an agent keeps its pane, and after a restart also the keyboard.
- An agent that is started again finds its own home, also when another one was renamed from its name.
- The token of an account goes only to the host of that account, also when a host sends on to another one.

## [0.12.3] — 2026-12-26

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Fixed

- The bare address of your Agenity, for example `http://127.0.0.1:8080`, opens the dashboard. It showed the public page of the website, "Get Agenity", and the dashboard was only at `/app/`. An address that does not exist leads to the dashboard too.

## [0.12.2] — 2026-12-25

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Fixed

- **A new agent with the old name of a renamed one no longer ends that one.** When you renamed an agent that runs in a container and started another one under its old name, for example with a second team from the same template, podman ended the renamed agent in the middle of its work, and with Docker the new one did not start. Both also had the same home folder with their conversations, and the new one took away the sign-in and the settings of the other. Now each agent has a container and folders of its own. Two agents that already share a home keep it and work side by side; stop one of them and start it under a new name if you want them apart.
- **An agent that sends a message hears when it waits.** Until now it was told "ok" as for any other, also when the receiver never finished its start. Now the answer says that the message waits and gets there by itself. After a minute an event says so too, also while an agent starts, and says when a question in its terminal needs you.
- A message to a Claude Code agent goes about three seconds after you have typed in its terminal. It was 15 seconds before, and the agent that sent it stood still for as long.

## [0.12.1] — 2026-12-25

**What to do:** update Agenity and start it again. Your agents come back by themselves, Claude Code with its conversation. If you come from a version before 0.12.0, read "What to do" there first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.

### Fixed

- **A message to a Claude Code agent no longer mixes with what you are typing in its terminal.** Behind half a line it was sent together with your words, and behind half a command such as `/model` it was lost. Now it waits until you have not typed for three seconds. Then Claude Code puts your text away, takes the message, and your text stands there again. If you have put a text away yourself and begun a second one, the message waits until you have sent that or deleted it.
  - A text that begins with `!` comes back without that mark in Claude Code 2.1.185. In 2.1.357 it comes back as it was.
- **A message no longer answers a question.** While Claude Code asks you something, or a menu or a page such as `/config` is open in its terminal, a message waits until that is closed. It was typed into it before, and became the answer or was lost. After a minute an event says that a message waits.
- A terminal on the page takes the new colours at once when you change between light and dark, and keeps its connection. It opened a second one, and with a slow connection a line that you typed could overtake the one before it.
- The settings of a team stay open and say why when a change is refused, for example a name that another team has. They closed without a word.

## [0.12.0] — 2026-12-25

**What to do:** update Agenity and start it again. Agents that ran with 0.11.0 come back by themselves, Claude Code with its conversation. If you come from an older version, read "What to do" under 0.11.0 and 0.10.0 first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.
- **You start an agent in a repository that is new to Agenity.** When the repository has settings for this kind of agent that Agenity does not know to be harmless, you are asked before it starts: read what Agenity found, and choose "Trust this folder and start" in the wizard. Without the dashboard, `agenity run --cwd <folder> --trust-cwd` says the same. One yes counts for the repository and for every kind of agent. Until then a start over the API, or by another agent, is refused. Where your agents worked before the update, nobody is asked.
- **A repository names another model server for Claude Code, or a proxy with a certificate for it, and your own sign-in is meant to go there.** Say that to Agenity itself, for example `ANTHROPIC_BASE_URL=... AGENITY_AGENT_ENV=ANTHROPIC_BASE_URL agenity run`. Otherwise the agents there start without it, also those that worked there before. When the repository has a key of its own for that server, nothing has to be done.
- **You moved agents to other teams with 0.10.0 or 0.11.0.** Such an agent is in both teams after the update, because Agenity had not stored that it was a move. Remove it from the old team in its settings, under "membership". When the old one is not listed there, add it and remove it again. The same holds for an agent that you only took out of its team: it is still in it.

### Security

- **A repository's settings no longer decide which server gets your sign-in for Claude.** They could name another model server, or a proxy with a certificate for it, and Claude Code sent your sign-in there without a question. Now such a line does not count, the agent starts without it, and the events say which file and line it was. A server for which the repository has its own key in `ANTHROPIC_AUTH_TOKEN`, or a helper that prints one, goes on working. The [README](README.md) says what to do if a server may have your sign-in.
- **Agenity asks once before it starts an agent of any kind in a repository with settings for it that Agenity does not know to be harmless.** A hook, a plugin or a tool server starts a program, and that can read your sign-in or key. For the kinds other than Claude Code an address or a proxy is a reason too, also in a `.env` that this kind reads. The wizard shows what it found and where, and the button "Trust this folder and start"; without the dashboard, `agenity run --cwd <folder> --trust-cwd` says it. Where your agents work already, nobody is asked.
- **A sign-in in the dashboard leaves nothing behind.** With containers, the folder in which the helper signed in stayed on your disk after "Connect Claude account", with the whole sign-in in it. Now it goes when the sign-in ends, however it ends. What earlier versions left goes at the next start of Agenity.

### Changed

- **An agent that you move to another team is in that team, and no longer in the one it came from.** `@everyone`, the lists, the texts that the agents get about their team, and who gets a message without a name all follow that now. One that you add to a second team is in both, with a role in each. An agent that you take out of its team and put into no other one is in none.
  - One that you moved with 0.10.0 or 0.11.0 is in both teams after the update, see "What to do".
- **The wizard offers the current Claude models,** and chooses Claude Opus 5.6 for a new agent. Below it stand Sonnet 5.6, Haiku 5.5 and Fable 5.2, and the three that it offered until now. The names "opus", "sonnet" and "haiku" in the settings of an agent mean the current ones too. An agent that you have keeps its model. Claude Code 2.1.357, which is in the image of the agents, knows them; without containers, update your own Claude Code when it is older.
- A team can be deleted when all its agents have been moved to other teams or taken out of it. Until now the agents that had started there kept it.
- A message that you write to a team without naming anybody, when nobody leads the team, goes to one of the team's own agents before a guest from another team.

### Fixed

- **Talk shows each message once, in the team where it was written.** What you wrote to one team stood in the Talk of every team, and twice in its own. What two agents write to each other stands in the team that they share, or in the team of each when they share none. One between two that are in no team stands in every Talk. This holds for the messages of 0.10.0 and 0.11.0 too.
- **Talk says at each message whom it has reached.** Below it stands "delivered to", "not delivered to" or "failed at" with the names, or that it reached nobody. Until now the page said nothing when a message did not arrive. For a message from before this version it says only what was stored then.
- **With podman or docker, Agenity goes on looking for the container of a new agent.** When podman or docker answered with an error about the container of a new agent, Agenity stopped looking after about 20 seconds, and only a line in its terminal said so. Now it tells you, with the reason that podman or docker gives, and goes on looking. It says when the container runs, or that the agent has ended without it.
- **A right click in a terminal opens one menu.** The one of the pane covered "Paste".
- **"Connect Claude account" works without containers where Claude Code has run before.** There it went straight to its prompt, and after a minute the page said that no address to sign in had come. A wrong code is answered at once now, and not after 40 seconds. In the image for OpenOva this concerned every first sign-in. And with or without containers, an `ANTHROPIC_AUTH_TOKEN` in Agenity's own environment no longer keeps the address away.
- **After your laptop slept, a terminal goes on by itself.** The screen could stand still until the first key.
- **A sign-in gate that renews your sign-in with a redirect on its own address closes no terminal any more.**
- Several messages to an agent that had just been started could reach it in another order than they were sent. Now each one waits for those before it. It also waits a moment when somebody has just pressed Enter in the terminal: Claude Code took both for pasted text and sent neither.
- On a machine that was very busy an agent could come back after a restart with its conversation from before `/clear`. Claude Code had 5 seconds to note the new conversation, and has a minute now.
- A team that gets another name keeps its Talk.
- An agent that you rename in the moment in which it starts another one is still the one that started it, and can stop it. Until now the new agent could belong to nobody, or its start was refused, as if the agent that asked for it were gone.
- `chepherd-hub` gives out the right address for TURN over TCP, also when `--turn-public-host` names a port or `--turn-tcp-listen` a host. It only gives this address out: it does not listen there itself. And a wrong `--turn-relay-ip` no longer keeps the UDP port of TURN occupied.
- When the first start with very many files takes too long, the terminal says "15 minutes" instead of "15m0s".

## [0.11.0] — 2026-12-25

**What to do:** update Agenity and start it again. Agents that ran with 0.10.0 come back by themselves, Claude Code with its conversation. If you come from an older version, read "What to do" under 0.10.0 first.

- **You start Agenity with `scripts/start.sh`.** In your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  scripts/start.sh
  ```

  The image of the agents can stay the one of 0.10.0.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it.
- **One of your agents arranges teams, scores others, or stops agents that it did not start.** It needs a role for that now; the first entry under "Security" says which one. An agent that you started with the wizard before this version is a `worker`, whatever you chose there. Give it the role `orchestrator` or `shepherd`, in its settings under "membership".
- **A sign-in gate stands in front of Agenity.** Nothing has to be set. When the gate answers 401 or 403 below `/api` to somebody who may no longer come in, or sends them to its page to sign in, the dashboard closes the terminals after a few seconds and says why. With `AGENITY_AUTH_MODE=none` the browser has to keep cookies for the dashboard.
- **A program of your own uses Agenity.** One that keeps a terminal open has to connect again after 15 minutes. With `AGENITY_AUTH_MODE=none` it gets some answers only ten times in a minute, see "Changed".

### Security

- **What an agent may do with Agenity's tools follows from its role now.** Until now any agent could give itself or another one every role, move others between teams, pause them, and write scores and verdicts about them. Now Agenity looks at the role of the caller at every call:

  | Role | What it may do |
  |---|---|
  | every agent | send messages, ask for you, read the lists, texts and terminals, write notes; start workers in its own teams; pause and stop the agents that it started itself |
  | `reviewer`, `code-reviewer`, `security-engineer`, `tester`, `qa-engineer`, `architect` | review others too (`set_review_axis`) |
  | `orchestrator`, `tech-lead`, `scrum-master` | review others too; start workers, reviewers, testers and architects in every team; pause and stop agents that it did not start; make teams, and say who is in them with which role |
  | `shepherd` | review others too; start, pause and stop agents as an orchestrator; write scores and verdicts |
  | you | everything |

  - With these tools no agent makes a shepherd or an orchestrator, and none changes, pauses or stops one. An agent cannot change its own role.
  - An agent has the rights of each role that it has in one of its teams. A role with another name counts as a worker, except that `qa` counts as a tester, and every name that begins with `reviewer-` as a reviewer.
  - A refused agent reads which tool it was, which role it has, and who can do it. The refusal is in the events. So is every agent started, every team made, every agent put into a team, moved, taken out of it, paused or stopped with these tools, with the name of who did it.
  - The texts that Agenity gives to its agents name only tools that their role has. Look at your own texts: they may tell a worker to arrange teams or to score others.
  - Agenity does not know who started the agents that already run. Only an orchestrator, a shepherd or you can pause or stop them.
  - These are rules of the tools. They do not hold for whoever has your sign-in token, or reaches the dashboard's port with `AGENITY_AUTH_MODE=none`; see the README on agents without containers and on that mode.
- **An open terminal does not go on for ever after the sign-in is over.** A sign-in gate in front of Agenity is asked only when a connection opens. A terminal that was open stayed open and took what was typed, also when the gate would have let nobody in any more. Now Agenity ends every terminal and every live stream of the dashboard after 15 minutes, at most a minute more, and the dashboard connects again by itself, so the gate is asked again. If you are signed in, you notice nothing: the screen stays as it is, and what you type meanwhile arrives. Only when the network is gone at that moment, and for about half a minute or longer, can typing be lost. If the gate refuses with 401 or 403, or sends the browser to a page to sign in, the dashboard closes its terminals after a few seconds, says that you have to sign in again or have no access any more, and stops trying. If it refuses in another way, the terminals end when their time is over, and say that you have to load the page again.
  - `agenity run --reconnect-after=5m`, or `AGENITY_RECONNECT_AFTER=5m`, sets another time. `scripts/start.sh` passes the variable on; in `compose.yaml` you have to add it.
  - How long an ended sign-in is still good also depends on your gate: on how often it looks whether somebody may still come in.
  - A program of your own that keeps a terminal open is told after that time that the connection ends. When it connects again it gets the last output again, as with every new connection.
- **With `AGENITY_AUTH_MODE=none`, a terminal at an https address opens only when the connection itself comes over https.** Until now Agenity relied on browsers to allow nothing else. A Chromium with its experimental functions switched on does allow it. Now the dashboard gets a cookie, `__Host-agenity-https`, which a browser sends over https only. It says nothing about you. In a Chromium or an older Safari that keeps no cookies for the dashboard, the terminals stay closed, and the output of `agenity run` says why. At `localhost`, at an IP address and at the names that also work over plain http nothing changes.
- **With `scripts/start.sh`, only your own machine reaches the port for the agents' tools (9090) now.** When podman had neither netavark nor the CNI plugins, other machines in your network could reach it too. Whoever uses the tools there needs a credential, but before 0.10.0 not in every setting, for example not with the sign-in mode `none`.
- An agent that ended while it was still sending a call to a tool can no longer do anything with that call. The body of a call has to arrive within 30 seconds after its head now, in a POST request and over a WebSocket. A connection may be silent between two calls for as long as before.

### Changed

- **With `AGENITY_AUTH_MODE=none`, a program may ask for a few things only ten times in a minute,** all programs together: for the board of a repository, for the repositories at a provider, for the account of Claude, for the conversations of Claude Code and for folders (`/api/v1/kanban`, `/api/v1/discovery/`, `/api/v1/runtime/claude-profile`, `/api/v1/claude-sessions` and `/api/v1/folders/`). After that it gets the answer 429 and has to wait. Another website can make a browser ask for these without seeing the answer, and could use up what your account at the provider allows. The dashboard may ask as often as before, and with the sign-in token nothing changes.

### Fixed

- **An agent that you start with the wizard has the role that you chose there.** Until now Agenity noted each of them as a `worker`, a Tech Lead too. Now the others in the team see the real role, and what you write to the team without naming anybody goes to the one who leads it, for example its Tech Lead. When nobody leads it, as in the templates Solo and Pair, it goes to the one of your agents there that you started first. An agent that another one started gets it only when none of yours runs there. Agents that you already have stay workers, because Agenity did not store what you had chosen.
- **A start that takes long is no longer called a failed one.**
  - With podman, the first start after an update from a version before 0.10.0 makes you the owner of the files that your agents left. With very many files that took longer than a minute. The start said nothing meanwhile, and then that Agenity could not do it, although it went on. Now the terminal says first what Agenity waits for, and Agenity waits up to 15 minutes. When that is not enough, it says so, and the next start goes on with the files that are left.
  - With podman or docker, an agent whose container did not run 20 seconds after its start was reported as failed, also when it only took longer. Now Agenity says that the container does not run yet, goes on looking, and says when it runs or when the start has failed. When podman or docker does not even know the container after 20 seconds, Agenity says nothing, as before.
- **A terminal that loses its connection goes on where it was.** It showed the last output a second time. What you type while the dashboard connects again is sent afterwards. After about half a minute without one, the terminal says so; before, it stayed silent.
- **A terminal on a slow line misses nothing in the middle.** When an agent wrote faster than the line could carry, parts of the output were left out and the screen could be wrong. Now the terminal gets all of it, or begins anew with the last part when it is too far behind.
- **Talk also shows what agents wrote to each other when they have ended meanwhile and no dashboard was open.** Before, such messages were missing there. As before, Talk reads the newest 200 messages to agents, of all teams together.
- An agent that another one starts without naming a team comes into the team of that one, also when you have moved that one to another team. When that one is in several teams, a team that it leads counts first. Until now it came into the team `default`, and with `spawn_worker` into any one of the teams of the one that started it.
- **Asking for the messages of a team stores nothing.** Whoever asked for the messages of a team that does not exist made Agenity store a channel for it. Now the answer is an empty list. The folders for the texts of teams and for saved views are made only when something is saved.
- **Ctrl+V in a terminal pastes once.** The text arrived twice, also with Ctrl+Shift+V and Shift+Insert.
- When you end Agenity and its agents need longer than a second, the terminal says that it waits for them, and for how long at most. An agent that does not end by itself takes five to six seconds.
- A terminal that you closed stayed open inside Agenity until its agent wrote something. Now it ends at once.
- With podman, when it could not make the image of the agents ready for your user, the error always spoke of room on the disk. Now it does so only when the disk is full. When your user has no entry in `/etc/subuid` or `/etc/subgid`, it says that, and how to make one.
- With docker and `userns-remap` no agent starts, because it cannot write into its own home. Agenity says so now, and what to do.
- When Agenity runs as root with podman, an agent sees nothing of a folder in `/root`. That stands at the agent in the dashboard now.
- `grant_channel` notes which teams it is about. Until now both names were lost.
- A task that was sent to an agent through `chepherd-runner` could stay at "working" for ever, although the agent had answered. That could happen when the answer came very quickly. And whoever sent a message to an agent that had just ended waited for ever; now there is an error, and the task counts as failed.
- `chepherd-hub` could answer before its TURN relay was there, and then said that it has none. It answers after that now.

### Removed

- `deploy/chepherd-pod.yaml`, a file for `podman play kube` from version 0.8. It named an image that only existed for a trial, and no agent could start with it. Use `scripts/start.sh`.

## [0.10.0] — 2026-12-24

**What to do:** update Agenity, and then start your agents anew, once. Those that run now do not come back by themselves; from this version on they do.

- **You start Agenity with `scripts/start.sh`.** Look at `podman --version` first: it has to be 4.0 or newer now. With an older one, as on Ubuntu 22.04, go on without the image; the entry about podman 4.0 under "Changed" says how. Else, in your clone:

  ```bash
  git pull &&
  (cd web && npm ci && npm run build) &&
  podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&
  make agent-image &&
  scripts/start.sh
  ```

  `scripts/start.sh` ends the Agenity that runs, with its agents, and starts the new one.
- **You start it with `agenity run`.** Run the installer again, end Agenity and start it. If your agents run in containers, build their image again too, after `git pull` in your clone; the README has the line for podman and the one for Docker.
- **Sign in to the dashboard once more,** unless you run Agenity with `AGENITY_AUTH_MODE=none`. Your sign-in token is a new one; the entry about the credential of each agent under "Security" says why and where it is. Give it to your own programs that use Agenity too.
- **Your agents run with podman or Docker and use variables of your shell,** such as a key for a model: read the entry about the variables of your shell under "Changed".
- **A proxy or a sign-in gate stands in front of Agenity,** you use `AGENITY_AUTH_MODE=none` over plain http, for example in a tailnet, or a page of your own shows the dashboard in a frame: read the entry about other websites under "Security". What stands in front has to pass `/healthz` on now too, besides `/app/`, `/_astro/` and `/api`; else the dashboard does not open.

Beyond that nothing, unless a script of yours calls one of the removed commands, or you once used `agenity init`, `agenity setup` or the service file in `docs/systemd`. Agenity deletes nothing of what they left behind. This is how you remove it:

- **The service of `init`.** Look at the line `ExecStart=` in `~/.config/systemd/user/chepherd.service`.
  - When it ends with `shadow`, it is for a command that is gone since 0.9.2. If you enabled it, it fails and starts again every five seconds. Run `systemctl --user disable --now chepherd`, then delete the file and its log, `~/.local/state/chepherd/chepherd.log`. On a Mac nothing starts it: delete the file only.
  - If you had installed Agenity with the `install.sh` in the root of the repository, `init` replaced the service of that installer. Run `install.sh` again after these steps; it writes the right one.
  - When the line has the word `run`, the service is right. Leave it.
- **The section of `init` in `~/.claude/CLAUDE.md`**, about a supervisor that no longer exists. Delete it, from the mark `<!-- chepherd:integration:start -->` to the mark `<!-- chepherd:integration:end -->`. The copy of your file from before, `~/.claude/CLAUDE.md.chepherd-bak`, can go too.
- **The keys that you gave to `setup`,** one for each provider. They may still be valid, and Agenity does not use them. In the Keychain of macOS (account `chepherd`) or the Secret Service of Linux (attribute `service` = `chepherd`) delete every entry whose name begins with `chepherd.` and ends with `.secret`. Without these two the keys are in `~/.config/chepherd/credentials.json`. Delete that file, and `~/.config/chepherd/providers.json`.
- **The service `chepherd-daemon`,** if you copied it from `docs/systemd`. It starts the old background program. Run `systemctl --user disable --now chepherd-daemon`, then delete `~/.config/systemd/user/chepherd-daemon.service`.
- Files that nothing reads any more: `~/.config/chepherd/state.json` and the folder `~/.local/state/chepherd-shadow`.

### Security

- **Each agent has a credential of its own, and your sign-in token goes to no agent any more.** Until now every agent got your token, in its environment and in its settings. With it an agent could do all that you can do in the dashboard, and it could act under the name of another agent. Now each start of an agent makes a new credential. It opens the tools for agents and nothing else, and it ends with the agent. Agenity knows from it which agent calls. Whatever name an agent sends, its messages, events, notes and reviews stand under its own.
  - The first start of this version replaces your token, because the settings files of earlier agents still hold the old one. The new one is in the same file, `auth.printed` in the state folder, and stays the same from then on. The start says so and names the file. Give the new one also to your own programs that use Agenity.
  - When Agenity cannot write that file, for example because it is mounted read-only, the old token goes on working, and each start says what to do. A token that you put into a new state folder before the first start stays.
  - A script that used an agent's `CHEPHERD_TOKEN` for the web API on the dashboard's port gets 401 now. Give such a script your own token, if it may do all that you can do.
  - With `AGENITY_AUTH_MODE=none`, whoever reached the port for the agents' tools (9090) could use them. Now only the agents can, and programs of your own cannot use that port in this mode. **The port of the dashboard answers everybody in this mode, as before, and an agent can reach it: there it can do all that you can do, without a credential.** What you put in front of Agenity has to keep everybody else off that port.
  - A Claude Code that you start yourself in the folder of an agent could use Agenity's tools in the name of that agent. Now it only warns that the variable `CHEPHERD_TOKEN` is missing. Without podman or docker Agenity's entry is also in the settings of Gemini, Qwen, opencode and Copilot in your home. When you start one of these yourself, it gets 401 from Agenity.
  - An agent cannot start another one with the name `operator` or `human`, or with a name that looks like one of them. These stand for you.
  - This separates agents that run in containers, but those that share a folder can still get at each other through its files. Without podman or docker an agent is the same user as you and can still read your token where Agenity keeps it; the README says what that means.
  - An earlier version gives your token to its agents again. If you go back to one and later update once more, Agenity finds the token in their settings and replaces it again.
- **With podman or docker, an agent no longer gets the address of another model server from your shell without its key.** Claude Code sends to the address in `ANTHROPIC_BASE_URL` whatever it can sign in with. When the shell in which you start Agenity had that address without `ANTHROPIC_AUTH_TOKEN`, that was your sign-in for claude.ai, also with `ANTHROPIC_API_KEY` beside it: Claude Code asks whether it may use such a key, and Agenity answered no.
  - With podman or docker an agent gets such an address only together with its key, see "Changed". A Claude Code agent does not get one from the dashboard either when its key is not stored there too.
  - When your shell has `ANTHROPIC_BASE_URL` and `ANTHROPIC_API_KEY`, and no `ANTHROPIC_AUTH_TOKEN`, Agenity answers yes now, and the key goes to that server (with podman or docker only when you name both in `AGENITY_AGENT_ENV`). In a container Agenity gives its answer at every start of the agent, also when you have given another one there. For a server of Anthropic, `anthropic.com` and all names below it, it goes on answering no.
  - Claude Code asks once and keeps the answer in `~/.claude.json`. Without podman or docker that is your own file. After a yes, every Claude Code on your account that has `ANTHROPIC_API_KEY` uses it, also an agent, and also beside `ANTHROPIC_AUTH_TOKEN`: at Anthropic, where each use costs money, and for a server that you store in the dashboard later. After a no from an earlier version it does not ask again, and your sign-in still goes to that server. To avoid both, set `ANTHROPIC_AUTH_TOKEN` to the key of the server and take `ANTHROPIC_API_KEY` out of your shell.
  - Without podman or docker the agents get your variables as they are. With the address alone Claude Code still sends your sign-in there, as it does when you start it yourself. The start says so now.
- **Another website can no longer start agents or type into their terminals through your browser.** With `AGENITY_AUTH_MODE=none`, a page from somewhere else that was open in your browser could start agents and type into their terminals. So could another application on a neighbouring subdomain behind the same sign-in gate. Now such a page can start nothing and open no terminal, and no other page can show the dashboard inside itself. With the sign-in token, the default, only a page on another port or subdomain beside Agenity could do something, and only while you clicked and typed in it. For scripts, runners and other programs this check changes nothing.
  - **A proxy in front of Agenity must pass on the address that is in the browser,** in the header `Host` or `X-Forwarded-Host`. Many do so by themselves, also oauth2-proxy, unless it runs with `--pass-host-header=false`. nginx needs `proxy_set_header Host $http_host;`. Otherwise the terminals in the dashboard stay closed, and the output of `agenity run` says why.
  - **With `none`, open the dashboard over https,** also behind a sign-in gate or in a tailnet. Over plain http it works at `localhost`, at an IP address, and at a name without a dot or one that ends in `.local`, `.lan`, `.internal`, `.home.arpa` or `.test`. At any other name, such as the full name of a machine in a tailnet, it opens no terminal and starts nothing, and the output of `agenity run` says so. Where you have no https, open the IP address, or use the sign-in token instead of `none`.
  - A page of your own at another address can no longer open a terminal of Agenity from the browser or show the dashboard in a frame, also not with the token. A link to the dashboard works.
  - Use `none` only behind a sign-in gate, also on your own machine. This check does not replace a sign-in.
- **The image of Agenity is based on AlmaLinux 9** instead of Ubuntu 22.04. Its makers repair podman, which starts the agents, until May 2032. The image of the agents stays as it is.

### Fixed

- **`agenity run` works with podman and Docker without `scripts/start.sh`.** Whoever installed Agenity and started it with `agenity run` got no agent when podman or Docker was there with the agent image: the containers were to share the network of a container named `chepherd`, which only `scripts/start.sh` makes. Now they start and have Agenity's tools, and nothing has to be set.
  - On Linux an agent gets the network that podman or Docker gives to every container. Agenity's tools come to it through a file, `tools/mounted/tools.sock` in the state folder. They ask for the agent's credential there too.
  - On a Mac, and with Docker Desktop, containers run in a virtual machine. An agent looks for the tools there under the name that containers have for your machine. This has not been tried yet with real containers.
  - With SELinux, as on Fedora, an agent could not use what is mounted into its container. The containers of agents run without SELinux's labels now (`--security-opt label=disable`); your files keep theirs. So SELinux no longer separates an agent from your files if it breaks out of its container.
  - `CHEPHERD_CONTAINER_NETWORK` and `CHEPHERD_MCP_URL` mean what they did. If you set them only to get this to work, you can remove them.
  - A process in the container leads to the tools. When it ends and the agent goes on, the dashboard says so at the agent. When several agents share the network of one container that you named in `CHEPHERD_CONTAINER_NETWORK`, only the first has such a process: when that agent ends, restart the others. When another program has its port, the agent ends and says so.
  - When it cannot work, the start of an agent says what to do, and so does the terminal: when no socket can be made in the state folder, when Docker does not have the agent image, when Docker runs without root (rootless), where an agent cannot write into its own home, and when Docker runs its containers on another machine.
- With Claude Code in another folder than `/usr/bin` on your machine, as its own installer puts it into `~/.local/bin`, no Claude agent started in a container: Agenity looked for the program in that folder there too. It takes the one in the image now, for every agent and for the sign-in.
- **With podman and Agenity directly on the machine, an agent got its briefing only at its first start.** It never learned of an agent that joined its team later, nor of new instructions after a restart. The settings of Gemini, Qwen, opencode and Copilot agents were not renewed either, nor was a Claude sign-in that was about to end, and the dashboard did not show the model. Podman had given the agent's home to a user of its own, and Agenity could not write there. Now an agent in a container works with your user number (`id -u`), as with Docker.
  - So if an agent broke out of its container, it could reach your files. Before, with podman, it had a number that owns nothing.
  - An agent can write in a folder of yours that you start it in. With podman it could only read there. What it leaves there, as a script, a Git hook or a setting in `.git/config`, runs with your rights when you use it on your machine.
  - Podman makes a copy of the agent image for your user when the first agent starts, once for each image. That takes about half a minute, longer on a slow disk, and as much room as the image has, about 4 GB. The terminal says so before it begins, and the dashboard when it takes a while.
  - What agents of an earlier version left in the state folder belongs to you after the first start of this version.
  - With `scripts/start.sh`, on a Mac, and as root nothing changes.
- With Docker, a Claude sign-in that was about to end was never renewed in a running agent, because Agenity asked podman to do it.
- When Agenity runs as root, no agent started: with Docker it could not write into its own home, with podman it could not reach what lies in `/root`, as Agenity's state folder does. The start of an agent says now what to do: start Agenity as another user.
- When only Docker had the agent image and podman was installed too, Agenity took podman, and no agent started. It takes Docker now.
- The built-in sandbox of the launch page did not work after `agenity run` with podman or Docker. It is a plain Git repository there now, as without containers, whatever `CHEPHERD_CONTAINER_NETWORK` says. With `scripts/start.sh` it stays on the Git server that Agenity brings.
- With Docker, no agent started when your user does not have the number 1000 (`id -u`), because the agent could not write into its own home. It works with your number now, except when you are root. The number has a name in the container, so git over ssh works there too.
- `install.sh` left a program that only you can run when your `umask` is strict. With podman as root no agent could use it.
- `scripts/stop.sh` said "chepherd was not running" and left Agenity running while agents ran, and `scripts/start.sh` could not replace it then. So an update did nothing. Both end the agents first now. A container of your own that uses the network of Agenity's container has to go too, because podman asks for it; the scripts name what they removed. When podman itself does not work, they say so. To stop an older version, use the `scripts/stop.sh` of this one.
- A restart of an agent kept neither its access to git nor the arguments it was started with. A change of its briefing or model since the start is kept now too. As before, a restarted agent begins a new conversation.
- A handoff did not work from the dashboard: Agenity did not know which conversation the agent had, unless somebody set its ID by hand. It also looked for it in the wrong folder when the agents run in containers. Now the target goes on with the conversation of the source, and keeps its own model and briefing. The source is stopped before the target starts, neither can be renamed in between, and when the container of the source cannot be stopped, the answer, the target and the list of events say so.
- When somebody joined or left a team, Agenity replaced its text (Canon in the dashboard), also one that you had written. Yours stays now, and you keep the list of members in it up to date yourself. To get Agenity's own text again, save an empty one; it is written at the next such change.
- A team that got the name of a renamed or deleted one could get its text too. Now each has its own. When you delete a team, the text that you wrote for it stays in the state folder, under a name with `.until-` and the date; a file that you chose stays as it is. A team whose deletion cannot be saved stays, with its text, and Agenity says so.
- `join_team` did not take over the briefing (`brief_override`) that an agent sent with it, and neither did `POST /api/v1/memberships` under that name.
- With podman or docker, an agent whose container needed more than two seconds to start was reported as failed, for example on a busy machine. Agenity looks for up to 20 seconds now while podman or docker is still at it.
- An open terminal in the dashboard could stay on the old screen after a restart of its agent, and what you typed there went nowhere until you loaded the page again. It connects to the restarted agent now, and to one that came back.
- `agenity rc enable` keeps what a person wrote into the settings: the `bastion_id`, with `--signaling-self` the relay, and the `auth_token` as long as the relay stays the same. A comment behind a value in quotes no longer becomes part of the value.
- With `AGENITY_AUTH_MODE=none` the dashboard asked for a token although there is none, and sent what you typed there in its addresses. Now it asks for none there, keeps and sends none, and does not offer "Sign out". When the gate ends the session, the page says so. The dashboard asks `/healthz` first now: a proxy in front has to pass that path on, besides `/app/`, `/_astro/` and `/api`.
- On rare occasions an agent did not start, with `operation not permitted` or `/dev/pts/0: no such file or directory`, or it shared the terminal of another agent. The library that opens the terminals had taken terminal 0 instead of the new one; Agenity uses its corrected version now.

### Added

- **The agents come back after a restart** ([#769](https://github.com/agenity-org/agenity/issues/769)). Until now a restart of Agenity ended them all. Now it does not matter whether Agenity is stopped, killed, or replaced by a new container on the same state folder: at its next start every agent that ran comes back by itself. So does one that had crashed and that nobody stopped, however long ago that was.
  - It has the same name, folder, briefing, model and access to git. The teams are as you left them, also one without members: how you arranged each, for example as a mesh, and who is in it, with which role and briefing. Only a supervising agent that was given further teams looks after its own alone. Claude Code goes on with its conversation, also with one that you began in it with `/clear` (unless its settings switch all hooks off). A model that you picked with `/model` is not kept. Other programs begin a new one; so does a Claude Code that nobody had written to yet, or whose conversation is not found. The dashboard says when one began anew.
  - It runs on the same Claude account. When that one was removed, or has expired and cannot be renewed, it runs on another one, and the dashboard names both.
  - The restart itself costs next to nothing, except for an agent with a schedule (see the next point): Agenity sends an agent that came back no message before a person or another agent writes to it. That includes a supervising agent; when it had made rounds, they go on with the first message. Claude Code itself asks its model one word ("quota", for an answer of one token) at every start, as it does without Agenity.
  - What an agent was working on when Agenity ended stops; write to it to go on. A schedule that it has in Claude Code, as with `/loop 5m`, goes on by itself, also when the agent had crashed days ago: then the agent works, and sends its whole conversation to its model each time, without anybody writing to it. When you do not want that, stop the agent.
  - **The first message to such an agent can cost much.** With it, Claude Code sends the whole conversation from before to its model again, and after a long pause that counts in full. When a conversation is long and old, Claude Code can ask first whether to go on from a summary. Agenity switches that question off for the agents that it starts again and for the target of a handoff: only a person can answer it, and until then the agent does nothing and messages to it wait. `/compact` makes the summary when you want one; that sends the whole conversation too, and only the messages after it cost less. To begin a new conversation instead, restart the agent in the dashboard. An agent for which you pick the conversation yourself can still ask: with `resume_uuid`, with "Resurrect a team", or with a template that takes the latest session. Newer versions of Claude Code have a second question, "Resume this conversation?", which did not come up in our trials. Agenity answers neither of them: if you see one in the terminal of an agent, answer it there.
  - An agent that you had stopped stays away, and so does one that ended by itself without an error, as with `/exit`. When a stop cannot be saved, for example because the disk is full, Agenity says so. The agent then stays in the list, and you can remove it once more.
  - They start one after another, and only while there is memory for one more (350 MiB). One that ends early or cannot be started is tried again after a pause, three times in all. When there is no working Claude account it waits until there is one. An agent that does not run is in the list with the reason and the time of the next try, and you can start or remove it there. Over the web API that is `POST /api/v1/sessions/<name>/start` and `DELETE /api/v1/sessions/<name>`. So a restart no longer empties the list. The default shepherd comes back too, also when the next start does not ask for it.
  - An agent that ends Agenity each time it starts is given up after the third time. One that is there each time Agenity is told to stop within two minutes is given up after the tenth.
  - `agenity run --agents-come-back=false`, or `AGENITY_AGENTS_COME_BACK=false`, switches it off. `scripts/start.sh` passes the variable on; in `compose.yaml` you have to add it, and the chart in `deploy/chart` has no place for it. The agents are still in the list, and you can start each one. A new agent with the name of a listed one takes its place as soon as it runs. When you switch it on again later, all that are in the list then start.
  - The tokens for git are not stored for this; they are looked up at each start. Of the arguments that somebody gave an agent over the web API (`agent_args`), Agenity stores only flags of Claude Code that are not meant for a key or a task, such as `--effort high`. An agent that was started with any other argument is shown and not started. The values of these flags, its name and its briefing are stored as you typed them, so put no key there.
  - Agents that ran before the update to this version do not come back at its first start. Going back to the version before works; there no agent comes back. When you update again after that, everybody comes back who ran when you went back, also an agent that you stopped in between.

### Changed

- **`scripts/start.sh` needs podman 4.0 or newer on your machine**, because the podman in the image does not talk to an older one. Ubuntu 22.04 has 3.4.4; Ubuntu has a newer one from 24.04 on. With an older one Agenity runs without its image, and your agents still run in containers. Install it with the installer (see the README); it has to be a version after 0.9.9, which `agenity version` says. Then run in your clone `git pull`, `scripts/stop.sh` (the one of 0.9.9 leaves Agenity running while agents run) and `agenity run --listen 127.0.0.1:8083 --state-dir ~/.local/state/chepherd --cwd ~/repos`. Your sign-in token, accounts and settings are in that folder; without `--state-dir` you begin with an empty one. Agenity stays in the foreground then. With `nohup` in front it goes on when you close the terminal. What your agents made in `~/repos` until then belongs to a number that podman gave them, and the agents cannot change it now. `podman unshare chown -hR 0:0 ~/repos/<repository>` makes it yours.
- `scripts/start.sh` asks first whether the image works on your machine, whether the dashboard is built and whether the ports are free. When something is wrong, it says what and leaves the Agenity that runs as it is. You can call it from any folder.
- On Intel and AMD the image needs a processor with x86-64-v2, which most have since 2009. A virtual machine can be set to an older one.
- If you build an image of your own on top of this one: `microdnf` takes the place of `apt-get`.
- With podman or docker, an agent no longer gets every variable of the shell in which you start `agenity run`; the key of a cloud account could be among them. It gets the language, the time zone, the proxy, the names of the models, and the switches against telemetry of Claude Code. It gets the address of a model server only when the key for it is set too:

  | Address | Its key |
  |---|---|
  | `ANTHROPIC_BASE_URL` | `ANTHROPIC_AUTH_TOKEN` |
  | `OPENAI_BASE_URL`, `OPENAI_API_BASE` | `OPENAI_API_KEY` |
  | `GOOGLE_GEMINI_BASE_URL` | `GEMINI_API_KEY` |
  | `LLM_BASE_URL` | `LLM_API_KEY` |
  | `CLAUDE_CODE_USE_BEDROCK` | `AWS_BEARER_TOKEN_BEDROCK` |

  **When your agents need another variable, name it:** `AGENITY_AGENT_ENV=NAME,NAME agenity run`. That includes a key without an address, such as `GROQ_API_KEY` (or store it in the dashboard), and an address without a key, because the server needs none. When the key of a server is stored in the dashboard, store the address there too. The key for `ANTHROPIC_BASE_URL` needs the name `ANTHROPIC_AUTH_TOKEN` there, because Claude Code never gets an Anthropic API key from the dashboard. The start names the variables for models and the tokens for git that your agents do not get, and the names in `AGENITY_AGENT_ENV` that do nothing. With `scripts/start.sh` and `compose.yaml` Agenity runs in a container itself and never had your shell's variables; the README says how to give the agents one there.
- Without podman or docker the agents get those variables as before, but no secret of Agenity's own, such as the password of its relay.
- One Agenity works with a state folder. A second one on the same folder ends at once and names the folder: it would start every agent once more.
- A start with the conversation of another agent (`resume_uuid`) is refused, and the answer names that agent. Hand the conversation over instead. Agenity cannot prevent that an agent picks the conversation of another one by itself, with `--continue` or `/resume`.
- A team cannot be deleted while an agent of it may still come back. Remove the agent first.
- An agent that you stop leaves its teams. When you start one again, add it to its teams.
- An agent has one role in its own team. The list of agents, its briefing and its team name the same role. An agent that you take out of its own team is a worker.
- An agent from a template starts with a briefing for the role that the template names. Until now reviewers, testers and orchestrators got the one of a worker.
- A template whose `token_budget_usd` or `discipline_weight` is no number, or an infinite one, is not listed, and starting it by the name of its file says what is wrong. Until now most such values counted as none.
- Teams stay until you delete them. A template that you start on a team that exists keeps how that team is arranged; until now a restart of Agenity had made it forget the team.
- `agenity` without a word prints the help. It opened a terminal page that said NOT RUNNING, also while Agenity was running.
- `agenity doctor` starts a container for a moment and says whether agents in containers reach Agenity's tools. With podman it first makes the copy of the agent image, if there is none yet.
- `agenity doctor` no longer asks for `tmux` and `gh`; Agenity runs neither. It finds the service that `agenity init` left behind and says how to remove it.
- `agenity rc enable` needs `--relay`: there is no default relay any more. Run one of your own and give its address; [`relay/README.md`](relay/README.md) says how, and which tokens it takes. Settings that an earlier version wrote with the default count as settings without a relay: `agenity rc status` then says what to give and ends with 1. With `--signaling-self` no relay is needed. The daemon does not connect to a relay yet, and `agenity rc` now says so.
- The help and the documents name today's addresses: [agenity.org](https://agenity.org) and [github.com/agenity-org](https://github.com/agenity-org).
- README and the notes of the Helm chart say that on Kubernetes no agent starts by default, and what works there.
- The Helm chart gives the daemon's Pod no rights in the cluster any more: `rbac.agentSpawn` is `false` by default. With `true` the Pod may read, change and delete the Secrets of its namespace and create Pods there. Nothing in Agenity needs that, and agents that run in the same Pod could use it. An upgrade with `--reuse-values` keeps the old `true`; add `--set rbac.agentSpawn=false`.

### Removed

- The commands `dashboard`, `new`, `init`, `live` and `status`. They belonged to the first Agenity, which watched Claude Code sessions in tmux and is gone since 0.9.2. Use `agenity run`: it starts Agenity and says where the dashboard is, and there you start agents and see what they do. For a service like the one `init` wrote, take `scripts/systemd/chepherd.service`; its first lines say how to install it.
- The command `setup`. It asked for a key that no agent got. Add accounts and keys in the dashboard, under Settings ▸ Accounts.
- `docs/systemd/chepherd-daemon.service`, the service of the old background program.
- The code for agents in pods of their own on Kubernetes. Nothing in Agenity used it ([#653](https://github.com/agenity-org/agenity/issues/653)), and the texts of the Helm chart no longer promise it.

## [0.9.9] — 2026-12-24

**What to do:** update Agenity. If you connect machines through a hub (`--hub-url`), update all of them, and the hub; an old and a new one still work together. On a Mac you need macOS 13 now.

### Security

- **Libraries with known faults are replaced.** The scan of the published image named 32 faults, high or critical, in libraries of the program and in Go itself. None of them is left in the program. Of the faults in libraries that the program can reach, most lie in the encryption of the link between machines that a hub connects. One is critical there: whoever can redirect the connection and knows the certificate of the other machine could pose as that machine.
- Agenity is built with Go 1.27. Go 1.25, which built 0.9.8, gets no repairs any more. Among its known faults are some with which others can slow down a web server.
- The note of each published image said that the scan had found nothing, also when it had found something. It says now what was found, and a check asks every morning whether a new fault is known.

### Changed

- **Agenity needs macOS 13 or newer**, because Go 1.27 does. On an older one the installer stops before it replaces anything; 0.9.8 is the last version for macOS 12.
- To build Agenity yourself, an older Go still does: it fetches 1.27.5 by itself. Only when you forbid that (`GOTOOLCHAIN=local`) it has to be 1.26 or newer.

## [0.9.8] — 2026-12-24

**What to do:** update Agenity; a new agent image alone does not help. Then build the agent image again (`make agent-image`): agents start with the old one too, but only with a new one they keep their settings. `agenity doctor` says whether your image is an old one.

### Security

- With `install.sh` in the root of the repository the log could be read by other people on the machine, unless your home is closed to them, and the first start writes the sign-in token into it. The log and its folder are now for you only; run the installer again. If others could read it, replace the token: delete `~/.local/state/chepherd/auth.printed` and restart Agenity.

### Fixed

- **Each new agent ended after a second or two with today's Claude Code.** In the newer versions (seen with 2.1.357) the question whether to trust the folder has "No, exit" marked at first, and Agenity pressed Enter there without looking. This concerns every way to run agents, and with podman or docker everybody whose agent image was built lately, because the image took the newest Claude Code of that day.
  - With podman or docker the question no longer comes: each agent is told that its own folder is trusted, and no other one.
  - Where Claude Code still asks something, Agenity reads the screen, marks the answer and presses Enter only when that answer is marked. It does so for every agent, also for one that another agent started or that was restarted; there a person had to answer before. When it does not know the answer it presses nothing, and the log says that you have to answer in the agent's terminal. One such question also comes with podman and docker: when a `CLAUDE.md` in the folder imports a file from outside it.
  - A message from Agenity, from you or from another agent waits until the agent has started. Its Enter could answer the open question, for example when the start took more than 12 seconds.
- With podman or docker, Claude Code asked every agent to sign in although it had a working account, when nobody had used Claude Code on that machine before. Agenity took the note that the first run is done from your own `~/.claude.json`, and without that file the agents got none.
- With podman or docker, an agent lost its own Claude Code settings at each start, for example a tool server that it had added with `claude mcp add --scope user`. They stay now.
- Connecting a Claude account in the dashboard gave an address that did not work with Claude Code 2.1.357.
- Connecting an account from a daemon that was started in the terminal of VS Code, without podman or docker, answered "Yes" to Claude Code's offer to change the settings of your editor. It says "No, maybe later" now.
- Agents that run without containers had none of Agenity's tools: they could not see or message each other, hand work over or start another agent. Their settings named an address that exists only inside a container of podman or docker. This was so on a machine without both. Such agents now get the address on which the daemon listens.
- With a Claude Code that shows the long address to sign in, 2.1.185 for example, one in three sign-ins from the dashboard got an address that was cut in the middle. The address is whole now.
- Whoever stopped or restarted an agent within two seconds of its start could be told that its container had failed to start. That no longer happens.
- `agenity run` in a terminal showed nothing after its first lines, and neither Ctrl-C nor SIGTERM ended it. It now says where the dashboard is, which file holds the sign-in token and how to stop it, and stays in the foreground. Ctrl-C ends it and its agents, and so does closing the terminal. When the output goes to another program and that one ends, as in `agenity run | tee log`, Agenity ends within 30 seconds, and no agent stays behind.
- **The dashboard is part of the program.** After an installation with Homebrew, the install script or an archive of a release, `agenity run` sent you to an address that answered 404, because the dashboard was not there. Now you open the address and see it, with nothing to build. `--web-dir` still serves the one in a folder instead. A program without a dashboard, for example from `go install`, says so and prints the commands that build it.
- `install.sh` in the root of the repository built the dashboard and did not give it to the service and the start script, so their address answered 404 too. Now it builds a program that contains it. It names the dashboard only when it answers, and stops with a message when another Agenity or another program holds the port. It ends only what it started itself: an Agenity, and the development server of older versions on port 4321. An Agenity with another data folder goes on. Paths with a space work in the service too.
- `chepherd-start`, the start script of that installer, emptied the log of an Agenity that was running and said that it had started one. It now starts nothing then, and says so.
- The browser asks for new pages after an update. Before, it could show old ones, above all after a step back to an older version. It still does so once, after the update to this version: reload the page then.
- A folder of the dashboard without a page, for example `/_astro/`, showed a list of its files. It no longer does, and a missing file in `/_astro/` answers 404 instead of the first page.

### Added

- `agenity version` says whether the program contains the dashboard.
- The archives and the image hold `THIRD_PARTY_NOTICES`, the licences of the Go modules and npm packages that Agenity contains.

### Changed

- The agent image has a fixed version of Claude Code, 2.1.357. It took the newest one before, whatever `CLAUDE_VERSION` said.
- Every agent has the same terminal, the one of the dashboard (`TERM=xterm-256color`), wherever you start Agenity. The variables that name your own terminal, such as `TERM_PROGRAM` and `TMUX`, no longer reach the agents.

### Removed

- The terminal page of `agenity run`, which never appeared. The dashboard does what it was meant for. `--headless` switched it off; it is still accepted and changes nothing.

## [0.9.7] — 2026-12-24

### Fixed

- Every start of an agent made a code graph of the folder it worked in, also when that was no repository. Three agents without a folder read your whole home at the same time, and that took every processor for up to 90 seconds. Now there is a graph only in a git repository, and never of your home. Agents that start in one folder share it, one graph is made at a time, and it is made again only when a file changed. A folder with more than 20,000 files gets none. One that takes longer than 90 seconds gets none either, and is tried again only when a file changed. An agent that has none is told why. The graph also grew with every start of an agent, even when no file had changed, and kept calls that were gone from the code. It no longer does.

### Security

- **Agenity followed links that an agent had put into its folders.** This is so from 0.9.0 to 0.9.6, with podman and docker. An agent could use such a link to have files outside its container read or overwritten, with the rights of the person who runs Agenity: files of that person, the daemon's token and the stored keys. Now:
  - A link in a folder of an agent counts only when it leads to a place in the same folder. Otherwise the agent starts without that file, and an event or the log names it. Your own links in other places work as before, and so do all links when agents run without containers. If an agent has worked in your home, a link in it that leads out no longer works for Agenity. Name the folder that it leads to.
  - The daemon runs no git in a folder where an agent works. It reads the branch and the address itself, and makes a clone in a folder of its own before it puts it in its place. The API refuses to set up git in a folder of an agent.
  - Templates of teams are not read from a folder where an agent works, and no longer from `~/repos/chepherd/catalog`. Put your own into `catalog/` in Agenity's data folder.
  - A very large file of an agent no longer takes the memory of the whole daemon. A handoff refuses a conversation above 512 MiB, before it stops anybody.
  - If Agenity's data folder lies behind a link, also when only `~/.local` is one, no agent starts in the folder where that link lies, for example your home. Name the real folder with `--state-dir`.
  - The code graph is made from a copy of the files and lies in Agenity's own data. The folder `graphify-out/` that older versions left in your repositories can be deleted.

  If an agent of yours worked on something that you do not trust, replace the daemon's token and the stored keys; the end of the first security entry of 0.9.6 says how.

## [0.9.6] — 2026-12-24

### Changed

- The agents' tools are called `agenity.<tool>`, and their server is `agenity` in every agent's settings. `chepherd.<tool>` still works. The folders keep their names for now.
- The line that tells an agent about a message is `[agenity-knock …]`. `lean-coder` and `tool-coder` still get `[chepherd-knock …]`, so an agent image of 0.9.5 keeps working; see `docs/adr/0001`.
- The program's own help and messages say Agenity and name the command `agenity`. `chepherd` still works.
- **The daemon stops when it cannot check who calls.** This is so for `CHEPHERD_AUTH_MODE=oidc`, which was never built, also when `CHEPHERD_PROFILE=enterprise` chooses it; for an unknown word; and when the secret that signs the token cannot be read. It used to print a warning and leave the API and the agents' tool server open to everyone who could reach them. It also stops when the token itself cannot be read or saved. With a sign-in gate in front, set `CHEPHERD_AUTH_MODE=none`; without one, set `local`.
- `CHEPHERD_AUTH_MODE=none` is a mode of its own: nothing is checked, for a daemon behind a sign-in gate. The start warns about it.
- The tool server asks for the token from its first moment, and with `--listen ""` too. At each start it was open until the token was set, for up to 30 seconds with a hub that did not answer, and with `--listen ""` it stayed open.
- The header of the dashboard shows the version of the program that runs, and `/healthz` tells it. It said 0.9.4 whatever the version was.

### Added

- `agenity.list_reviews`: an agent can read the reviews that a council recorded for a worker.

### Fixed

- The agent cards linked to `chepherd.org`, which answers nothing.
- A program built without a version said 0.2.0-rc3. It now says the version Go recorded, or `dev`.
- Hints named things that do not exist: `run --unmonitored`, `init --labels-only`, `shadow`. The help of `run` said that a supervising agent starts by default.
- Agents were told to call `list_sessions`, `spawn_session` and `list_reviews`, and none of them existed. The first two now name the real tools.
- With docker, an agent got the daemon's `HOME` and `TERM`. It now gets `/home/agent` and `xterm-256color`, as with podman.
- When several agents called tools at the same time, a call could go on under another agent's name: a message named the wrong sender, `get_task` refused the recipient, and an agent could stop a session with another agent's role. Each call now keeps the name of the agent that made it.
- A `vault.key` that was missing or not 32 bytes long was replaced without a message, and all stored credentials were lost. No key file is overwritten any more. With credentials stored, the vault now stays closed, the start says why and what to do, and both files stay as they are. To return to old files later, move the present two away first: old files put back over them destroy what was stored since. With nothing stored, a key file of the wrong size gets a new name, which the start prints, and a new key is made.
- A `vault.key` of another vault opened, and new credentials were stored with it beside the old ones. A key that opens none of the stored credentials now leaves the vault closed. When it opens some, the start names the others.
- A crash while `vault.json` or `vault.key` was written could leave half a file. Each is now written beside its place and put there in one step. `vault.json` is still written in place where it cannot be replaced: when it is a mount of its own, or its folder refuses new files.
- The start said that the sign-in token lasts 30 days. It does not expire, and the start now says how to replace it.
- The help of `--mcp-listen` named the default `0.0.0.0:9090`. It is `127.0.0.1:9090`.
- With containers, an agent keeps the Claude account that was picked for it, also over a restart. Before, the machine's own sign-in took its place when it lived longer, and the renewal in the background could move an agent to the newest account. A picked account gives way only when it is dead: deleted, expired with no way to renew it, or expired and the service that renews it says that its token is no longer valid (`invalid_grant`). One that cannot be read counts as deleted or expired: an entry the vault cannot decrypt, or the machine's own sign-in file while it is being written. The agent changes at its next start, not before; it then runs on the newest account that works or on the machine's sign-in, and the log names both ([#765](https://github.com/agenity-org/agenity/issues/765)).
- A restart, a handoff and the replacement of a shepherd choose the account before they stop anybody. When the picked account has expired and the service that renews it says nothing about its token (no connection, an error of its own, the page of a proxy), or when the account is dead and no other one works, the call returns the error and the agents keep running as they were. A shepherd is tried again every five minutes. An account that is dead without the service ever saying so is refused at every start, also after a new sign-in, until you remove it under Settings, Accounts & Providers; the error says so.
- Pressing Restart or Handoff again while the first one was still at work could hang the whole daemon or leave two agents with one name. The second one now returns at once with an error that says so, and so does a Stop while the new session is being started; a Stop before that still stops the agent for good.
- The terminal dashboard logged `unpause` after a pause and `pause` after an unpause.
- Without containers all agents share the machine's sign-in, as before; the log and the dashboard no longer say that the picked account is used.
- A sign-in on the machine during a renewal is no longer overwritten, and the log says when a renewed sign-in could not be stored in the vault.
- Without a container program, "Built-in" as the place for the code could not launch: it needed podman for Gitea. It now makes a plain git repository in the state folder, without the network. With containers it is Gitea as before, and that still needs podman ([#770](https://github.com/agenity-org/agenity/issues/770)).
- The steps for starting a team can be read in the light theme too. They had dark text on black.
- Connecting a Claude account no longer leaves an agent `oauth-capture-…` behind. The helper for it is not an agent any more: it is in no list, takes no pane, and nothing that you type in a terminal reaches it. It ends when you close the steps or the page, when Agenity stops, and after ten minutes in which nobody asked for it.
- The steps for starting a team kept choices that no longer fitted. After a change from Trio to Solo three agents started. After a change from GitHub to Built-in the repo from GitHub was used, as long as the new name was not valid. An agent whose type or model was changed kept its old account. Now a change resets what depends on it.
- Gemini, Qwen and Copilot agents could not be launched without an account, although the step before says that they need none when you signed in on the host. When you leave the account out there, it stays out when you go back a step.
- The last step of the wizard cut off the reason why an agent did not start, and with it what to do.
- After a reload the pane with the focus showed the oldest agent, also when you had put another one there.
- Saving a key broke off a sign-in to Claude that was open beside it.
- A saved team started, or tried to, although its folder could not be made. Now none of its agents starts, and the answer says why.
- Errors on the page when a terminal pane was opened or closed or when only a supervising agent ran, and two connections of one pane after a change of the theme.
- On a phone the panes stand one above the other. The second one was cut off at the right edge.
- In a repository that Agenity made or cloned, `.mcp.json` and `graphify-out/` showed up as new files, so an agent could commit them. Git now leaves them out there. In a folder of your own nothing changes: add them to its `.gitignore` if you want the same.
- With podman and Agenity directly on the machine, only the first agent started in a repository cloned from GitHub or another git server. A second one, or the first one again, ended with `fork/exec …/podman: permission denied`. They start now, and the dashboard goes on showing the branch and the link of the repository.
- An agent can fetch from and push to a repository that was cloned with a stored token. It had the token only as `GITHUB_TOKEN` and the like, which git does not read. In such a clone git now uses the account that is stored for the git server, not one of your machine. Only agents get it: in your own terminal git finds no login there.
- With podman, agents could write in a cloned repository only when the state folder ended in `/state/chepherd`, so not with the one that Agenity takes by itself (`~/.local/state/chepherd-v05`). Every `--state-dir` works now.

### Security

- **An agent could get out of its container through the tools that Agenity gives it.** This is so from 0.9.0 to 0.9.5, with podman and docker. It could read and overwrite files of the person who runs Agenity, among them the daemon's token and the stored keys, and it could start another agent in any folder of the machine. Now:
  - The text of a team that an agent makes always lies in Agenity's own folder. Only a person can choose another file for it, and a link that leads out of that file's folder is not followed.
  - An agent can start another one in its own folder, in a repository that Agenity cloned, and in a folder that a person allowed, or below it. Anywhere else the start is refused, and the answer says so. There are two ways to allow a folder. Start Agenity with `--cwd` and the folder, as `scripts/start.sh` and `compose.yaml` do for the folder of your repositories. Or start an agent there once, with `POST /api/v1/sessions` and the folder as `cwd`; Agenity remembers these from this version on. An agent that is started in an allowed folder, or below it, gets the whole folder and can change everything in it.
  - Your home, a folder that holds it, and one that holds Agenity's own data cannot be allowed in this way. `install.sh` starts Agenity with your home as `--cwd` when you name nothing, and that allows nothing: give it `--cwd` and the folder of your repositories.
  - To take back a folder that Agenity remembers, take it out of the list in `persons-folders.json` in the state folder. It counts from the next start of an agent on. Agents that run there already are not stopped.
  - A container never shows the data of the Agenity that started it. When you start an agent in your home, it works there as before, and sees an empty folder in the place where that data lies, with only its own settings and the cloned repositories in it. An agent that it starts there gets the same whole folder. The data of a second Agenity, or of an older version in another folder, is not hidden: do not start an agent in a folder that holds such data.
  - The name of an agent, a team or a role cannot contain a slash, a backslash, `..` or a control character, begin with a dot or a dash, or be longer than 200 bytes. A saved agent or team with such a name comes back under the nearest name that is allowed and that nobody else has, and the log names both.
  - The HTTP API checks the names in its addresses too.

  If an agent of yours worked on something that you do not trust, replace the daemon's token and the stored keys; steps 2 and 3 of the entry about the machine's process list say how. **In step 3 delete `auth.secret` together with `auth.printed`**, otherwise the new token can be worked out from the old file. Replace the keys in your own files too, such as those in `~/.ssh`, and look for changes there that you did not make. Agents that run without containers are all the same user of the machine and can reach the same files. This does not change that.
- **With podman or docker, the keys of the agents could be read in clear in the machine's process list, and in some versions in the daemon's log.** Each variable of an agent was on the command line of `podman run` or `docker run` with its value: every variable stored in Agenity, the git tokens, the daemon's own token, and the whole environment that the daemon was started from. Now only the names are there. Agents that ran without containers are not affected.

  | Version | Process list | Log, at each start of an agent |
  |---|---|---|
  | 0.9.0, 0.9.1, 0.9.2 | yes | no |
  | builds of `main` since 30 May 2026, and the tag v0.9.4, which has no release | yes | yes |
  | 0.9.5 | yes | yes |

  If you used podman or docker with one of them:
  1. Delete the old logs of the daemon: the container's log, the system journal or the file you sent the output to, and copies of them.
  2. Replace every key, token and password that you stored in Agenity, under any name, and every one that was in the environment the daemon was started from: for a model, a git server, a database, a proxy, a cloud and so on. Revoke the old ones where you got them. 0.9.2 also passed the Claude sign-in that the agents used: sign in to that account again.
  3. Replace the daemon's own token: stop the daemon, delete `auth.printed` in its state folder, and start it again. The folder is `~/.local/state/chepherd` with `scripts/start.sh` and `install.sh`, `~/.local/state/chepherd-v08` with `compose.yaml`, otherwise `~/.local/state/chepherd-v05` or your `--state-dir`. The old token stops working. **The daemon prints the new one, so the log of that start holds it:** delete that log too, or keep it as safe as the token. Then start the agents again and sign in to the dashboard with the new token.
- A variable that you store for the agents, such as `PATH`, `DOCKER_HOST` or `HTTPS_PROXY`, reaches the agent and does not change how podman or docker itself runs. A few cannot be passed and are left out, and the log then names them: one that the container sets itself (`HOME`, `TERM`), one whose name ends in `*`, and a shell function (`BASH_FUNC_…`).
- The password of the embedded Gitea was on the command line that makes its account. Gitea now makes the password up itself. An account that is there already keeps its password.
- `chepherd-runner` wrote the arguments of its agent to its log. It now writes how many there are. If one of them was a key, delete the old logs of the runner and replace the key.
- **A password in the address of a repository stood in clear, in every version since 0.9.0.** That is each name with a password, and each token, that you typed in an address (`https://name:password@host/…`, `https://token@host/…`), and with podman or docker the password of the built-in Gitea.

  | Where | Versions |
  |---|---|
  | the process list of the machine; `.git/config` of the clone; the state folder; the dashboard and the API, and so the other agents | all since 0.9.0 |
  | the name of the clone's folder (not for Gitea) | all since 0.9.0 |
  | the daemon's log, at each start of an agent in such a folder | builds of `main` since 30 May 2026, the tag v0.9.4, 0.9.5 |

  Now git gets the password in a variable of the agent, and one that you type is stored encrypted, as the token of that git server. At its start this version does the same with the passwords in the addresses of old clones, and takes them out there. If it cannot store one, it leaves that clone as it is and says so in the log. It does not look into submodules or into a second repository inside a clone.

  The agents in a clone get the login of the git server that it was cloned from, and in an old clone those of the servers that its settings name at the first start of this version. An address at another server that is written there later brings no login. To use one, choose a repository at that server as the agent's repository.

  **Old folders keep their names**, so that no work is lost. If a name holds a password, the log and an event in the dashboard say so at each start of the daemon, with the address of the repository. While agents work in such a folder, its name still shows in the process list, the log and the dashboard. A saved team goes on in its old folder. If you choose the repository again, it is cloned into a new folder, and what was not pushed is only in the old one.

  What to do:
  1. Replace each password and token that you typed in an address, at the git server. Then remove the old one in the settings, under "Accounts & Providers", and connect the git server again with the new one.
  2. For each folder that the log names: start an agent in it and let it push what is not pushed. Then delete the folder, with podman by `podman unshare rm -r <folder>`.
  3. Delete the old logs of the daemon, and copies of them.

  The password of the built-in Gitea stays the same; Agenity cannot replace it yet.

## [0.9.5] — 2026-12-23

Everything since 0.9.2. The tag v0.9.4 exists and has no release.

### Changed

- The product is called **Agenity** in the dashboard, the web pages, the phone apps and the README. The command also answers to `agenity`, and a setting the program reads as `CHEPHERD_X` can be given as `AGENITY_X`; the old names keep working and win when both are set. The scripts and the relay still read only the old names.
- A dashboard port that is taken stops the program with an error. It used to say it was listening.

### Fixed

- Without containers, agents no longer write to `~/.claude/CLAUDE.md` in your home. Settings of other agents there are added to yours, and a file that has to be replaced is copied beside it first.
- Without containers, the sign-in screen no longer reports a failure after a sign-in to Claude that worked.
- Every agent type gets its briefing and skills in a container.
- The tool server no longer answers notifications, and the tool bridge ends when the server is gone.
- The first start on a new machine creates its data folder ([#674](https://github.com/agenity-org/agenity/issues/674)).

### Added

- **Cross-host federation mesh** — independent chepherd parties discover each other via the `chepherd-hub` rendezvous (`/v1/registry/{announce,peers}`) and exchange A2A over hub-relayed WebRTC with zero inbound ports. STUN P2P + TURN relay live at `signal.openova.io` ([#672](https://github.com/agenity-org/agenity/issues/672)). Hub-only peers route through `HubDeliverer` over WebRTC.

### Deprecated

- `chepherd mcp` stdio bridge subcommand ([#479](https://github.com/agenity-org/agenity/issues/479)). Use MCP HTTP transport via `/run/chepherd/mcp.sock` per [V0.9.2-ARCHITECTURE.md](docs/V0.9.2-ARCHITECTURE.md) §22 ([#525](https://github.com/agenity-org/agenity/issues/525)) instead. The subcommand stays functional in v0.9.4 but emits a deprecation warning to stderr on every invocation; suppress via `CHEPHERD_MCP_DEPRECATION_SILENT=1`. Slated for removal in a future release.

## [0.9.2] — 2026-05-29

A2A-compliant runtime: the runner becomes its own process and IS an A2A endpoint.

### Added

- **Persistence abstraction** — `internal/persistence/` with 13 Repository interfaces; SQLite (`modernc.org/sqlite`) + PostgreSQL (`jackc/pgx`) implementations behind `database/sql`, with a backend-equivalence test framework (testcontainers). One-time migration tool from `~/.local/state/chepherd` JSON → Store ([#208](https://github.com/agenity-org/agenity/issues/208)).
- **A2A runner** — `runtime.Runner` interface (Process + Pod variants); A2A agent-card + JSON-RPC routes wired into `cmd/run.go`'s HTTP server. `chepherd.send_to_session` MCP shim now routes through A2A `SendMessage`. A2A `contextId` accepts session ID OR @-name.
- **Spawn credential resolution** — `Runtime.Spawn` propagates `vault.claude-oauth` → `CLAUDE_CODE_OAUTH_TOKEN` for claude-code workers; T+30s liveness gate + walk-script auth preflight ([#218](https://github.com/agenity-org/agenity/issues/218)).
- **End-to-end walk** — in-process regression test (`go test ./internal/e2e/...`) + operator-walk script (`scripts/v092-e2e-walk.sh`) closing epic [#208](https://github.com/agenity-org/agenity/issues/208).

### Changed

- `internal/shepherd` replaces the retired algorithmic-judge loop; `shepherd.Run` tick loop wired via `cmd/run.go`.

### Removed

- Retired the legacy Python-era `cmd/daemon` + `cmd/shadow` CLI verbs and `internal/messagebus`.

## [0.9.1] — 2026-05-28

### Added

- **Runtime TUI polish** — per-pane workspace tabs, `Ctrl+Arrow` pane focus, empty-tab center card picker, right-click cascade, role-logo agent cards, uniform-width member cards ([#114](https://github.com/agenity-org/agenity/issues/114), [#179](https://github.com/agenity-org/agenity/issues/179), [#180](https://github.com/agenity-org/agenity/issues/180)).

## [0.9.0] — 2026-05-27

### Added

- **Skill library + templates** — skill registry, agent templates, and team/role bootstrapping; openova-MCP integration substrate.

## [0.5.0] — 2026-05-24

The architectural pivot release. chepherd transforms from "tmux supervisor for Claude Code" into an agent runtime + multi-agent control room.

### Added

- **Runtime layer** — `chepherd run` subcommand. New `internal/runtime/` package owning session registry, tribe/role metadata, spawn/assign/grant operations. Lifecycle persistence to `~/.local/state/chepherd-v05/sessions/<id>.json`.
- **pty-host** — `internal/ptyhost/` lifted from `openova-io/openova` at tag `pty-server-handoff-1.0` (commit `c65dbdca`). ~1900 LOC of session multiplexer + ring buffer + WS server + agent catalog, zero rewrite. See `internal/ptyhost/LICENSE-NOTICE` for attribution.
- **@target in-band relay** — `internal/messagebus/`. Watches every session's output stream; routes `^@<target>:` lines as PTY writes into addressed sessions. Tribe-aware, rate-limited (10/min/sender), loop-detected (5x in 30s), 4KiB body cap.
- **chepherd MCP server** — `internal/mcpserver/` exposes 8 control-plane tools (`chepherd.spawn`, `assign`, `grant_channel`, `list`, `read_pane`, `send_to_session`, `pause`, `alert_human`) over JSON-RPC on a Unix socket. `chepherd mcp` subcommand is the stdio bridge agents spawn.
- **Adam + Chepherd default bootstrap** — `internal/prompts/{adam,shepherd}.md` embedded via `//go:embed`. `chepherd run` spawns Adam (worker) + Chepherd (shepherd) by default; `--unmonitored` for solo mode. System prompts injected via `--append-system-prompt`; per-session `.mcp.json` auto-written.
- **HTTP/WS server** — `internal/runtimehttp/`. REST endpoints (`/api/v1/sessions`, `/api/v1/inbox`) + WS attach (`/api/v1/sessions/{name}/attach`). Backend for web/mobile clients.
- **Runtime TUI** — `internal/runtimetui/` (separate from legacy `internal/tui/`). Tribe-grouped session list with role icons, live center pane via session subscription, interact mode, log strip, hotkeys (↑↓/Enter-i/n/p/r/q).
- **Provider abstraction** — `internal/provider/`. 6 implementations behind one interface: Claude OAuth, Anthropic API, OpenRouter, OpenAI, OpenOva NewAPI, Ollama. AgentEnv routes per-agent env-var triples correctly.
- **OS keychain** — `internal/keychain/` with 3 backends (macOS `security` CLI, Linux `secret-tool` + libsecret, 0600-mode file fallback for headless Linux).
- **CLI setup wizard** — `chepherd setup` subcommand. 4 steps: folder pick, provider menu, credential paste (keychain-stored), monitored-mode toggle. Writes `~/.config/chepherd/providers.json`.
- **bp-chepherd Blueprint Helm chart** — `blueprint/chart/` packages chepherd as a third-party Blueprint for the OpenOva catalog. StatefulSet with 3 PVCs preserved (`/repo`, `/.claude-memory`, `/.cache`), openova-MCP sidecar bundle, console UI sidebar registration, Cilium Gateway HTTPRoute. `helm lint` PASS.
- **chepherd.io edge infrastructure** — `edge/chart/` Helm package for coturn (STUN+TURN) + discovery service. 'Powered by OpenOva' branding wired into the pairing UI.
- **Goreleaser config** — `.goreleaser.yaml` for multi-OS builds (linux/darwin/windows × amd64/arm64), `.deb` + `.rpm` via nfpms, Homebrew tap (`chepherd/homebrew-tap`), signed checksums. `scripts/systemd/chepherd.service` for auto-start on Linux desktop installs.
- **Web client scaffold** — `web/` Astro 5 + Svelte 5 + xterm.js project. Same codebase serves the chepherd.io marketing landing AND the dashboard browser client. 8 pages built clean (`astro build` PASS): `/`, `/app`, `/brand`, `/docs`, `/download`, `/vs/{tmux,claude-code,openrouter}`.
- **agentcatalog graceful fallback** — `internal/ptyhost/agentcatalog/lookpath.go` adds `exec.LookPath` resolution when the Builtin's `/usr/local/bin/<cli>` doesn't exist. Lets chepherd work on any laptop without env-var-tuning.
- **Daemon pause-sentinel honored** — `cmd/daemon.go` (legacy) now checks `<uuid>.paused` before injecting. Closes founder-reported gap from earlier in the session.

### Changed

- chepherd's product positioning. The README, landing page, and brand kit reflect the new shape: agent runtime + supervisor + multi-agent dashboard. tmux is no longer the central metaphor.
- Default config dir for the new runtime: `~/.local/state/chepherd-v05/` (legacy `~/.local/state/chepherd/` untouched while v0.5 stabilizes).

### Unchanged (intentional)

- `cmd/daemon.go` algorithmic-judge loop, `internal/tui/`, legacy `chepherd dashboard`, `chepherd-daemon.service` systemd unit, `~/.local/bin/chepherd-go` binary path. Per the founder's mandate to leave existing daily-use paths intact during v0.5 stabilization.

### Contracted with OpenOva (`openova-io/openova#2316`)

- Tag `pty-server-handoff-1.0` published on openova-side for clean attribution
- `chepherd.*` MCP namespace claimed; `gitea.*`, `sandbox.db.*`, `k8s.*`, `marketplace.*`, `sandbox.deploy.*`, `sandbox.stripe.*` reserved for openova-MCP
- bp-chepherd preserves the 3-PVC StatefulSet shape so Sandbox's "close laptop, open phone later" semantics survive
- Auth chain: catalyst-api session cookie → Cilium Gateway → `X-Catalyst-User` header → chepherd WS upgrade
- openova-side integration commits (`openova-io/openova` #2310/#2334, #2308, #2312, #2313, #2365) all shipped on the substrate-pivot vector. The `consoleUI.sidebarEntry` CRD field, brand-kit, and `docs/INTEGRATION-OPENOVA-MCP.md` were queued openova-side.

### Issues closed this milestone

`#27, #37, #47, #49, #50, #51, #52, #53, #54, #55, #57, #58, #59, #60, #61, #62, #65, #66, #67, #68, #69, #70, #71`.

### Still open (deferred)

- `#28, #29, #63, #64` — iOS + Android native builds (Swift + Kotlin work, v0.7)
- `#56` — delete legacy tmux deps (held intact during v0.5 stabilization per founder mandate)
- `#72` — pricing / business model (founder decision pending)
- `#73` — demo loop screen recording (founder records)
- `#74, #75` — legacy TUI polish (founder-filed for the legacy daily-use track)
