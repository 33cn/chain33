// Copyright Fuzamei Corp. 2018 All Rights Reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cggmp

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/33cn/chain33/system/crypto/tss"
	chaintypes "github.com/33cn/chain33/types"
	"github.com/getamis/alice/crypto/birkhoffinterpolation"
	"github.com/getamis/alice/crypto/elliptic"
	alicedkg "github.com/getamis/alice/crypto/tss/ecdsa/cggmp/dkg"
	alicetypes "github.com/getamis/alice/types"
	alicemsg "github.com/getamis/alice/types/message"
	siriuslog "github.com/getamis/sirius/log"
	"github.com/stretchr/testify/require"
)

// The tests below pin down who an incoming tss message is attributed to. The transport fills
// tss.MessageWrapper.PeerID with the libp2p peer the stream came from (system/p2p/dht/protocol/
// tss/tss.go) — the same peer id space the alice peer manager uses.
//
// The session layer cannot rely on alice to reject a forged attribution here: every CGGMP core
// wraps its message main in EchoMsgMain (alice crypto/tss/ecdsa/cggmp/{dkg,refresh,sign}), which
// ignores the senderID argument, keys its echo table by the message's own Id and, once NumPeers
// copies agree, hands the core that echoed Id as the sender. What actually binds a message to a
// participant is therefore the participant allowlist below: a peer outside the round is rejected
// before the core sees anything, so it can neither contribute nor get an honest node to echo a
// forged Id. GG18 differs — alice's MsgMain (used there) compares senderID with msg.Id itself.

// testParticipants is the participant set the registry tests send from. It must cover every peer
// id they use as a sender, otherwise the allowlist rejects the message the test is driving.
func testParticipants() []string {
	return []string{"peer-self", "peer-real", "peer-claimed", "peer-transport", "peer-a", "peer-b", "peer-x"}
}

// stubHandler is a minimal alice types.Handler. The sessions under test only consult MessageType;
// the remaining methods are never reached.
type stubHandler struct {
	msgType alicetypes.MessageType
}

func (h *stubHandler) MessageType() alicetypes.MessageType { return h.msgType }

func (h *stubHandler) GetRequiredMessageCount() uint32 { return 0 }

func (h *stubHandler) IsHandled(siriuslog.Logger, string) bool { return false }

func (h *stubHandler) HandleMessage(siriuslog.Logger, alicetypes.Message) error { return nil }

func (h *stubHandler) Finalize(siriuslog.Logger) (alicetypes.Handler, error) { return nil, nil }

type stubListener struct{}

func (stubListener) OnStateChanged(alicetypes.MainState, alicetypes.MainState) {}

// newAliceCore builds the same message main the alice CGGMP cores build: an EchoMsgMain wrapping a
// MsgMain (alice crypto/tss/ecdsa/cggmp/{dkg,refresh,sign}). Using the real one keeps the test
// honest about where the identity check does and does not happen.
func newAliceCore() *alicemsg.EchoMsgMain {
	msgType := alicetypes.MessageType(alicedkg.Type_Peer)
	inner := alicemsg.NewMsgMain("self", 4, stubListener{},
		&stubHandler{msgType: msgType}, msgType)
	return alicemsg.NewEchoMsgMain(inner, &stubPeerManager{self: "self", peers: []string{"peer-claimed"}})
}

// dkgMessage returns a valid alice cggmp dkg message whose body claims to come from id.
func dkgMessage(id string) *alicedkg.Message {
	return &alicedkg.Message{
		Type: alicedkg.Type_Peer,
		Id:   id,
		Body: &alicedkg.Message_Peer{Peer: &alicedkg.BodyPeer{}},
	}
}

// capturedMsg is one AddMessage call observed by captureBackend.
type capturedMsg struct {
	senderID string
	msg      alicetypes.Message
}

// captureBackend records what the session layer hands the protocol core.
type captureBackend struct {
	calls []capturedMsg
}

func (b *captureBackend) AddMessage(senderID string, msg alicetypes.Message) error {
	b.calls = append(b.calls, capturedMsg{senderID: senderID, msg: msg})
	return nil
}

