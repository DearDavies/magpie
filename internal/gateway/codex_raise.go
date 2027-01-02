package gateway

import (
	"bytes"
	"net/http"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// The ChatGPT backend serves its newest models to a Codex new enough for
// them alone (minimal_client_version: gpt-6.2-sol 0.166.0, gpt-6.3-astra
// 0.177.0) and refuses an older one the turn as it does a model the plan
// lacks. magpie asks for the models at the newest Codex it knows
// (provider.CodexClientVersion) and names that list for the Codex app, so
// an app that is behind offers models its own version is turned away
// from. One of magpie's accounts says the newest version with its turns
// (codexSign); a turn passed on with Codex's own sign-in went as the app
// wrote it (aXiR3624 on Discord, #10147: Codex 0.165 on gpt-6.3-astra and
// gpt-6.2-sol).

// codexTooOld is what the backend says to a model it won't serve this
// Codex, or this plan.
var codexTooOld = []byte("model is not supported when using Codex with a ChatGPT account")

// codexRaiseMost is how long a model that stayed refused at the newer
// version is not asked for again at it: the plan lacks it, as far as the
// backend says.
const codexRaiseMost = time.Hour

// codexRaiseKey is a model refused to the Codex of one version, asked
// again as another.
type codexRaiseKey struct{ account, model, was, as string }

var (
	codexRaiseMu sync.Mutex
	// codexRaised has true for a model served at the newer version, which
	// its next turns say from the start, and false for one refused at
	// that too, until the time beside it
	codexRaised = map[codexRaiseKey]codexRaiseSaid{}
)

type codexRaiseSaid struct {
	served bool
	until  time.Time
}

// codexRaise is one relayed turn's: whether it says the newer version.
type codexRaise struct {
	h      http.Header // as Codex sent them
	model  string
	key    codexRaiseKey
	behind bool
	on     bool
}

// codexRaiseFor is the turn's with Codex's headers h on model, on from
// the start when the model was served so before. Which Codex is the newest
// is looked up only once a model was refused, not on every turn.
func codexRaiseFor(h http.Header, model string) *codexRaise {
	c := &codexRaise{h: h, model: model}
	codexRaiseMu.Lock()
	some := len(codexRaised) > 0
	codexRaiseMu.Unlock()
	if some && c.look() {
		codexRaiseMu.Lock()
		c.on = codexRaised[c.key].served
		codexRaiseMu.Unlock()
	}
	return c
}

// look fills in the key; false when the turn's Codex is none of OpenAI's
// own or not behind.
func (c *codexRaise) look() bool {
	if !c.behind && c.model != "" {
		var was, as string
		if was, as, c.behind = provider.CodexBehind(c.h); c.behind {
			c.key = codexRaiseKey{c.h.Get("Chatgpt-Account-Id"), c.model, was, as}
		}
	}
	return c.behind
}

// write has h say the newer version, when the turn goes so.
func (c *codexRaise) write(h http.Header) {
	if c != nil && c.on {
		provider.CodexSayVersion(h, c.key.as)
	}
}

// again says the turn, answered status with msg, is to be asked once more
// at the newer version, and keeps what the answer tells of the model.
func (c *codexRaise) again(status int, msg []byte) bool {
	if c == nil || status != http.StatusBadRequest || !bytes.Contains(msg, codexTooOld) || !c.look() {
		return false
	}
	codexRaiseMu.Lock()
	defer codexRaiseMu.Unlock()
	if c.on {
		// not its version, then
		c.keep(codexRaiseSaid{until: time.Now().Add(codexRaiseMost)})
		return false
	}
	if said, ok := codexRaised[c.key]; ok && time.Now().Before(said.until) {
		return false
	}
	c.on = true
	return true
}

// served notes that the turn was answered.
func (c *codexRaise) served(status int) {
	if c == nil || !c.on || status != http.StatusOK {
		return
	}
	codexRaiseMu.Lock()
	defer codexRaiseMu.Unlock()
	c.keep(codexRaiseSaid{served: true})
}

// keep holds said for the turn's model, under codexRaiseMu.
func (c *codexRaise) keep(said codexRaiseSaid) {
	if len(codexRaised) >= 256 {
		clear(codexRaised)
	}
	codexRaised[c.key] = said
}
