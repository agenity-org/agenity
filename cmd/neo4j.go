package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/neo4jd"
)

var neo4jSettings = neo4jd.Settings{Say: log.Printf}

var neo4jAlive, neo4jAt string

var neo4jCmd = &cobra.Command{
	Use:    "neo4j -- <what starts Neo4j>",
	Short:  "The small program that runs Neo4j Community on Kubernetes and copies its data once a day (used by the Helm chart; not interactive)",
	Hidden: true,
	Args:   cobra.MinimumNArgs(1),
	RunE:   func(_ *cobra.Command, args []string) error { return runNeo4j(args) },
}

func init() {
	f, s := neo4jCmd.Flags(), &neo4jSettings
	f.StringVar(&neo4jAlive, "alive", ":7474", "where Kubernetes asks whether it is alive")
	f.StringVar(&s.Bolt, "bolt", "127.0.0.1:7687", "where Neo4j answers")
	f.StringVar(&s.Admin, "admin", "neo4j-admin", "the program that makes a copy and plays it back")
	f.StringVar(&s.Password, "password-file", "", "the file with the password")
	f.StringVar(&s.Auth, "auth-file", "", "the file that is written for Neo4j, with its user in front of the password")
	f.StringVar(&s.Copies, "copies", "", "the folder for the copies. None are made without one")
	f.StringVar(&neo4jAt, "at", "02:00", "the time of the day for the copy, UTC")
	f.IntVar(&s.Keeps, "keep", 7, "so many copies stay")
	f.StringVar(&s.Back, "play-back", "", "the name of a copy that takes the place of what is there now. This happens once")
	rootCmd.AddCommand(neo4jCmd)
}

func runNeo4j(start []string) error {
	s := neo4jSettings
	if s.Password == "" || s.Auth == "" || s.Keeps < 1 {
		return errors.New("--password-file and --auth-file are needed, and --keep is 1 or more: the Helm chart gives them")
	}
	at, err := time.Parse("15:04", neo4jAt)
	if err != nil {
		return fmt.Errorf("--at: %q is not a time of the day: it is like 02:00", neo4jAt)
	}
	s.At, s.Start = time.Duration(at.Hour())*time.Hour+time.Duration(at.Minute())*time.Minute, start
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	server := &neo4jd.Server{Settings: s}
	alive := &http.Server{Addr: neo4jAlive, Handler: server, ReadHeaderTimeout: 10 * time.Second}
	ended := make(chan error, 2)
	go func() { ended <- fmt.Errorf("where Kubernetes asks: %w", alive.ListenAndServe()) }()
	go func() { ended <- server.Run(ctx) }()
	return <-ended
}