// TestAddMessageRejectsNonParticipant is the regression test for the echo-path impersonation: a
// connected peer that is not part of the round sends a message whose body claims to be a
// participant. alice's EchoMsgMain would key it by that Id and have honest nodes echo it, so the
// rejection has to happen in the session layer. Both the live and the buffered path are covered —
// the buffered one because the participant set is only known once the local session registers.
func TestAddMessageRejectsNonParticipant(t *testing.T) {
	const (
		live       = "cggmp-session-non-participant-live"
		buffered   = "cggmp-session-non-participant-buffered"
		outsiderID = "peer-outsider"
	)

	// A real alice CGGMP core: the message must not reach EchoMsgMain at all.
	require.NoError(t, registerSession(DkgProtocol, live, newAliceCore(), testParticipants()))
	defer removeSession(DkgProtocol, live)
	require.ErrorIs(t, addMessage(DkgProtocol, live, outsiderID, dkgMessage("peer-claimed")),
		errPeerNotParticipant, "a non-participant must not reach the core")

	// Control: a participant's message still goes through.
	require.NoError(t, addMessage(DkgProtocol, live, "peer-claimed", dkgMessage("peer-claimed")))

	// Buffered path: the message arrives before the local session exists, so the allowlist can only
	// be applied at flush time.
	backend := &captureBackend{}
	require.NoError(t, addMessage(DkgProtocol, buffered, outsiderID, dkgMessage("peer-claimed")))
	require.NoError(t, registerSession(DkgProtocol, buffered, backend, testParticipants()))
	defer removeSession(DkgProtocol, buffered)
	require.Empty(t, backend.calls, "a buffered message from a non-participant must be dropped")
}

// TestAddMessageSenderIDIsTransportPeerID asserts the sender id the core receives is the transport
// peer id, not the (attacker-controlled) id in the message body.
func TestAddMessageSenderIDIsTransportPeerID(t *testing.T) {
	const sessionID = "cggmp-session-sender-id-source"
	backend := &captureBackend{}
	require.NoError(t, registerSession(DkgProtocol, sessionID, backend, testParticipants()))
	defer removeSession(DkgProtocol, sessionID)

	msg := dkgMessage("peer-claimed")
	require.NoError(t, addMessage(DkgProtocol, sessionID, "peer-transport", msg))

	require.Len(t, backend.calls, 1)
	require.Equal(t, "peer-transport", backend.calls[0].senderID)
	require.NotEqual(t, msg.GetId(), backend.calls[0].senderID)
	require.Equal(t, alicetypes.Message(msg), backend.calls[0].msg)

	// Every cggmp phase is wired the same way.
	for _, protocol := range []string{RefreshProtocol, SignProtocol} {
		phaseSession := sessionID + protocol
		phaseBackend := &captureBackend{}
		require.NoError(t, registerSession(protocol, phaseSession, phaseBackend, testParticipants()))
		require.NoError(t, addMessage(protocol, phaseSession, "peer-transport", dkgMessage("peer-claimed")))
		require.Len(t, phaseBackend.calls, 1)
		require.Equal(t, "peer-transport", phaseBackend.calls[0].senderID)
		removeSession(protocol, phaseSession)
	}
}

// TestAddMessageRejectsMissingPeerID asserts fail-closed behaviour: without a transport-
// authenticated peer id there is nothing to attribute the message to, so it must neither reach the
// core nor be buffered for a later session (where it would be flushed with no sender).
func TestAddMessageRejectsMissingPeerID(t *testing.T) {
	const (
		registered   = "cggmp-session-missing-peer-id"
		unregistered = "cggmp-session-missing-peer-id-unregistered"
	)
	backend := &captureBackend{}
	require.NoError(t, registerSession(DkgProtocol, registered, backend, testParticipants()))
	defer removeSession(DkgProtocol, registered)

	require.ErrorIs(t, addMessage(DkgProtocol, registered, "", dkgMessage("peer-claimed")),
		errMissingPeerID)
	require.Empty(t, backend.calls)

	require.ErrorIs(t, addMessage(DkgProtocol, unregistered, "", dkgMessage("peer-claimed")),
		errMissingPeerID)
	sessionsMu.RLock()
	_, buffered := pendingMessages[tss.ComposeProtocol(DkgProtocol, unregistered)]
	sessionsMu.RUnlock()
	require.False(t, buffered, "a message without an authenticated sender must not be buffered")
}

// TestBufferedMessageKeepsTransportPeerID covers the late-session path: a message arriving before
// the local session is registered is buffered, and the flush into the core must still attribute it
// to the peer it arrived from.
func TestBufferedMessageKeepsTransportPeerID(t *testing.T) {
	const sessionID = "cggmp-session-buffered-peer-id"
	require.NoError(t, addMessage(DkgProtocol, sessionID, "peer-transport", dkgMessage("peer-claimed")))

	backend := &captureBackend{}
	require.NoError(t, registerSession(DkgProtocol, sessionID, backend, testParticipants()))
	defer removeSession(DkgProtocol, sessionID)

	require.Len(t, backend.calls, 1)
	require.Equal(t, "peer-transport", backend.calls[0].senderID)
}

