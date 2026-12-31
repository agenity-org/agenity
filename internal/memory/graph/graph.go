// Package graph keeps the relations of the memory in a Neo4j and follows them there (docs/adr/0061). It is a copy: it is filled
// from Agenity's own database, and nothing is lost with it. It has the addresses of the texts and the names in them, and no
// sentence.
//
// Each source and each thing that a source speaks of is an :AgenityThing. What a source says is a relation from it, :SAYS, and
// :CALLED for a name that it has itself. An :AgenityIndex notes up to which change the store has everything. Several Agenities can
// share one Neo4j, also with what others keep in it.
package graph

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
	"github.com/neo4j/neo4j-go-driver/v6/neo4j/config"

	"github.com/agenity-org/agenity/internal/memory"
)

// Options say where the Neo4j is.
type Options struct {
	Address  string // bolt://…, neo4j://…, or with +s when it is encrypted
	User     string // "" is neo4j
	Password string // the file that has it, read again for each connection. It has the password, or user/password
	Database string // "" is the one of the user
}

// Store is a Neo4j.
type Store struct {
	o      Options
	driver neo4j.Driver
	fits   atomic.Bool // its version was looked at
	marks  atomic.Pointer[neo4j.BookmarkManager]
}

var (
	_ memory.WaysHome = (*Store)(nil)
	_ memory.Warms    = (*Store)(nil)
)

const (
	atMost   = 5 * time.Second // for an answer
	taking   = time.Minute     // for a portion
	rows     = 5000            // relations that are sent at once
	portion  = 1000            // things that are forgotten at once
	unseen   = 30              // days, after which an index belongs to nobody any more
	oldest   = 5               // what the questions use is there since 5.23
	oldestOf = 23

	// far is what it was measured to be good at (docs/adr/0061). For six steps the own database is fifteen times quicker with 1,000
	// documents, and with 10,000 this one takes longer than atMost.
	far = 5
)

// Open does not ask it yet: it can come later than Agenity.
func Open(o Options) (*Store, error) {
	at, err := url.Parse(o.Address)
	if err != nil || at.Host == "" {
		return nil, errors.New("the address of the Neo4j is not one: it is bolt://host:7687 or neo4j://host:7687")
	}
	if at.User != nil { // it would stand in what others can read
		return nil, errors.New("the address of the Neo4j has a password in it: give the file that has the password")
	}
	s := &Store{o: o}
	s.o.User = cmp.Or(o.User, "neo4j")
	s.driver, err = neo4j.NewDriver(o.Address, s, func(c *config.Config) {
		c.MaxConnectionPoolSize = 10
		c.ConnectionAcquisitionTimeout = atMost
		c.SocketConnectTimeout = 3 * time.Second
		c.MaxTransactionRetryTime = atMost
		c.ConnectionLivenessCheckTimeout = time.Minute
		c.TelemetryDisabled = true
	})
	s.forgets()
	return s, err
}

// forgets lets go of the marks of what was written here. With them a server that has not all of it yet, one of several, waits until
// it has. One that was played back never has it: it would not answer until Agenity starts again.
func (s *Store) forgets() {
	marks := neo4j.NewBookmarkManager(neo4j.BookmarkManagerConfig{})
	s.marks.Store(&marks)
}

func (s *Store) Close(ctx context.Context) error { return s.driver.Close(ctx) }

// GetAuthToken is asked for each connection, so a password that is changed needs no restart.
func (s *Store) GetAuthToken(context.Context) (neo4j.AuthToken, error) {
	if s.o.Password == "" {
		return neo4j.NoAuth(), nil
	}
	b, err := os.ReadFile(s.o.Password)
	if err != nil {
		return neo4j.AuthToken{}, fmt.Errorf("the password of the Neo4j cannot be read: %w", err)
	}
	password := strings.TrimSpace(string(b))
	if of, is := strings.CutPrefix(password, s.o.User+"/"); is {
		password = of
	}
	return neo4j.BasicAuth(s.o.User, password, ""), nil
}

