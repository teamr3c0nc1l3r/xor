package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/earendil-works/xor/xor-agent/session"
)

// ---------------------------------------------------------------------------
// Flag validation
// ---------------------------------------------------------------------------

// validateSessionFlags checks for conflicting session flags and exits with an
// error if mutually exclusive flags are combined.
func validateSessionFlags(flags CLIFlags) {
	// Count how many session selection flags are active.
	activeCount := 0
	if flags.Resume {
		activeCount++
	}
	if flags.Continue {
		activeCount++
	}
	if flags.SessionID != "" {
		activeCount++
	}
	if flags.ForkID != "" {
		activeCount++
	}

	if activeCount > 1 {
		fmt.Fprintln(os.Stderr, "xor: conflicting session flags:")
		fmt.Fprintln(os.Stderr, "  Choose one of:")
		fmt.Fprintln(os.Stderr, "    --resume / -r       Interactive session picker")
		fmt.Fprintln(os.Stderr, "    --continue / -c     Continue most recent session")
		fmt.Fprintln(os.Stderr, "    --session <id>      Open specific session")
		fmt.Fprintln(os.Stderr, "    --fork <id>         Fork from existing session")
		os.Exit(1)
	}

	if flags.NoSession && activeCount > 0 {
		fmt.Fprintln(os.Stderr, "xor: --no-session cannot be combined with session selection flags")
		os.Exit(1)
	}

	if flags.ListSessions && activeCount > 0 {
		fmt.Fprintln(os.Stderr, "xor: --list-sessions cannot be combined with session selection flags")
		os.Exit(1)
	}
}

// ---------------------------------------------------------------------------
// Session command dispatch
// ---------------------------------------------------------------------------

// handleSessionCommands processes session-related CLI flags and returns the
// resolved session. It handles:
//
//	--list-sessions  → prints a table and exits (os.Exit(0))
//	--no-session     → returns nil (ephemeral mode)
//	--resume / -r    → interactive picker
//	--continue / -c  → most recent session
//	--session <id>   → open by ID (with prefix match fallback)
//	--fork <id>      → fork from existing session
//	(default)        → create a brand new session
//
// If the store is nil — which should only happen when --no-session is active —
// it returns nil.
func handleSessionCommands(store *session.JSONLStore, flags CLIFlags) *session.Session {
	// --no-session: ephemeral mode, no store needed.
	if flags.NoSession {
		return nil
	}

	// --list-sessions: print and exit.
	if flags.ListSessions {
		listAllSessions(store)
		return nil // unreachable — listAllSessions calls os.Exit
	}

	ctx := context.Background()
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	// Determine which session action to take.
	// Priority: --session > --fork > --continue > --resume > default (new).
	switch {
	case flags.SessionID != "":
		return openSession(ctx, store, flags.SessionID)

	case flags.ForkID != "":
		return forkSession(ctx, store, flags.ForkID, cwd)

	case flags.Continue:
		return continueRecentSession(ctx, store, cwd)

	case flags.Resume:
		return resumeSessionInteractive(ctx, store, cwd)

	default:
		// No session flag — create a new session.
		return createNewSession(ctx, store, cwd)
	}
}

// ---------------------------------------------------------------------------
// --list-sessions
// ---------------------------------------------------------------------------

// listAllSessions queries the store for all sessions and prints a table.
func listAllSessions(store *session.JSONLStore) {
	ctx := context.Background()

	summaries, err := store.Find(ctx, session.SessionFilter{Limit: 100})
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: list sessions: %v\n", err)
		os.Exit(1)
	}

	if len(summaries) == 0 {
		fmt.Println("No sessions found.")
		os.Exit(0)
	}

	// Print header.
	fmt.Println()
	fmt.Printf("%-40s %-6s %-20s %-10s  Name\n", "Session ID", "Msgs", "Last Updated", "CWD")
	fmt.Println(strings.Repeat("─", 110))

	for _, s := range summaries {
		id := string(s.ID)
		if len(id) > 39 {
			id = id[:36] + "..."
		}
		name := s.Name
		if name == "" {
			name = "(unnamed)"
		}
		cwd := s.CWD
		if len(cwd) > 18 {
			cwd = "..." + cwd[len(cwd)-15:]
		}
		updated := s.UpdatedAt.Format(time.DateOnly)

		if s.ParentID != "" {
			name = "↳ " + name
		}

		fmt.Printf("%-40s %-6d %-20s %-10s  %s\n",
			id, s.MessageCount, updated, cwd, name)
	}
	fmt.Println()
	fmt.Printf("(%d session(s) found)\n", len(summaries))
}

// ---------------------------------------------------------------------------
// --session <id>
// ---------------------------------------------------------------------------

