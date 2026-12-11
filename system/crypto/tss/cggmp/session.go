// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cggmp

import (
	"fmt"
	"sync"
	"time"

	"github.com/33cn/chain33/system/crypto/tss"
	"github.com/getamis/alice/types"
)

// Backend is the alice protocol core that consumes incoming messages.
// Both the cggmp DKG/refresh/sign cores embed alice types.MessageMain and therefore
// implement AddMessage(senderID, msg).
type Backend interface {
	AddMessage(senderID string, msg types.Message) error
}

type sessionCore struct {
	// mu serialises AddMessage calls into this session's backend. The registry lock only guards
	// the map, so a protocol core doing an expensive round (Paillier generation, DKG rounds) does
	// not block message handling for every other session. Exception: registerSession flushes its
	// buffered batch while holding the registry write lock and calls the core under it, so other
	// sessions' lookups wait for that flush — a known, bounded window (registration is rare and the
	// batch is capped by maxPendingMessagesPerSession).
	mu      sync.Mutex
	backend Backend
	// participants is the participant set of this round, immutable after registration. alice's
	// CGGMP cores pass incoming messages through EchoMsgMain, which attributes a message by its
	// own Id field (honest nodes echo it, and the core then treats the echoed Id as the sender)
	// rather than by the transport peer id it was delivered with. The allowlist is what closes
	// that hole: a connected peer outside the round cannot contribute a message at all, so it
	// cannot forge another participant's Id by getting an honest node to echo it.
	participants map[string]struct{}
}

// isParticipant reports whether peerID belongs to this round.
func (s *sessionCore) isParticipant(peerID string) bool {
	_, ok := s.participants[peerID]
	return ok
}

// pendingMessage is a buffered message together with the transport-authenticated peer id it
// arrived from. The peer id is captured at arrival time because the message is flushed into the
// alice core only once the local session is registered, when the transport identity is no
// longer available.
type pendingMessage struct {
	peerID string
	msg    types.Message
	// at is when the message was buffered. The first message of a buffer gives the buffer its age.
	at time.Time
}

// The session registry is per-process: in a real deployment every TSS node is its own
// process, so the same protocol|sessionID key does not collide across nodes. This mirrors
// the gg18 wrapper. CGGMP keeps a private registry so GG18 and CGGMP sessions coexist.
var (
	sessionsMu                   sync.RWMutex
	sessions                     = make(map[string]*sessionCore)
	maxPendingSessions           = 100
	pendingMessages              = make(map[string][]pendingMessage, maxPendingSessions)
	maxPendingMessagesPerSession = 32
	// pendingSessionTTL bounds the age of the first message in a buffer for a session that no local
	// Process* owns (it is the age, not the idle time: a buffer that keeps receiving messages still
	// expires by its first one). Such a buffer can only belong to a round that already ended
	// (plugin-side signing session names are unique per attempt, so the overwritten name is never
	// registered again and its late messages are never consumed). Without a bound these leftovers
	// fill the map and new sessions are refused once maxPendingSessions is reached. A round that is
	// still running is protected by the runningSessions check below, not by this value.
	pendingSessionTTL = 10 * time.Minute

	// runningSessions holds the protocol|sessionID keys with a Process* call in flight in this
	// process. One session id names one round, so two concurrent attempts are never legitimate:
	// the second would reset the first one's ppk collector (beginPPKSession deletes it) and both
	// would fail. Reject the second attempt up front instead.
	runningSessions = make(map[string]struct{})
)

// beginSessionRun claims protocol|sessionID for the calling Process*. It must be paired with
// endSessionRun (defer) on every return path.
func beginSessionRun(protocol, sessionID string) error {
	id := tss.ComposeProtocol(protocol, sessionID)
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	if _, running := runningSessions[id]; running {
		return fmt.Errorf("%w: %s", errSessionRunning, id)
	}
	runningSessions[id] = struct{}{}
	return nil
}

