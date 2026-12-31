package arrive

import "strings"

// usual are the words with which sentences in notes begin and that name nobody. They are the commonest ones of our own documents and of the lists of tasks that we
// know. Words that are a name as often ("Grant", "White", "Judge") are not among them: a word too few keeps a thing inside until the person says that it
// names nobody, and a word too many lets a name out.
var usual = listed(`able abort about above absence absent absorbs abstract abstraction accelerate accept acceptable acceptance access accessibility accessible accidentally according accordingly
	account accurate ack acknowledged acknowledges across act action actionable activate activates active actor actual adapt adapter add addition additional additive address adjust
	admin administration administrator admission admits admitted adopted adopting adoption adopts advance advantage affected after afterwards again against age agent agentic
	aggregate aggregation aggregator agnostic ago agree agreements ahead aider air alarm alert alias align aligned alike alive all allocated allocates allocation allow allowance
	allowlist alone along alongside aloud already also alternatives although always ambiguous amended amendment amends among amount analyse analysis analytics analyze anchor and
	anew animate annotate annotation anonymise anonymize anonymous another answer anti any anybody anyone anything anyway anywhere apart api apiserver app appear append applied
	applies appointment approach appropriate approval approve architect architectural architecture archive archived are area aren't argument arm around arranged arrangement arrive
	arrow art artifact ascending aside ask assemble assert assertion assessment asset assign assigned assistant assisted assume assumption async atomic atomically attach attachment
	attacker attempt attention attestation attested attests attic attribute attribution audience audio audit auditability auditable augment auth authenticate authentication author
	authoritative authority authorization auto automated automatic automatically automation autonomous autoscaler autoscaling availability available average avoid await awaiting
	aware away axes axis back backend backfill background backlog backoff backport backup backwards bad balance ban bandwidth bank banner bar bare base baseline basic basis basket
	bastion batch bearer bearing beats beautify became because become been before began begin begun behalf behaves behavior behaviour behind being believed believes belong below
	benchmark beside besides bespoke best better between beware beyond bidirectional big biggest bill binaries binary bind birth blank blast blind blob block blue blur bodies body
	book booking bookmark boost boot bootstrap born bot both bottleneck bottom bought bounce bound boundaries boundary box brackets brain branch brand breach bread breadcrumb
	breadth break bridge briefing bring broadcast broader broke broken brought browse browser bubble bucket budget buffer bug bugfix bugs build built bulk bulkhead bullet bump
	bundle burden burn bus business busts busy but button buyer bypass byte bytes cabinet cache cadence calculate calendar calibrate call callback came camera can't canary cancel
	cancellation candidate cannot canon canonical canvas cap capabilities capability capable capacity capital capitalise caption capture car card care careful carousel carried
	carrier carries carry cart cascade case cash catalog catalogue catch category caught cause caution caveat ceiling cell census cent center central centre cert certificate
	certification chain chair challenge change channel chaos character charge chargeback chars chart chase chat cheap check checklist checkout chicken child children chip choice
	choose chore choreography chose chosen chunks churn ciphertext circle cite claim class classic classification classify clause clean cleanup clear cli click client clip clock
	clone close closure cloud cluster coalesce codebase coder coding coexisting coffee coherent cold collapse collected collection collector collide color colour column columns
	combine come comma command comment commerce commercial commit commitment common community compact companies companion company compare comparison compatibility compatible
	compensation compiled compiles complaint complete completion complex complexity compliance compliant component compose composite comprehensive compress compromise compute
	concatenate concept concern concrete concurrency concurrent condition conditional confidence confidential config configurable configuration configure confined confirm
	confirmation conflict conformance confused conjunction connect connection consecutive consent considered consistency consistent console consolidated consolidation constant
	constraint construction constructor consume consumption contact contain containment content contention context continue continuity continuous contract contradict contrast
	contributors control convention conventional converge convergence conversation conversion convert converted converts cookie cooldown coordinated copied copies copy core corner
	corporate corpus correct correction corresponding corruption cosign cosmetic cost could count coupon course cover coverage crash create creation credential credit creds
	criteria criterion critical cron crop cross cryptographically curate curated curl currency current cursor custodian custody custom customise customize cut cutover cycle daemon
	daily damaged dark dash dashboard data database date day days deactivate dead deadline deadlock deals death debits debounce debt debug decide decimal decision declaration
	declarative declare decode decouple decrypt dedicated dedupe deduplicate deep default defeats defect defense defensive defer deferral deferred defined defines definition
	definitive deflate degradation delay delegate delegated delegation delete deletion deliberate deliver deliverable delivery delta demand demo demonstrated demotes demotion
	denial denied denies denominator denormalise denormalize deny depend dependencies dependency dependent deploy deployable deployment deprecate deprecated depth dequeue derive
	describe description deserialise deserialize design desired desk despite destination destroy destructive detach detail detect detection detector deterministic dev development
	device diagnostic diagram dial dialog dictation did didn't dies diff difference different dig digest digit dimension dir direct direction directive directory disable disabled
	disables disallow disaster discard discards discipline disclosure disconnected discount discover discoverable discovery discuss disjoint disk dismiss dispatch display
	disposition disruption distinct distributed distribution divergence divide dns doc dock document does doesn't doing dollars domain don don't done door dormant dot double doubt
	down downgrade download downsample downstream downtime draft drag drain draw drawer drawn drift drill drive driven drop dropdown dry dual due dummy dumps duplicate durability
	durable duration during duties dynamic each ear earlier east echo ecosystem edge edit edition editor effect effective efficient egg egress eight either election elevated eleven
	eliminate else elsewhere email embed emerging emission emit emoji empties empty enable encapsulation encode encrypted encryption encrypts end endpoint enemy enforce enforceable
	enforcement engagement engine engineering enlarge enough enqueue enrich enroll ensure enters entire entities entitlement entity entries entry entrypoint enum enumerate
	enumeration env envelope ephemeral epic epoch equal equality equivalent era errata error escalation escape escrow establish estate estimate etc evaluate evaluated evaluates
	evaluation evaluator even evening event eventually ever every everybody everyone everything everywhere evict evidence exact examine example exceed except exception exchange
	excluded excludes exclusion exclusively exec execute execution executive executor exempt exercise exhausted exist exit expand expansion expect expensive experience experiment
	expire expiry explain explicit exploit explore export expose exposure express extend extension external extra extract extraction face fact factor fade fail failback failover
	failure fake fall fallback false family fan far fast fatigue fault favicon feature fed federate federation feed feedback feels fell fence fetch few field fifth figure file fill
	filter final finalise finalize find fine finger fingerprint finish fire firewall first fit five fix fixture flag flaky flash flat flatten flavor fleet flight flip floor flow
	flush flying focus folded folder follow fonts footer footprint for forbid forbidden force forecast foreground foreign foresee forever forget forgotten fork form format formula
	forward found foundational four fragmented frame framework franchise free freeze fresh from front frozen full fully function functional funnel further furthermore future fuzz
	gain gap garbage garden gate gateway gather gave general generate generation generator generic genuine geo get gets ghcr give given glance glass global glossary glue glyph goal
	goes going gone good goroutine got gotchas governed governing governs gpt grab graceful grade gradient grained grammar granularity graph graphics grep grew grid ground group
	grow growth guarantee guard guess guest guide had hairpin half halves hand handle handoff handover handshake hangs happen hard hardcode harden hardening hardware harmless
	harness has hash hasn't have haven't head header headless headline headroom health healthy hear heartbeat heavy height held helmwatch help hence here hermetic hero
	heterogeneous hidden hide high highest highlight hint his historical history hit hoist hole holiday hollow honest honoured hook hop hopefully horizontal host hostname hot hour
	hours house hover how however http hub human hundred hung hydrate hygiene hyperscaler hypervisor i'm i've icon idea ideas idempotency idempotent identical identifier identities
	identity idle ids ignore illustrative image immediate immutable imperative implement implementation implicit imply import important impossible improve inbound inbox incident
	incl include incremental increments indent independence independent index indicator individually industry inert infer inference info information informer infra infrastructure
	ingestion inherits init initial initialisation initiated injected injection injects ink inline input insecure inseparable insert inserts inside inspect install installable
	installation instance instant instead instruction instrument insufficient intact intake integrate integration integrity intended intent intentional inter interactive intercept
	interface intermediate internal internet interpolate interrupt interval intervention into intra introduce introduction invalidate invariant inventory inverse invert investigate
	investigation invisible invitation invite invocation invoice invoke isn't isolate isolated isolation issuance issue it's item iterate its itself janitor jetstream jitter join
	journey judgement jump just keda keep keeps kept kernel kettle key keyboard keyring keystone keystrokes kill kind kit kitchen knew knock know knowledge known kube kubeconfig
	kubectl kubelet lab label lack lag laggy laid lamp land lanes language laptop large largest last late lately latent later latest launch lay layout lazily lazy lead leaf leak
	lean learn lease least leave led ledger left leftovers leg legacy legal legend legitimate length lent less lessons let let's letter level libraries licence license lid lie life
	lifecycle lifetime lift light lightweight like limit line lines link lint list listen lite literal little live liveness llm load local localise localize locate location lock
	lockstep log logic logical login logo long longest look lookup loop loopback lose lost loud loudspeaker low lowercase lowest lunch machine machinery made magic mail mailbox
	main maintained maintains maintenance major majority make makes malformed manage management mandate mandatory manifest manual many map margin marked marker market marketplace
	marks mask mass match material materialise matrix matter maximum may maybe mcp meal mean meant meanwhile measure measurement mechanical mechanics mechanism media medium meet
	member membership memoise memoize memory mental mention menu merge mesh message met metadata method metric microphone mid middle middleware might migrate migration migrator
	milestone million min minify minimal minimum minor mint minute minutes mirror mise mismatch mistake mix mobile mock modal mode model modern modify module moment money monitor
	monitoring monorepo month months more moreover morning morph most mothership motion mount move much mug multi multiple multiply must mutate mutation mute mutual name names
	namespace narrative narrow native nats natural nav navigate near nearest necessary need negative positive needs negotiable negotiate negotiation neither nested net network neutral never
	nevertheless new newest next night nightly nine ninth nobody node noise non none nor normal normalise normalize not notch note nothing notice notification notify nouns now
	nowhere npm number numbers numeric obfuscate object objective observability observable observation observe observed observer observes obtains off official offline offload often
	oidc old oldest omit onboard onboarding once one ongoing online only ons onto opaque open openbao opencode opening opensearch opentelemetry opentofu operate operation
	operational operator opposite opt optimise optimistic optimization optimize option optional orange orchestration orchestrator order ordinary organisation origin original orphan
	orthogonal other otherwise our out outage outbound outbox outcome outline outlives output outside oven over overflow overhead overkill overlap overlay overridden override
	overview overwrite overwritten owed owes own ownership pack package packet padding page pages paginate pagination paid pair pale pan pane panel paragraph parallel parallelise
	parallelize parameter parcel parent parity parse part partial parties partition partner party pass passages passenger passive passphrase password past paste patch path pattern
	pause pay payload payment peer pen penalty pending people per percent percentage performs perhaps period permanent permission permit persist persistence persistent person
	persona pharmacy phases phone photo phrase physical pick picture piece pillars pin ping pipe pipeline pivot pixels place placeholder placements plain plaintext plan plane
	planted plate platform playbook played plays please plug plugin plumbing pluralise plus podman point poker policies policy polish poll pool populated popup port portal position
	positive possible possibly post postcode postpone posture potentially powered practice pre precedent precise precondition predates predecessor predicate preferred prefetch
	prefix preflight preload premium prepaid prepare prepared prepend presence present preserved preserves press pressure prevent preview previous previously prewarm price primary
	primitive principal principles print printer prior prioritise prioritize priority private privilege probability probably probe problem procedure process processor prod produce
	product production profile program programme progress progressive project projection projector promise promote promotion prompt proof propagate propagation properties property
	proposal proposed proposes proprietary prose protect protection protocol prototype prov prove proven provide provision proxies proxy prune public publication publish pubsub
	pull purchase pure purge purpose push put quality quantise quantities quantity quarter queries query question queue quick quiet quorum quota quote race radius rain raise ran
	random randomise range rank ranking rare ratchet rate rather rationale raw rbac reach reachable read readable readiness reads real reality realm reason rebase reboots rebuild
	rebuilt receipt receipts receive recent recently recipe recipient reclaim recommended recompute reconcile reconciliation reconnect record recover recoverable recovery recreate
	recurrence recurring recurs red redeem redemptions redesign redirect redistribution redo reduce reduced redundancy ref refactor reference refetch refine reflected reflector
	reflects refresh refund refusal refuse regardless regenerated regex region regional register registrar registration registries registry regress regression regulated regulatory
	reject relation relationship relax relay release relevant reliable relies reload rely remain remediation remember remind reminder remote removal remove rename render rendezvous
	renew renewal rent reorder repair repeat rephrase replace replacement replay replica replicate replicated replication reply repo report repositories repository reproduce
	reproducible request require requirement reschedule research reserved reserves reset residency resilience resize resolution resolve resource respect respond response
	responsibility rest restart restore restrict restricted restructure result resume retained retains retention retire retirement retracted retried retries retrieval retrieve
	retry return reuse revalidate revenue reverse revert review revise revision revocation revoke rework rewrite rewritten rides right ring risk roadmap robot role roll rollback
	rollout rollup room root rootless roster rotate rotation round route routine row rows rule run runbook runs runtime safe safety saga sale salt same sample sanctioned sandbox
	sanitise sanitize sat satisfy save saw say says scaffold scale scan scenario schedule schema scheme scope score scorecard scrape scratch screen screenshot script scroll seal
	seam search seat sec second secondary seconds section secure security see seed seen select selection selector self sell semantic semver send sense sensitive sent sentence
	sentinel separate separation sequence sequential serial serialise serialize series serve service session set settled settlement settles setup seven several severity severs
	shade shadow shall shape shard share shareable sharpen sheet shelf shell shepherd shift shim ship shipping shop short shortcut shorten shortest shot should shouldn't show
	showback shown shows shrink shuffle shut sibling side sidebar sidecar sight sign signal signature signs signup sigstore silence silent similar similarly simple simplify simply
	simulation simultaneously since single singleton sink sit site six sixth size skeleton sketch skill skip slash slice slider slim slot slow slug slugify small smallest smoke
	smooth snapshot snooze soak socket soft software sole solve some somebody someone something sometimes somewhere soon sorry sort sorts sound source space spacing spans spawn
	speak spec special specific specification specified specifies speech speed spell spend spent spike spine spinner spire split spoke spoken spoon spot spout spread sprint square
	squash sso stability stable stacked stacks staff stage stagger stale stalled stalls stamp stand standalone standard standardise standardized standby stanza star start startup
	stash state stateful stateless statement static status stay stderr stdio stdlib stdout steady steered step still stock stood stop storage store storefront story stove straight
	stranger stream street stretched strict string strip strong struct structural structure stub stuck studies study style sub subchart subcommand subdomain subject submit subnet
	subscribe subscription subsection subsequent substitute substitution substrate substring subsystem subtract subtree succeed success successful such sufficient suffix sugar
	suggest suite sum summarise summarize summary superseded supersedes supervising supervisor supplied supplier supplies supply support suppress sure surface surge surgical
	survive survivor suspend suspension svc swap sweep swipe switch switchover symmetric symptom sync synchronisation synchronous synth synthetic system tab table tag taint take
	taken takes talks tap target task tax tea team technical technologies technology telemetry television tell temperature template ten tenancy tenant tenth term terminal terminate
	termination terminology test tether text than thanks that that's the theater their them theme themselves then there there's therefore these they they're thin thing think third
	thirty this those though thought thousands threat three threshold throttle through throughout throughput throwaway thrown thus tick ticket tidy tie tight tile till time
	timeline timeout timestamp tip tips title toast today todo together toggle token tokenise told tombstone tomorrow tones tonight too took tool toolbar tooltip top topic topology
	total touch toward towel trace track traffic trail train transaction transactional transcript transfer transform transient transit transition transitional transitive translates
	transparency transparent transport transpose trap travel tray treadmill treat tree treemap trial tried tries trigger trim trip trivial troubleshooting truck true truncate trust
	truth try tuning tunnel turn tweak twelve twenty twice two type typical typo umbrella unaffected unauthenticated unavailable unblock unchanged under underlying understand
	understood undisclosed undo unfortunately unified uniform uninstall union unique unit unknown unless unlink unlocked unmount unpin unproven unreachable unread unseal unset
	unsubscribe untangle untested until untouched untrusted unused unverified unwalked unwrap update upgrade upload uppercase ups upsert upstream uptime urgent url usable usage use
	useful users uses using usual usually utilization vacuum valid validate validation validators value van var variable vault vector vendor verb verbatim verdict verification
	verified verifier verifies verify version versus vertical very via viable victim view violate violation virtual visibility visible vision visitors visual visualise vocabularies
	vocabulary voice volume voucher vpa vulnerabilities vulnerability wait waivers wakes walk walkable walkthrough wall wallet want warehouse warm warmup warn warning was wasn't
	waste watch water waterfall wave way we're we've weak weather web webhook website wedge week weekend weeks weight well went were what what's whatever when whenever where
	wherever whether which whichever while whitespace who whoever whole whom whose why wide widened widens width wildcard will win window wipe wire wish with withdrawal withdrawn
	withdraws within without witness wizard won won't wontfix word wordpress words work workaround workdir workflow workload works worktree world worse worst worth would wrap
	wrapped wrapper wraps writable write written wrong wrote year yellow yes yesterday yet yields you you're younger yourself zero zone zoom

	aber abgelehnt abierto achtung afficher ajouter alle am antes après asla attention auch auf avant avec açık añadir baue bei benutze bir bis bitte bitti borrar bu bugün cada
	chaque con corregir corriger danach dann das de decidido dem demain den der des después die dikkat drucke du décidé dün düzelt ein eine einen einer ekle el elle entferne
	entschieden erledigt es füge für gestern göster hep hepsi her heute hinweis hiç hiçbir hoy ich il ile im immer important importante için jamais jede jeder jedes karar kein
	keine keinen kullan la lade las le les los lösche mache man mañana mit morgen mostrar nach ne nicht nie niemals noch nous nunca nur nutze nächste nächster nächstes oder offen
	offene ohne on ouvert para pas pour prüfe quitar rechazado reddedildi refusé revisar sans schon schreibe seit sie siempre sil sin sonra sortiere speichere später supprimer
	sıradaki teste todas todos toujours tous toutes traducir traduire un una und une unos usar utiliser verwende vom von vor vorher vous vérifier weil wenn wichtig wir yapılacak
	yarın yazdır zeige zuerst zuletzt zum zur ändere çevir önce önemli übersetze şu`)

// isUsual knows such a word also with an ending. Nothing is taken off "Walker" and "Turner": those are names.
func isUsual(low string) bool {
	low = strings.ReplaceAll(low, "’", "'")
	if usual[low] || noNames[low] || starters[low] {
		return true
	}
	for _, end := range []string{"s", "es", "ed", "d", "ing", "ly", "n't"} {
		stem, has := strings.CutSuffix(low, end)
		if !has || len(stem) < 3 {
			continue
		}
		if usual[stem] || noNames[stem] || starters[stem] || end != "s" && usual[stem+"e"] {
			return true
		}
		if n := len(stem); n > 3 && stem[n-1] == stem[n-2] && usual[stem[:n-1]] || strings.HasSuffix(stem, "i") && usual[stem[:n-1]+"y"] { // "mapped", "retries"
			return true
		}
	}
	if two := strings.SplitN(low, "-", 2); len(two) == 2 && two[1] != "" { // "lazy-load"
		return isUsual(two[0]) && isUsual(two[1])
	}
	for _, begin := range []string{"re", "un", "pre", "auto", "non"} {
		if rest, has := strings.CutPrefix(low, begin); has && len(rest) > 3 && usual[rest] {
			return true
		}
	}
	return builtLike.MatchString(low)
}