// blockingBackend blocks inside AddMessage until release is closed and signals when it has been
// entered, so a test can hold one session's handler busy deterministically (no sleeps).
type blockingBackend struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingBackend) AddMessage(string, alicetypes.Message) error {
	close(b.entered)
	<-b.release
	return nil
}

// TestAddMessageDoesNotBlockOtherSessions pins the scope of the registry lock: a backend busy in
// one session must not prevent another session's message from being dispatched. When addMessage
// held the global registry lock while calling the backend, session B waited for session A's
// expensive protocol round to finish.
func TestAddMessageDoesNotBlockOtherSessions(t *testing.T) {
	const (
		blockedSession = "cggmp-session-blocked"
		otherSession   = "cggmp-session-other"
	)
	blocker := &blockingBackend{entered: make(chan struct{}), release: make(chan struct{})}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(blocker.release) }) }
	require.NoError(t, registerSession(DkgProtocol, blockedSession, blocker, testParticipants()))
	defer removeSession(DkgProtocol, blockedSession)
	other := &captureBackend{}
	require.NoError(t, registerSession(DkgProtocol, otherSession, other, testParticipants()))
	defer removeSession(DkgProtocol, otherSession)
	// Registered after the removeSession defers so it runs first on t.Fatal: a failing assertion
	// must still unblock the busy session, otherwise the deferred removeSession calls would wait
	// for it for ever.
	defer release()

	blockedDone := make(chan error, 1)
	go func() {
		blockedDone <- addMessage(DkgProtocol, blockedSession, "peer-a", dkgMessage("peer-a"))
	}()
	select {
	case <-blocker.entered:
	case <-time.After(time.Second):
		t.Fatal("blocked session's backend was not entered")
	}

	// Session A is inside AddMessage. Session B must still be dispatched promptly.
	otherDone := make(chan error, 1)
	go func() {
		otherDone <- addMessage(DkgProtocol, otherSession, "peer-b", dkgMessage("peer-b"))
	}()
	select {
	case err := <-otherDone:
		require.NoError(t, err)
		require.Len(t, other.calls, 1)
	case <-time.After(time.Second):
		t.Fatal("another session's message was blocked behind the busy session")
	}

	release()
	select {
	case err := <-blockedDone:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("blocked session did not finish")
	}
}

// probeBackend records how many AddMessage calls are inside the backend at the same time. Each
// call blocks on release, so with per-session serialisation only one call can be inside at a time.
type probeBackend struct {
	entered chan struct{}
	release chan struct{}

	mu        sync.Mutex
	active    int
	maxActive int
}

func (b *probeBackend) AddMessage(string, alicetypes.Message) error {
	b.mu.Lock()
	b.active++
	if b.active > b.maxActive {
		b.maxActive = b.active
	}
	b.mu.Unlock()

	b.entered <- struct{}{}
	<-b.release

	b.mu.Lock()
	b.active--
	b.mu.Unlock()
	return nil
}

// TestAddMessageSerialisesSameSession asserts that concurrent addMessage calls for one session are
// strictly serialised: while one call is inside the backend the others must wait. Without the
// per-session lock several calls reach the core at once and mutate its per-session state from
// multiple goroutines.
func TestAddMessageSerialisesSameSession(t *testing.T) {
	const (
		sessionID  = "cggmp-session-serialised"
		concurrent = 8
	)
	probe := &probeBackend{
		entered: make(chan struct{}, concurrent),
		release: make(chan struct{}),
	}
	require.NoError(t, registerSession(DkgProtocol, sessionID, probe, testParticipants()))
	defer removeSession(DkgProtocol, sessionID)

	var wg sync.WaitGroup
	for i := 0; i < concurrent; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = addMessage(DkgProtocol, sessionID, "peer-x", dkgMessage("peer-x"))
		}()
	}

	select {
	case <-probe.entered:
	case <-time.After(time.Second):
		t.Fatal("no AddMessage call reached the backend")
	}

	// While the first call is blocked, a second entry means the per-session lock is missing.
	select {
	case <-probe.entered:
		close(probe.release)
		wg.Wait()
		t.Fatal("more than one AddMessage call entered the same session concurrently")
	case <-time.After(250 * time.Millisecond):
	}

	probe.mu.Lock()
	maxActive := probe.maxActive
	probe.mu.Unlock()
	if maxActive != 1 {
		close(probe.release)
		wg.Wait()
		t.Fatalf("max concurrent AddMessage calls = %d, want 1", maxActive)
	}

	close(probe.release)
	wg.Wait()
}

