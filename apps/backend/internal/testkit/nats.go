package testkit

import (
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

const startTimeout = 30 * time.Second

func NATS(tb testing.TB) *nats.Conn {
	tb.Helper()
	s, err := natsserver.NewServer(
		&natsserver.Options{DontListen: true, JetStream: true, StoreDir: tb.TempDir(), NoSigs: true},
	)
	if err != nil {
		tb.Fatalf("testkit.NATS: %v", err)
	}
	s.Start()
	tb.Cleanup(func() {
		s.Shutdown()
		s.WaitForShutdown()
	})
	if !s.ReadyForConnections(startTimeout) {
		tb.Fatal("testkit.NATS: the server did not start")
	}
	conn, err := nats.Connect("", nats.InProcessServer(s))
	if err != nil {
		tb.Fatalf("testkit.NATS: %v", err)
	}
	tb.Cleanup(conn.Close)
	return conn
}