func endSessionRun(protocol, sessionID string) {
	id := tss.ComposeProtocol(protocol, sessionID)
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	delete(runningSessions, id)
}

// addMessage hands an incoming tss message to the alice core of its session. peerID is the
// transport-authenticated sender (the libp2p peer id the message arrived from, i.e.
// tss.MessageWrapper.PeerID), never the message's own Id field.
//
// It is not enough to prefer the transport id: every CGGMP core wraps its message main in alice's
// EchoMsgMain, which ignores the senderID argument, keys its echo table by msg.Id, and hands the
// core m.originalMsg.GetId() as the sender once NumPeers copies agree. A connected peer outside
// the round could therefore send a body with Id=<victim>, have the honest nodes echo it, and be
// processed as that participant (DoS: the round fails once the real message arrives with a
// different hash). The participant allowlist below is what actually binds a message to a
// participant: a peer id outside the round is rejected before the core ever sees it. (The GG18
// wrapper relies on alice's MsgMain, which does compare senderID with msg.Id.)
func addMessage(protocol, sessionID, peerID string, msg types.Message) error {
	if peerID == "" {
		// Without a transport-authenticated identity there is nothing to attribute the message
		// to; falling back to msg.Id would be trusting attacker-controlled data.
		return errMissingPeerID
	}
	id := tss.ComposeProtocol(protocol, sessionID)
	// Look the session up under the registry lock, but hand the message to the core *after*
	// releasing it: the per-session lock below keeps one session's AddMessage calls serialised,
	// while other sessions stay free to make progress.
	sessionsMu.RLock()
	session, ok := sessions[id]
	sessionsMu.RUnlock()
	if ok {
		return session.add(peerID, msg)
	}

	sessionsMu.Lock()
	// Re-check under the write lock: a session may have been registered between the read above
	// and this acquisition. Buffering it for a session that is already live would leave the
	// message unflushed for ever.
	if session, ok := sessions[id]; ok {
		sessionsMu.Unlock()
		return session.add(peerID, msg)
	}
	defer sessionsMu.Unlock()
	if len(pendingMessages[id]) >= maxPendingMessagesPerSession {
		return fmt.Errorf("addMessage max pending messages reached")
	}
	now := time.Now()
	// Opening a new buffer sweeps expired ones: O(n), n <= maxPendingSessions. A buffer expires
	// when its first message is older than pendingSessionTTL; a round that is still running owns a
	// registration in runningSessions and is never swept. At the cap with nothing expired the new
	// message is refused rather than evicting a fresh buffer: deleting a buffer that already
	// accepted messages is remote-controllable silent data loss, while a refusal is visible to the
	// caller and self-heals once the leftovers expire.
	if _, buffered := pendingMessages[id]; !buffered {
		if evicted := evictExpiredPendingLocked(now); len(evicted) > 0 {
			sample := evicted
			if len(sample) > 5 {
				sample = sample[:5]
			}
			log.Info("addMessage evicted expired pending sessions", "count", len(evicted),
				"sample", sample, "pending", len(pendingMessages))
		}
		if len(pendingMessages) >= maxPendingSessions {
			log.Warn("addMessage max pending sessions reached, drop message",
				"session", sessionID, "peerID", peerID)
			return fmt.Errorf("addMessage max pending sessions reached")
		}
	}
	pendingMessages[id] = append(pendingMessages[id], pendingMessage{peerID: peerID, msg: msg, at: now})
	return nil
}

// evictExpiredPendingLocked drops pending buffers whose first message is older than
// pendingSessionTTL and that no local Process* is running. runningSessions is what makes a buffer
// active: a session that is still registering must keep its buffered messages. A fresh buffer is
// never dropped, so a flood of random session ids can only fill the map, not delete accepted
// messages. sessionsMu must be held. Returns the ids that were dropped.
func evictExpiredPendingLocked(now time.Time) []string {
	var evicted []string
	for id, msgs := range pendingMessages {
		if _, running := runningSessions[id]; running {
			continue
		}
		// The slice is only ever appended to, so a zero length can only come from a future
		// placeholder entry; drop it rather than indexing it below.
		if len(msgs) == 0 || now.Sub(msgs[0].at) >= pendingSessionTTL {
			delete(pendingMessages, id)
			evicted = append(evicted, id)
		}
	}
	return evicted
}