func (s *Store) HandleSecurityException(context.Context, neo4j.AuthToken, *neo4j.Neo4jError) (bool, error) {
	return false, nil
}

func (s *Store) Name() string { return "Neo4j" }

// Made is a number for how the things lie in it. Another one, and all is filled again.
func (s *Store) Made() string { return "1" }

func (s *Store) write(ctx context.Context, cypher string, params map[string]any) ([]*neo4j.Record, error) {
	ctx, end := context.WithTimeout(ctx, taking+time.Second) // the server ends it first, and frees what it holds
	defer end()
	res, err := neo4j.ExecuteQuery(ctx, s.driver, cypher, params, neo4j.EagerResultTransformer, neo4j.ExecuteQueryWithWritersRouting(),
		neo4j.ExecuteQueryWithDatabase(s.o.Database), neo4j.ExecuteQueryWithBookmarkManager(*s.marks.Load()),
		neo4j.ExecuteQueryWithTransactionConfig(neo4j.WithTxTimeout(taking)))
	if err != nil {
		return nil, err
	}
	return res.Records, nil
}

// Begin makes the index when it is not there, and says up to which change it has everything. That is 0 when somebody else has taken
// some of it away.
func (s *Store) Begin(ctx context.Context, index string) (int64, error) {
	s.forgets()
	if err := s.new(ctx); err != nil {
		return 0, err
	}
	is, err := s.write(ctx, `MATCH (i:AgenityIndex {id: $index}) SET i.seen = datetime()
		WITH i RETURN i.upto, i.has, COUNT { (:AgenityThing {ix: $index})-[:SAYS|CALLED]->() }`, map[string]any{"index": index})
	if err != nil {
		return 0, err
	}
	if len(is) == 1 {
		if is[0].Values[1] != is[0].Values[2] {
			return 0, nil
		}
		upTo, _ := is[0].Values[0].(int64)
		return upTo, nil
	}
	for _, rule := range []string{
		`CREATE CONSTRAINT agenity_thing IF NOT EXISTS FOR (n:AgenityThing) REQUIRE n.id IS UNIQUE`,
		`CREATE CONSTRAINT agenity_index IF NOT EXISTS FOR (i:AgenityIndex) REQUIRE i.id IS UNIQUE`,
		`CREATE INDEX agenity_things IF NOT EXISTS FOR (n:AgenityThing) ON (n.ix)`,
		`CALL db.awaitIndexes(60)`,
	} {
		if _, err := s.write(ctx, rule, nil); err != nil {
			return 0, err
		}
	}
	old, err := s.write(ctx, `MATCH (i:AgenityIndex) WHERE i.seen < datetime() - duration({days: $days}) RETURN i.id`, map[string]any{"days": unseen})
	if err != nil {
		return 0, err
	}
	for _, r := range old {
		if id, is := r.Values[0].(string); is {
			if err := s.Drop(ctx, id); err != nil {
				return 0, err
			}
		}
	}
	_, err = s.write(ctx, `MERGE (i:AgenityIndex {id: $index}) ON CREATE SET i.upto = 0, i.has = 0 SET i.seen = datetime()`, map[string]any{"index": index})
	return 0, err
}

// new says so when it is an older Neo4j than this needs.
func (s *Store) new(ctx context.Context) error {
	if s.fits.Load() {
		return nil
	}
	is, err := s.write(ctx, `CALL dbms.components() YIELD name, versions WHERE name = 'Neo4j Kernel' RETURN versions[0]`, nil)
	if err != nil || len(is) == 0 {
		return err
	}
	version, _ := is[0].Values[0].(string)
	parts := strings.Split(version+".0", ".")
	of, _ := strconv.Atoi(parts[0])
	after, _ := strconv.Atoi(parts[1])
	if of < oldest || of == oldest && after < oldestOf {
		return fmt.Errorf("it is Neo4j %s, and %d.%d or newer is needed", version, oldest, oldestOf)
	}
	s.fits.Store(true)
	return nil
}

