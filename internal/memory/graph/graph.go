// Package graph keeps a copy of the relations of the memory in a Neo4j, for people who look into it with its own tools
// (docs/adr/0061). It is filled from Agenity's own database, which answers every question itself, and nothing is lost with it. It has the addresses of the texts and the names in them, and no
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

var _ memory.Home = (*Store)(nil)

const (
	atMost   = 5 * time.Second // until it lets somebody in
	taking   = time.Minute     // for a portion
	rows     = 5000            // relations that are sent at once
	portion  = 1000            // things that are forgotten at once
	unseen   = 30              // days, after which an index belongs to nobody any more
	oldest   = 5               // an older one than 5.23 was never tried
	oldestOf = 23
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