// add serialises AddMessage calls for one session. removeSession only drops the registry entry;
// the core pointer stays valid, so a message that raced with removal is still handled by the
// (possibly stopped) core rather than dereferencing freed memory.
//
// Messages from peers outside the round are dropped here: see the comment on addMessage.
func (s *sessionCore) add(peerID string, msg types.Message) error {
	if !s.isParticipant(peerID) {
		log.Warn("sessionCore.add drop message from non-participant", "peerID", peerID)
		return errPeerNotParticipant
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.backend.AddMessage(peerID, msg)
}

// registerSession binds backend to protocol|sessionID and flushes the messages that were buffered
// for it while no session was registered.
//
// Registration is all-or-nothing. A session id has to be reusable after a failed round: the DKG
// session name is a constant shared by every participant (alice derives the DKG ZK challenges from
// the sid, so the names must match across nodes — a per-node retry-unique name would split the
// group into different rounds), which means the retry loop that restarts a failed DKG calls this
// with exactly the same id again. Registering the backend *before* the flush therefore left a
// half-registered session behind on a flush error, and every later attempt then failed with
// "session already registered" — a node that timed out once never came back (2026-09-19 E2E:
// all four participants wedged this way after a single DKG timeout). Roll the entry back instead.
//
// The buffered batch is taken out of the map before the flush, so it is consumed either way: a
// message the core rejects means the batch mixes two rounds (alice's echo layer keys messages by
// (type, sender) and rejects a second, different body with ErrDifferentHash), and the rest of that
// batch is no more trustworthy than the message that failed. Dropping it makes the next attempt
// start from a clean slate instead of failing on the same stale batch for ever.
func registerSession(protocol, sessionID string, backend Backend, participants []string) error {
	id := tss.ComposeProtocol(protocol, sessionID)
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	_, ok := sessions[id]
	if ok {
		return fmt.Errorf("session already registered")
	}
	allowed := make(map[string]struct{}, len(participants))
	for _, peerID := range participants {
		allowed[peerID] = struct{}{}
	}
	pending := pendingMessages[id]
	delete(pendingMessages, id)
	sessions[id] = &sessionCore{
		backend:      backend,
		participants: allowed,
	}
	// flush buffer messages
	for _, pendingMsg := range pending {
		// The participant set is only known now, so a message buffered before registration is
		// filtered here rather than at arrival time (addMessage cannot know the round's members
		// yet). Dropping it silently is correct: it could never have been a contribution to this
		// round.
		if _, member := allowed[pendingMsg.peerID]; !member {
			log.Warn("registerSession drop buffered message from non-participant",
				"session", sessionID, "peerID", pendingMsg.peerID)
			continue
		}
		err := backend.AddMessage(pendingMsg.peerID, pendingMsg.msg)
		if err != nil {
			log.Error("registerSession", "session", sessionID, "Cannot add pending message to core, err", err)
			delete(sessions, id)
			return err
		}
	}
	return nil
}

// removeSession unregisters a finished (or failed) session and drops anything still buffered for
// it. A session id names one round: leftovers of the round that just ended must never be flushed
// into the next one, where they arrive as a second, conflicting body for the same (message type,
// sender) and break it (see registerSession). This mirrors the ppk registry in handlers.go, which
// clears its buffer in removePPKCollector for the same reason.
func removeSession(protocol, sessionID string) {
	id := tss.ComposeProtocol(protocol, sessionID)
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	delete(sessions, id)
	delete(pendingMessages, id)
}