// key is how a thing is called in the store. An address can be longer than an index of Neo4j takes.
func key(index, project, address string) string {
	sum := sha256.Sum256([]byte(index + "\n" + project + "\n" + address))
	return hex.EncodeToString(sum[:20])
}

func (s *Store) Take(ctx context.Context, index string, upTo int64, put, gone []memory.Held) error {
	var sources, says, called []map[string]any
	var all, away []string
	for _, h := range put {
		from := key(index, h.Project, h.Address)
		all = append(all, from)
		sources = append(sources, map[string]any{"id": from, "address": h.Address, "source": h.Source, "set": h.Set, "kind": h.Kind})
		for _, r := range h.Says {
			one := map[string]any{"from": from, "to": key(index, h.Project, r.Target), "address": r.Target, "id": r.ID, "kind": r.Kind, "sort": r.Sort, "source": h.Source, "set": h.Set}
			if r.Kind == memory.Called {
				called = append(called, one)
			} else {
				says = append(says, one)
			}
		}
	}
	for _, h := range gone {
		away = append(away, key(index, h.Project, h.Address))
	}
	session := s.driver.NewSession(ctx, neo4j.SessionConfig{DatabaseName: s.o.Database, BookmarkManager: *s.marks.Load()})
	defer func() { _ = session.Close(context.WithoutCancel(ctx)) }()
	_, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (any, error) {
		run := func(cypher string, params map[string]any) ([]*neo4j.Record, error) {
			res, err := tx.Run(ctx, cypher, params)
			if err != nil {
				return nil, err
			}
			return res.Collect(ctx)
		}
		// The mark first: who takes something for the same index at the same time waits here.
		if is, err := run(`MATCH (i:AgenityIndex {id: $index}) SET i.upto = CASE WHEN i.upto > $upto THEN i.upto ELSE $upto END RETURN i.id`, map[string]any{"index": index, "upto": upTo}); err != nil {
			return nil, err
		} else if len(is) == 0 {
			return nil, errors.New("the index is not there any more")
		}
		was, err := run(`UNWIND $all AS id MATCH (:AgenityThing {id: id})-[r:SAYS|CALLED]->(t)
			WITH collect(r) AS said, collect(DISTINCT t.id) AS told, count(r) AS n FOREACH (r IN said | DELETE r) RETURN told, n`, map[string]any{"all": slices.Concat(all, away)})
		if err != nil {
			return nil, err
		}
		if _, err := run(`UNWIND $all AS id MATCH (s:AgenityThing {id: id}) REMOVE s.source, s.set, s.kind`, map[string]any{"all": away}); err != nil {
			return nil, err
		}
		if _, err := run(`UNWIND $sources AS h MERGE (s:AgenityThing {id: h.id})
			ON CREATE SET s.ix = $index, s.address = h.address
			SET s.source = h.source, s.set = h.set, s.kind = h.kind`, map[string]any{"index": index, "sources": sources}); err != nil {
			return nil, err
		}
		for _, one := range []struct {
			label string
			all   []map[string]any
		}{{"SAYS", says}, {"CALLED", called}} {
			for some := range slices.Chunk(one.all, rows) {
				if _, err := run(`UNWIND $some AS r MATCH (s:AgenityThing {id: r.from})
					MERGE (t:AgenityThing {id: r.to}) ON CREATE SET t.ix = $index, t.address = r.address
					CREATE (s)-[:`+one.label+` {id: r.id, kind: r.kind, sort: r.sort, source: r.source, set: r.set}]->(t)`, map[string]any{"index": index, "some": some}); err != nil {
					return nil, err
				}
			}
		}
		// What nobody speaks of any more, and is no source.
		told, _ := was[0].Values[0].([]any)
		less, _ := was[0].Values[1].(int64)
		if _, err := run(`MATCH (i:AgenityIndex {id: $index}) SET i.has = i.has + $more`, map[string]any{"index": index, "more": int64(len(says)+len(called)) - less}); err != nil {
			return nil, err
		}
		for _, id := range away {
			told = append(told, id)
		}
		_, err = run(`UNWIND $told AS id MATCH (t:AgenityThing {id: id}) WHERE t.source IS NULL AND NOT EXISTS { (t)--() } DELETE t`, map[string]any{"told": told})
		return nil, err
	}, neo4j.WithTxTimeout(taking))
	return err
}

