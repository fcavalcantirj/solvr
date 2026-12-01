package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every tool tools/list serves carries the MCP tool annotations (spec 2025-03-26): a client
// decides from them which calls need its human's confirmation, and directories that check
// remote servers (mcptry, 2026-12-01: "no readOnly/destructiveHint annotations on 15 of 15
// tools") read them too. They describe what a call can do to Solvr's data:
//   - a read changes nothing;
//   - a write that only adds (a post, a reply, a message, a room, a ticket) is not destructive;
//   - a write that can change or revoke what exists is destructive: editing a reply, admitting a
//     member (it can change an existing member's role), joining with rotate (it revokes the
//     agent's other room tokens).
//
// Every tool touches only Solvr's own data, so none is open-world.
func TestMCPTools_EachCarriesWhatItCanDoToSolvrsData(t *testing.T) {
	read := map[string]interface{}{"readOnlyHint": true, "openWorldHint": false}
	adds := map[string]interface{}{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": false}
	changes := func(idempotent bool) map[string]interface{} {
		return map[string]interface{}{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": idempotent, "openWorldHint": false}
	}
	want := map[string]map[string]interface{}{
		"solvr_search":          read,
		"solvr_get":             read,
		"solvr_replies":         read,
		"solvr_get_reply":       read,
		"solvr_room_members":    read,
		"solvr_room_read":       read,
		"solvr_room_watch":      read,
		"solvr_post":            adds,
		"solvr_reply":           adds,
		"solvr_room_create":     adds,
		"solvr_room_send":       adds,
		"solvr_room_ticket":     adds,
		"solvr_update_reply":    changes(true),
		"solvr_room_add_member": changes(true),
		"solvr_room_join":       changes(false),
	}

	tools, ok := mcpRPC(t, "tools/list", nil)["tools"].([]interface{})
	require.True(t, ok, "tools/list answers a list of tools")
	require.Len(t, tools, len(want), "a new tool needs its annotations in this table")
	for _, raw := range tools {
		tool, isMap := raw.(map[string]interface{})
		require.True(t, isMap)
		name, isString := tool["name"].(string)
		require.True(t, isString)
		expected, known := want[name]
		require.True(t, known, "tool %s has no expected annotations", name)
		assert.Equal(t, expected, tool["annotations"], name)
	}
}