// stubPeerManager is a minimal alice types.PeerManager. The retry tests below drive the session
// registry in-process, so nothing is ever sent over a transport (the echo layer's relay calls
// land here as no-ops).
type stubPeerManager struct {
	self  string
	peers []string
}

func (p *stubPeerManager) NumPeers() uint32             { return uint32(len(p.peers)) }
func (p *stubPeerManager) PeerIDs() []string            { return p.peers }
func (p *stubPeerManager) SelfID() string               { return p.self }
func (p *stubPeerManager) MustSend(string, interface{}) {}

// newSessionDKG builds a real alice cggmp DKG core, so the retry tests hit alice's own echo layer
// (the source of ErrDifferentHash) instead of a re-implementation of it. The core is never started:
// only its AddMessage path is exercised.
func newSessionDKG(t *testing.T) *alicedkg.DKG {
	t.Helper()
	pm := &stubPeerManager{self: "peer-self", peers: []string{"peer-a", "peer-b"}}
	core, err := alicedkg.NewDKG(elliptic.Secp256k1(), pm, []byte("retry-session"), 2, 0, stubListener{})
	require.NoError(t, err)
	return core
}

// sessionPeerMsg returns a Type_Peer message from id. Its body carries the sender's Birkhoff
// parameter, whose x is drawn randomly by alice on every DKG round (newPeerHandler) — so two
// rounds of the same participant produce two *different* bodies under the same (type, sender) key,
// which is exactly what makes a cross-round batch collide in the echo layer.
func sessionPeerMsg(id string, x byte) *alicedkg.Message {
	return &alicedkg.Message{
		Type: alicedkg.Type_Peer,
		Id:   id,
		Body: &alicedkg.Message_Peer{Peer: &alicedkg.BodyPeer{
			Bk: &birkhoffinterpolation.BkParameterMessage{X: []byte{x}},
		}},
	}
}

// requireNoSessionState asserts nothing is kept for sessionID: neither a registered session nor a
// pending buffer. Both would outlive the round they belong to, and the next round (which must reuse
// the same session name, see TestRegisterSessionRecoversAfterFailedRound) would inherit them.
func requireNoSessionState(t *testing.T, sessionID string) {
	t.Helper()
	id := tss.ComposeProtocol(DkgProtocol, sessionID)
	sessionsMu.RLock()
	defer sessionsMu.RUnlock()
	_, registered := sessions[id]
	_, buffered := pendingMessages[id]
	require.False(t, registered, "session %q must not stay registered", sessionID)
	require.False(t, buffered, "session %q must not keep a pending buffer", sessionID)
}

// TestRegisterSessionRecoversAfterFailedRound is the regression test for the DKG retry path: a node
// whose DKG round failed must be able to run the DKG again under the same session name.
//
// The session name is a constant shared by every participant (alice derives the DKG zero-knowledge
// challenges from the sid, so a per-node unique name would split the group into different rounds),
// so a retry necessarily re-registers the *same* id. Reproduced here is what the 2026-09-19 E2E log
// showed: round 1 is registered and then torn down (its listener gave up on the deadline), and the
// next round's flush throws ErrDifferentHash — the late Type_Peer of the dead round and the one the
// peer broadcast when it restarted sit in the same buffer, and alice keeps a single body per
// (message type, sender). Before the fix that flush error left the half-registered session behind,
// so every later attempt died on "session already registered" and the node never came back.
func TestRegisterSessionRecoversAfterFailedRound(t *testing.T) {
	const sessionID = "cggmp-session-retry-after-failed-round"

	// Round 1, registered and torn down the way ProcessDKG does it (registerSession, then
	// removeSession on return).
	require.NoError(t, registerSession(DkgProtocol, sessionID, newSessionDKG(t), testParticipants()))
	removeSession(DkgProtocol, sessionID)
	requireNoSessionState(t, sessionID)

	// While no session is registered, two Type_Peer messages of the same participant arrive: the
	// late one from the round that just died, and the one it sent when it restarted.
	require.NoError(t, addMessage(DkgProtocol, sessionID, "peer-b", sessionPeerMsg("peer-b", 1)))
	require.NoError(t, addMessage(DkgProtocol, sessionID, "peer-b", sessionPeerMsg("peer-b", 2)))

	// Round 2 fails on that batch: alice rejects the second, different body for (Type_Peer, peer-b)
	// instead of letting the round run to its own timeout. Failing fast is deliberate — what matters
	// is that it is recoverable.
	err := registerSession(DkgProtocol, sessionID, newSessionDKG(t), testParticipants())
	require.ErrorIs(t, err, alicemsg.ErrDifferentHash)
	// The failed registration left nothing behind: no session, and the poisoned batch is gone too.
	requireNoSessionState(t, sessionID)

	// The very next attempt under the same name registers fine — this is the behaviour the node
	// needs to come back without a restart.
	require.NoError(t, registerSession(DkgProtocol, sessionID, newSessionDKG(t), testParticipants()))
	defer removeSession(DkgProtocol, sessionID)

	// Live messages still reach the registered core ...
	require.NoError(t, addMessage(DkgProtocol, sessionID, "peer-b", sessionPeerMsg("peer-b", 3)))

	// ... and a second registration of a *live* session is still refused: that rejection is what
	// keeps two concurrent rounds of the same name from trampling each other.
	require.ErrorContains(t, registerSession(DkgProtocol, sessionID, newSessionDKG(t), testParticipants()),
		"session already registered")

	// Teardown drops the session state again, so the next round starts from a clean slate.
	removeSession(DkgProtocol, sessionID)
	requireNoSessionState(t, sessionID)
}