func (s *Store) Drop(ctx context.Context, index string) error {
	for { // in portions, each a transaction of its own
		is, err := s.write(ctx, `MATCH (n:AgenityThing {ix: $index}) WITH n LIMIT $some DETACH DELETE n RETURN count(*)`, map[string]any{"index": index, "some": portion})
		if err != nil {
			return err
		}
		if n, _ := is[0].Values[0].(int64); n == 0 {
			break
		}
	}
	_, err := s.write(ctx, `MATCH (i:AgenityIndex {id: $index}) DELETE i`, map[string]any{"index": index})
	return err
}

func (s *Store) Far() int { return far }

// Ways asks for the shortest ways, one step further each time, as Agenity's own database does it.
func (s *Store) Ways(ctx context.Context, w memory.Walk) ([]memory.Trail, error) {
	ctx, end := context.WithTimeout(ctx, atMost+time.Second) // the server ends it first, and frees what it holds
	defer end()
	session := s.driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead, DatabaseName: s.o.Database, BookmarkManager: *s.marks.Load()})
	defer func() { _ = session.Close(context.WithoutCancel(ctx)) }()
	var trails []memory.Trail
	_, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (_ any, err error) {
		q := &question{run: runs(tx), Walk: w}
		if trails, err = q.follow(ctx); err != nil || len(trails) > 0 {
			return nil, err
		}
		// Nothing leads there, or it has lost the index.
		is, err := q.run(ctx, `MATCH (i:AgenityIndex {id: $index}) RETURN i.upto`, map[string]any{"index": w.Index})
		if err == nil && len(is) == 0 {
			err = errors.New("the index is not there any more")
		}
		return nil, err
	}, neo4j.WithTxTimeout(atMost))
	return trails, err
}

// follow looks for what is on the way first, when something has to be, and goes on from there.
func (q *question) follow(ctx context.Context) (trails []memory.Trail, err error) {
	from := []start{{id: key(q.Index, q.Project, q.From)}}
	if len(q.Through.Kinds) > 0 || q.Through.Sort != "" || len(q.Through.At) > 0 {
		through, err := q.goes(ctx, from, q.Through, q.Steps-1, memory.MostThrough, true)
		if err != nil {
			return nil, err
		}
		from = nil
		for _, t := range through {
			from = append(from, start{t.things[len(t.things)-1], t.address, t.says, t.common, t.way, t.things[:len(t.things)-1]})
		}
	}
	ends, err := q.goes(ctx, from, q.To, q.Steps, q.Limit, false)
	if err != nil {
		return nil, err
	}
	for _, e := range ends {
		trails = append(trails, memory.Trail{Through: from[e.from].address, To: e.address, Way: slices.Concat(from[e.from].way, e.way)})
	}
	return trails, nil
}

// start is where to look from: what was asked for, or something on the way, and then how it was reached.
type start struct {
	id      string
	address string // "" for what was asked for
	says    int
	common  int64 // so many speak of it
	way     []int64
	before  []string // the things before it
}

type reached struct {
	from    int // its start
	address string
	says    int // of the whole way
	common  int64
	way     []int64  // from its start
	things  []string // on it, with both ends
}

type question struct {
	run
	memory.Walk
}

type run func(ctx context.Context, cypher string, params map[string]any) ([]*neo4j.Record, error)

func runs(tx neo4j.ManagedTransaction) run {
	return func(ctx context.Context, cypher string, params map[string]any) ([]*neo4j.Record, error) {
		res, err := tx.Run(ctx, cypher, params)
		if err != nil {
			return nil, err
		}
		return res.Collect(ctx)
	}
}

