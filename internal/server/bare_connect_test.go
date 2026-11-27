package server_test

import (
	"context"
	"net"
	"testing"
	"time"

	"nperf/internal/proto"
	"nperf/internal/server"
	"nperf/internal/testutil"
	"nperf/internal/version"
)

// Conectar al puerto de medida y cerrar sin handshake (sondeo de ping) no ocupa turno ni cola.
func TestBareConnectDoesNotTakeTurnOrQueue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ln, uc := testutil.Listen(t)
	srv := server.New(server.WithUDPConn(uc))
	go func() { testutil.ServeErr(t, ctx, srv.Serve(ctx, ln)) }()

	for i := 0; i < 5; i++ {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		state, q := srv.Status()
		if state == proto.StateAvailable && q == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("estado tras conexiones vacías: %s, cola %d", state, q)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Un cliente real obtiene el turno de inmediato.
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	codec := proto.NewCodec(c)
	if _, err := proto.ClientHandshake(codec, "", version.Current); err != nil {
		t.Fatal(err)
	}
	if err := codec.Write(proto.Message{Type: proto.TypeTurn}); err != nil {
		t.Fatal(err)
	}
	for {
		m, err := codec.Read()
		if err != nil {
			t.Fatalf("esperando ready: %v", err)
		}
		if m.Type == proto.TypeQueue {
			t.Fatal("el cliente fue encolado")
		}
		if m.Type == proto.TypeReady {
			return
		}
	}
}