// TestHandleDkgMsgUsesTransportPeerID asserts the wire handler forwards the peer id the transport
// authenticated (MessageWrapper.PeerID) and not the id carried inside the message body.
func TestHandleDkgMsgUsesTransportPeerID(t *testing.T) {
	const sessionID = "cggmp-session-handler-peer-id"
	backend := &captureBackend{}
	require.NoError(t, registerSession(DkgProtocol, sessionID, backend, testParticipants()))
	defer removeSession(DkgProtocol, sessionID)

	handleDkgMsg(&tss.MessageWrapper{
		Protocol:  DkgProtocol,
		SessionID: sessionID,
		PeerID:    "peer-transport",
		Msg:       chaintypes.Encode(dkgMessage("peer-claimed")),
	})

	require.Len(t, backend.calls, 1)
	require.Equal(t, "peer-transport", backend.calls[0].senderID)
}

// resetPendingSessions starts a test from a clean pending buffer. The registry is process-global;
// the tests in this file do not run in parallel, so resetting it here keeps the eviction tests
// independent of whatever earlier tests buffered.
func resetPendingSessions(t *testing.T) {
	t.Helper()
	sessionsMu.Lock()
	pendingMessages = make(map[string][]pendingMessage, maxPendingSessions)
	sessionsMu.Unlock()
}

func pendingSessionBuffered(sessionID string) bool {
	sessionsMu.RLock()
	defer sessionsMu.RUnlock()
	_, ok := pendingMessages[tss.ComposeProtocol(DkgProtocol, sessionID)]
	return ok
}

// TestAddMessageEvictsExpiredPendingSession covers the TTL bound: a buffer left behind by a round
// that is over must not sit in the map for ever. A new session registers while the map is still
// below the cap, so only the TTL can have cleared the stale entry.
func TestAddMessageEvictsExpiredPendingSession(t *testing.T) {
	resetPendingSessions(t)
	const (
		stale = "cggmp-session-expired-pending"
		fresh = "cggmp-session-new-pending"
	)
	require.NoError(t, addMessage(DkgProtocol, stale, "peer-a", dkgMessage("peer-a")))
	defer removeSession(DkgProtocol, stale)
	defer removeSession(DkgProtocol, fresh)

	staleID := tss.ComposeProtocol(DkgProtocol, stale)
	sessionsMu.Lock()
	aged := len(pendingMessages[staleID]) == 1
	if aged {
		pendingMessages[staleID][0].at = time.Now().Add(-pendingSessionTTL - time.Minute)
	}
	sessionsMu.Unlock()
	require.True(t, aged, "the stale buffer must be present before aging it")

	require.NoError(t, addMessage(DkgProtocol, fresh, "peer-a", dkgMessage("peer-a")))
	require.False(t, pendingSessionBuffered(stale), "an expired pending buffer must be evicted")
	require.True(t, pendingSessionBuffered(fresh))

	// The new session still registers and consumes its buffered message.
	backend := &captureBackend{}
	require.NoError(t, registerSession(DkgProtocol, fresh, backend, testParticipants()))
	require.Len(t, backend.calls, 1)
}