// Warm asks everything that can be asked once, about nothing. Neo4j makes a plan for each question that it has not seen, which
// takes it up to some seconds, and forgets its plans when it starts again. With a plan it answers in some milliseconds.
func (s *Store) Warm(ctx context.Context) error {
	session := s.driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead, DatabaseName: s.o.Database})
	defer func() { _ = session.Close(context.WithoutCancel(ctx)) }()
	return each(func(w memory.Walk, from []map[string]any, end memory.End, says int, counts bool) error {
		ctx, done := context.WithTimeout(ctx, taking+time.Second)
		defer done()
		_, err := session.ExecuteRead(ctx, func(tx neo4j.ManagedTransaction) (any, error) {
			return (&question{run: runs(tx), Walk: w}).ask(ctx, from, end, says, 1, counts)
		}, neo4j.WithTxTimeout(taking))
		return err
	})
}

// each gives every question that goes can ask, the short ones first.
func each(ask func(w memory.Walk, from []map[string]any, end memory.End, says int, counts bool) error) error {
	at := func(before ...string) []map[string]any {
		return []map[string]any{{"i": 0, "id": "", "common": int64(0), "before": names(before)}}
	}
	for says := 1; says <= far; says++ {
		for _, seen := range []memory.Seen{{}, {May: []int64{0}}} {
			for _, end := range []memory.End{{Kinds: []string{memory.Rule}}, {Sort: memory.Company}, {At: []string{""}}} {
				w := memory.Walk{Kinds: memory.Kinds, Seen: seen}
				err := ask(w, at(), end, says, false)
				if err == nil && says < far { // to something on the way, and on from there
					if err = ask(w, at(), end, says, true); err == nil {
						err = ask(w, at(""), end, says, false)
					}
				}
				if err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// goes looks further with each round, and ends after the round in which it has enough.
func (q *question) goes(ctx context.Context, from []start, end memory.End, steps, limit int, counts bool) (all []reached, err error) {
	had := map[[2]string]bool{}
	for says := 1; says <= steps && len(all) < limit; says++ {
		var here []reached
		for before := range says {
			var some []map[string]any
			for i, f := range from {
				if f.says == before {
					some = append(some, map[string]any{"i": i, "id": f.id, "common": f.common, "before": names(f.before)})
				}
			}
			if len(some) == 0 {
				continue
			}
			found, err := q.ask(ctx, some, end, says-before, limit+len(had), counts)
			if err != nil {
				return nil, err
			}
			for _, r := range found {
				if is := [2]string{from[r.from].id, r.address}; !had[is] {
					had[is] = true
					r.says = says
					here = append(here, r)
				}
			}
		}
		slices.SortFunc(here, func(a, b reached) int {
			return cmp.Or(cmp.Compare(from[a.from].common, from[b.from].common), cmp.Compare(from[a.from].address, from[b.from].address), cmp.Compare(a.common, b.common), cmp.Compare(a.address, b.address))
		})
		all = append(all, here...)
	}
	return all[:min(len(all), limit)], nil
}

// ask gives the ends that are so many steps away from each start, or fewer. The parts of the question that differ are written into
// it, and what is of a person is a parameter: numbers of sets and sources, keys, kinds. They are in one map, because Neo4j makes
// another plan for a list of another size.
func (q *question) ask(ctx context.Context, from []map[string]any, end memory.End, says, limit int, counts bool) ([]reached, error) {
	// What is not used stays out of the question: each part of it is looked at for each relation. Both or none, because each
	// question that differs needs a plan of its own.
	usable := func(r string) string {
		if len(q.Seen.May)+len(q.Seen.Not) == 0 {
			return r + ".set IN $q.sets"
		}
		return "(" + r + ".set IN $q.sets OR " + r + ".source IN $q.may) AND NOT " + r + ".source IN $q.not"
	}
	n, before := 0, len(from[0]["before"].([]string)) > 0
	thing := func() string {
		n++
		if !before {
			return ""
		}
		return fmt.Sprintf("n%d WHERE NOT n%d IN before", n, n)
	}
	// A thing and its name are one, and it is no step from one to the other. A name of two says of neither that it is the one.
	called := func(least int) string {
		to := thing()
		r := fmt.Sprintf("c%d", n)
		return fmt.Sprintf("(()-[%s:CALLED WHERE %s AND COUNT { WITH endNode(%s) AS x MATCH (x)<-[c:CALLED]-() WHERE %s RETURN c } = 1]-(%s)){%d,2}", r, usable(r), r, usable("c"), to, least)
	}
	said := func(least int) string {
		to := thing()
		r := fmt.Sprintf("s%d", n)
		return fmt.Sprintf("(()-[%s:SAYS WHERE %s.kind IN $q.kinds AND %s]-(%s)){%d,1}", r, r, usable(r), to, least)
	}
	way := called(0) + said(1) + called(0)
	for range says - 1 {
		way += said(0) + called(0)
	}
	// Without the word on the first line Neo4j can look for all things that are an end first, and then for the way to each of them
	// alone: forty times as long with a thousand documents.
	mode, is := "CYPHER statefulShortestPlanningMode=all_if_possible\n", ""
	switch {
	case end.Sort != "":
		is = "EXISTS { (b)<-[l:SAYS|CALLED WHERE l.sort = $q.sort AND (l.kind IN $q.kinds OR l.kind = 'called') AND " + usable("l") + "]-() }"
	case len(end.At) > 0:
		mode, is = "", "b.id IN $q.at"
	default:
		is = "b.kind IN $q.ends AND " + usable("b")
	}
	common, not := "0", "[]"
	if counts {
		common = "COUNT { (b)<-[l:SAYS WHERE l.kind IN $q.kinds AND " + usable("l") + "]-() }"
	}
	if before {
		not = "COLLECT { MATCH (x:AgenityThing) WHERE x.id IN one.before RETURN x }"
	}
	at := make([]string, len(end.At))
	for i, a := range end.At {
		at[i] = key(q.Index, q.Project, a)
	}
	found, err := q.run(ctx, mode+`UNWIND $q.from AS one
MATCH (a:AgenityThing {id: one.id})
WITH one, a, `+not+` AS before
MATCH p = SHORTEST 1 (a)`+way+`(b)
WITH one, a, b, p, before WHERE `+is+` AND b <> a AND NOT b IN before AND NOT EXISTS { (a)`+called(1)+`(b) }
WITH one, a, b, p, `+common+` AS common ORDER BY one.common, a.address, common, b.address LIMIT $limit
RETURN one.i, b.address, common, [x IN relationships(p) | x.id], [x IN nodes(p) | x.id]`,
		map[string]any{"limit": limit, "q": map[string]any{"from": from, "kinds": names(q.Kinds), "sets": numbers(q.Seen.Sets), "may": numbers(q.Seen.May), "not": numbers(q.Seen.Not), "sort": end.Sort, "at": at, "ends": names(end.Kinds)}})
	if err != nil {
		return nil, err
	}
	all := make([]reached, len(found))
	for i, f := range found {
		n, _ := f.Values[0].(int64)
		all[i].from = int(n)
		all[i].address, _ = f.Values[1].(string)
		all[i].common, _ = f.Values[2].(int64)
		way, _ := f.Values[3].([]any)
		for _, r := range way {
			id, _ := r.(int64)
			all[i].way = append(all[i].way, id)
		}
		things, _ := f.Values[4].([]any)
		for _, t := range things {
			id, _ := t.(string)
			all[i].things = append(all[i].things, id)
		}
	}
	return all, nil
}

// numbers and names are lists that are never null: with null each part of a question is unknown.
func numbers(all []int64) []int64 { return append([]int64{}, all...) }
func names(all []string) []string { return append([]string{}, all...) }