// openSession opens a session by ID. It first tries an exact match, then
// falls back to prefix matching across all sessions.
func openSession(ctx context.Context, store *session.JSONLStore, idStr string) *session.Session {
	// Try exact match first.
	sess, err := store.Open(ctx, session.SessionID(idStr))
	if err == nil {
		return sess
	}

	// Fall back to prefix match.
	summaries, err := store.Find(ctx, session.SessionFilter{IDPrefix: idStr, Limit: 1})
	if err != nil || len(summaries) == 0 {
		fmt.Fprintf(os.Stderr, "xor: session %q not found\n", idStr)
		os.Exit(1)
	}

	sess, err = store.Open(ctx, summaries[0].ID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: session open %s: %v\n", summaries[0].ID, err)
		os.Exit(1)
	}
	return sess
}

// ---------------------------------------------------------------------------
// --fork <id>
// ---------------------------------------------------------------------------

// forkSession opens the parent session and creates a new session forked from
// it. The new session inherits the parent's message history and carries a
// ParentID link for lineage tracking.
func forkSession(ctx context.Context, store *session.JSONLStore, parentIDStr, cwd string) *session.Session {
	// Resolve the parent session.
	parent := openSession(ctx, store, parentIDStr)

	// Create a new session linked to the parent.
	sess, err := store.Create(ctx, cwd, parent.ID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: session fork create: %v\n", err)
		os.Exit(1)
	}

	// Copy the parent's messages into the forked session so the agent
	// starts with the full conversation history.
	for _, msg := range parent.Messages() {
		e := session.MessageEntry(sess.LeafID, msg)
		sess.AppendEntry(e)
	}

	// Persist the copied entries.
	if err := store.Save(ctx, sess); err != nil {
		fmt.Fprintf(os.Stderr, "xor: session fork save: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Forked session %s from %s (%d messages copied)\n",
		sess.ID, parent.ID, len(parent.Messages()))
	return sess
}

// ---------------------------------------------------------------------------
// --continue / -c
// ---------------------------------------------------------------------------

// continueRecentSession opens the most recent session globally. If no sessions
// exist, it creates a new one.
func continueRecentSession(ctx context.Context, store *session.JSONLStore, cwd string) *session.Session {
	summary, err := store.Recent(ctx)
	if err != nil {
		// No sessions yet — start a new one.
		return createNewSession(ctx, store, cwd)
	}

	sess, err := store.Open(ctx, summary.ID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: session open %s: %v\n", summary.ID, err)
		return createNewSession(ctx, store, cwd)
	}

	name := sess.Name
	if name == "" {
		name = "(unnamed)"
	}
	fmt.Printf("Continuing session %s (%s, %d messages)\n",
		sess.ID, name, len(sess.Messages()))
	return sess
}

// ---------------------------------------------------------------------------
// --resume / -r
// ---------------------------------------------------------------------------

// resumeSessionInteractive lists recent sessions and lets the user pick one
// interactively. If no sessions exist or the user picks 0, a new session is
// created.
func resumeSessionInteractive(ctx context.Context, store *session.JSONLStore, cwd string) *session.Session {
	summaries, err := store.Find(ctx, session.SessionFilter{Limit: 20})
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: session list: %v\n", err)
		return createNewSession(ctx, store, cwd)
	}

	if len(summaries) == 0 {
		fmt.Println("No sessions found. Starting a new session.")
		return createNewSession(ctx, store, cwd)
	}

	fmt.Println()
	fmt.Println("Recent sessions:")
	for i, s := range summaries {
		name := s.Name
		if name == "" {
			name = "(unnamed)"
		}
		cwdStr := s.CWD
		if len(cwdStr) > 50 {
			cwdStr = "..." + cwdStr[len(cwdStr)-47:]
		}
		updated := s.UpdatedAt.Format("2006-01-02 15:04")
		forkMark := ""
		if s.ParentID != "" {
			forkMark = " (fork)"
		}
		fmt.Printf("  %2d. %s  %s%s\n", i+1, updated, name, forkMark)
		fmt.Printf("      %s  [%d messages]\n", cwdStr, s.MessageCount)
	}
	fmt.Println()
	fmt.Print("Select session (1–", len(summaries), ") or 0 for new: ")

	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		fmt.Println()
		return createNewSession(ctx, store, cwd)
	}
	line = strings.TrimSpace(line)

	choice, err := strconv.Atoi(line)
	if err != nil || choice < 1 || choice > len(summaries) {
		return createNewSession(ctx, store, cwd)
	}

	sess, err := store.Open(ctx, summaries[choice-1].ID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: session open: %v\n", err)
		return createNewSession(ctx, store, cwd)
	}

	name := sess.Name
	if name == "" {
		name = "(unnamed)"
	}
	fmt.Printf("Resumed session %s (%s, %d messages)\n",
		sess.ID, name, len(sess.Messages()))
	return sess
}

// ---------------------------------------------------------------------------
// Default: new session
// ---------------------------------------------------------------------------

// createNewSession creates a fresh session in the store.
func createNewSession(ctx context.Context, store *session.JSONLStore, cwd string) *session.Session {
	sess, err := store.Create(ctx, cwd, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "xor: session create: %v\n", err)
		// Non-fatal — continue without session persistence.
		return nil
	}
	return sess
}