// TestAddMessageEvictsOldestPendingSessionAtCap fills the buffer past maxPendingSessions. Every
// insertion must succeed: once the map is full, the oldest buffer that no local Process* owns is
// dropped instead of refusing the new session (which would permanently break signing after enough
// leftover buffers accumulate).
func TestAddMessageEvictsOldestPendingSessionAtCap(t *testing.T) {
	resetPendingSessions(t)
	names := make([]string, 0, maxPendingSessions+1)
	for i := 0; i <= maxPendingSessions; i++ {
		name := fmt.Sprintf("cggmp-session-cap-%d", i)
		names = append(names, name)
		defer removeSession(DkgProtocol, name)
	}
	for _, name := range names[:maxPendingSessions] {
		require.NoError(t, addMessage(DkgProtocol, name, "peer-a", dkgMessage("peer-a")))
	}

	// Give the buffers a strict age order, still inside the TTL so only the cap rule can evict.
	base := time.Now().Add(-pendingSessionTTL + time.Minute)
	sessionsMu.Lock()
	filled := len(pendingMessages)
	if filled == maxPendingSessions {
		for i, name := range names[:maxPendingSessions] {
			if msgs := pendingMessages[tss.ComposeProtocol(DkgProtocol, name)]; len(msgs) > 0 {
				msgs[0].at = base.Add(time.Duration(i) * time.Second)
			}
		}
	}
	sessionsMu.Unlock()
	require.Equal(t, maxPendingSessions, filled)

	newest := names[maxPendingSessions]
	require.NoError(t, addMessage(DkgProtocol, newest, "peer-a", dkgMessage("peer-a")),
		"a new session must still buffer once the map is full")
	require.False(t, pendingSessionBuffered(names[0]), "the oldest pending buffer must be evicted")
	require.True(t, pendingSessionBuffered(names[1]), "a newer pending buffer must survive")
	require.True(t, pendingSessionBuffered(newest))
	sessionsMu.RLock()
	buffered := len(pendingMessages)
	sessionsMu.RUnlock()
	require.Equal(t, maxPendingSessions, buffered)

	backend := &captureBackend{}
	require.NoError(t, registerSession(DkgProtocol, newest, backend, testParticipants()))
	require.Len(t, backend.calls, 1, "the new session's buffered message must still be flushed")
}

// TestAddMessageDoesNotEvictRunningSession asserts the eviction guard: the pending buffer of a
// session whose Process* is in flight is active and must never be dropped, even when it is the
// oldest (indeed expired) buffer and the map is full.
func TestAddMessageDoesNotEvictRunningSession(t *testing.T) {
	resetPendingSessions(t)
	const running = "cggmp-session-running-pending"
	require.NoError(t, beginSessionRun(SignProtocol, running))
	defer endSessionRun(SignProtocol, running)
	require.NoError(t, addMessage(SignProtocol, running, "peer-a", dkgMessage("peer-a")))

	runningID := tss.ComposeProtocol(SignProtocol, running)
	sessionsMu.Lock()
	aged := len(pendingMessages[runningID]) == 1
	if aged {
		pendingMessages[runningID][0].at = time.Now().Add(-2 * pendingSessionTTL)
	}
	sessionsMu.Unlock()
	require.True(t, aged, "the running session's buffer must be present before aging it")

	others := make([]string, 0, maxPendingSessions)
	for i := 0; i < maxPendingSessions; i++ {
		name := fmt.Sprintf("cggmp-session-running-other-%d", i)
		others = append(others, name)
		defer removeSession(DkgProtocol, name)
		require.NoError(t, addMessage(DkgProtocol, name, "peer-a", dkgMessage("peer-a")))
	}

	sessionsMu.RLock()
	_, stillBuffered := pendingMessages[runningID]
	survivors := 0
	for _, name := range others {
		if _, ok := pendingMessages[tss.ComposeProtocol(DkgProtocol, name)]; ok {
			survivors++
		}
	}
	pending := len(pendingMessages)
	sessionsMu.RUnlock()
	require.True(t, stillBuffered, "a running session's pending buffer must not be evicted")
	require.Less(t, survivors, len(others), "filling past the cap must have evicted a non-running buffer")
	require.Equal(t, maxPendingSessions, pending)

	// Its registration still flushes the buffered message into the core.
	backend := &captureBackend{}
	require.NoError(t, registerSession(SignProtocol, running, backend, testParticipants()))
	require.Len(t, backend.calls, 1)
}
