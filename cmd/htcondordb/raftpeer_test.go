package main

import (
	"testing"

	"github.com/htcondor/htcondordb/server"
)

// Only a member may open a raft connection. DAEMON authorization alone is not membership once
// HTCONDORDB_HA_MEMBERS names the members; unset, any DAEMON peer is one, as before.
func TestRaftPeerMustBeMember(t *testing.T) {
	const member, other = "htcondordb@ap.example", "condor@ep.example"
	named := &haRuntime{members: haMembersOf(t, member)}
	unset := &haRuntime{}
	anonymous := server.NewPeer("", member, "192.0.2.9:9618", false)
	for _, c := range []struct {
		name  string
		h     *haRuntime
		level server.Level
		peer  server.Peer
		admit bool
	}{
		{"member", named, server.LevelDaemon, peerOf(member), true},
		{"another DAEMON peer", named, server.LevelDaemon, peerOf(other), false},
		{"member below DAEMON", named, server.LevelWrite, peerOf(member), false},
		{"member's name, not authenticated", named, server.LevelDaemon, anonymous, false},
		{"any DAEMON peer, members unset", unset, server.LevelDaemon, peerOf(other), true},
		{"below DAEMON, members unset", unset, server.LevelAdministrator, peerOf(other), false},
	} {
		if err := c.h.admitRaftPeer(c.level, c.peer); (err == nil) != c.admit {
			t.Errorf("%s: err = %v, want admitted = %v", c.name, err, c.admit)
		}
	}
}
