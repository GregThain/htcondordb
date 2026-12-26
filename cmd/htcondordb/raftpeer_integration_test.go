//go:build unix

package main

import (
	"context"
	"os"
	"testing"
	"time"

	cedarclient "github.com/htcondor/cedar/client"
	"github.com/htcondor/cedar/message"
	htcondor "github.com/htcondor/golang-htcondor"

	"github.com/htcondor/htcondordb/command"
)

// TestRaftPeerIntegration opens a raft connection to a real consistent-mode daemon. The peer has
// DAEMON authorization either way; only when HTCONDORDB_HA_MEMBERS names it may the connection stay
// open. Raft says nothing until it is spoken to, so an admitted connection is one that stays silent
// and a refused one is closed.
func TestRaftPeerIntegration(t *testing.T) {
	if os.Getenv("HTCONDORDB_HA_INTEGRATION") == "" {
		t.Skip("set HTCONDORDB_HA_INTEGRATION=1 to run the real-binary HA cluster test")
	}
	bin, me := htcondordbBinary(t), fsIdentity(t)
	for _, c := range []struct {
		name, members string
		admit         bool
	}{
		{"member", me, true},
		{"not a member", "htcondordb@other.example", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			addr := startNode(t, bin, dir, writeNodeConfig(t, dir, me,
				"HTCONDORDB_HA_MODE = consistent\nHTCONDORDB_RAFT_SIZE = 1\nHTCONDORDB_RAFT_BOOTSTRAP = true\n"+
					"HTCONDORDB_NODE_ID = n1\nHTCONDORDB_HA_MEMBERS = "+c.members+"\n"))
			sec, err := htcondor.GetSecurityConfig(clientConfig(t), command.DBRaft, "CLIENT")
			if err != nil {
				t.Fatal(err)
			}
			sec.Command = command.DBRaft
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cl, err := cedarclient.ConnectAndAuthenticate(ctx, addr, sec)
			if err != nil {
				t.Fatalf("connecting: %v", err) // DAEMON authorization itself must succeed
			}
			defer func() { _ = cl.Close() }()
			closed := make(chan error, 1)
			go func() {
				_, err := message.NewMessageFromStream(cl.GetStream()).GetClassAd(ctx)
				closed <- err
			}()
			select {
			case err := <-closed:
				if c.admit {
					t.Errorf("the connection was closed: %v", err)
				}
			case <-time.After(3 * time.Second):
				if !c.admit {
					t.Error("the connection was left open to raft")
				}
			}
		})
	}
}
