package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	confirmTTL    = 5 * time.Minute
	codeLife      = 10 * time.Minute
	codeTries     = 5
	codesPerHour  = 3
	maxChallenges = 1000 // anyone on the internet can ask for one
)

var errConfirm = errors.New("Confirm that it is you first.")

// gate decides whether somebody is the owner: by password, by passkey, or by a code sent to the
// owner's own WhatsApp. The app window and the public site share it.
type gate struct {
	set     *settings
	send    func(ctx context.Context, text string) error // to the owner's own chat
	account func() string                                // the linked WhatsApp number, "" when not linked

	mu         sync.Mutex
	confirmed  time.Time // when the owner last proved who they are, for the window
	link       string    // a request of the window to confirm with a passkey on the public site
	linkTime   time.Time
	code       string
	codeTime   time.Time
	codeMisses int
	codesSent  []time.Time
	challenges map[string]webauthn.SessionData
}

func (g *gate) isConfirmed() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return time.Since(g.confirmed) < confirmTTL
}

func (g *gate) setConfirmed(at time.Time) {
	g.mu.Lock()
	g.confirmed = at
	g.mu.Unlock()
}

// rememberOwner records which WhatsApp number may receive codes. Somebody at the window could link
// their own phone, so a different number only counts after the password or a passkey was used.
func (g *gate) rememberOwner(replace bool) error {
	now, known := g.account(), g.set.get().Owner
	if now == "" || now == known || (known != "" && !replace) {
		return nil
	}
	return g.set.update(func(c *config) { c.Owner = now })
}

func (g *gate) confirmPassword(password string) error {
	if !g.set.passwordOK(password) {
		return errors.New("Wrong password.")
	}
	g.setConfirmed(time.Now())
	return g.rememberOwner(true)
}

func (g *gate) canSendCode() bool {
	now := g.account()
	return now != "" && now == g.set.get().Owner
}

func (g *gate) sendCode(ctx context.Context) error {
	if !g.canSendCode() {
		return errors.New("A code can only go to the WhatsApp number ChatConnector was set up with, and that number is not linked now.")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%08d", n)
	g.mu.Lock()
	g.codesSent = slices.DeleteFunc(g.codesSent, func(t time.Time) bool { return time.Since(t) > time.Hour })
	if len(g.codesSent) >= codesPerHour {
		g.mu.Unlock()
		return errors.New("Too many codes. Try again in an hour.")
	}
	g.codesSent = append(g.codesSent, time.Now())
	g.code, g.codeTime, g.codeMisses = code, time.Now(), 0
	g.mu.Unlock()
	return g.send(ctx, tr("ChatConnector code: "+code+"\nIt confirms a change of your ChatConnector password or security settings and lasts 10 minutes. If you did not ask for it, somebody is using your ChatConnector app. Never share it."))
}

func (g *gate) confirmCode(given string) error {
	given = strings.Join(strings.Fields(given), "")
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.code == "" || time.Since(g.codeTime) > codeLife || g.codeMisses >= codeTries {
		return errors.New("This code is no longer valid. Send a new one.")
	}
	if subtle.ConstantTimeCompare([]byte(given), []byte(g.code)) != 1 {
		g.codeMisses++
		return errors.New("Wrong code.")
	}
	g.code, g.confirmed = "", time.Now()
	return nil
}

// newLink starts a confirmation on the public site, because a passkey only works there.
func (g *gate) newLink() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.link, g.linkTime = rand.Text(), time.Now()
	return g.link
}

// useLink reports whether the window is waiting for this link, and ends that when done.
func (g *gate) useLink(link string, done bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.link == "" || subtle.ConstantTimeCompare([]byte(link), []byte(g.link)) != 1 || time.Since(g.linkTime) > confirmTTL {
		return false
	}
	if done {
		g.link, g.confirmed = "", time.Now()
	}
	return true
}

/* Passkeys */

type passkey struct {
	Name       string              `json:"name"`
	Added      time.Time           `json:"added"`
	Site       string              `json:"site"` // a passkey only works on the address it was made for
	Credential webauthn.Credential `json:"credential"`
}

// owner is the only user there is.
type owner struct {
	id   []byte
	keys []webauthn.Credential
}

func (o owner) WebAuthnID() []byte                         { return o.id }
func (o owner) WebAuthnName() string                       { return "ChatConnector owner" }
func (o owner) WebAuthnDisplayName() string                { return "ChatConnector owner" }
func (o owner) WebAuthnCredentials() []webauthn.Credential { return o.keys }

func (g *gate) owner(site string) owner {
	c := g.set.get()
	o := owner{id: c.PasskeyUser}
	for _, k := range c.Passkeys {
		if k.Site == site {
			o.keys = append(o.keys, k.Credential)
		}
	}
	return o
}

func (g *gate) keepChallenge(s *webauthn.SessionData) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for challenge, old := range g.challenges {
		if time.Now().After(old.Expires) {
			delete(g.challenges, challenge)
		}
	}
	if len(g.challenges) >= maxChallenges {
		return errors.New("Too many sign-ins at once. Try again in a few minutes or use the password.")
	}
	if g.challenges == nil {
		g.challenges = map[string]webauthn.SessionData{}
	}
	s.Expires = time.Now().Add(confirmTTL)
	g.challenges[s.Challenge] = *s
	return nil
}

// takeChallenge works once per challenge, so a recorded answer cannot be used again.
func (g *gate) takeChallenge(challenge string) (webauthn.SessionData, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.challenges[challenge]
	delete(g.challenges, challenge)
	if !ok || time.Now().After(s.Expires) {
		return s, errors.New("The passkey request expired. Try again.")
	}
	return s, nil
}

func (g *gate) beginLogin(site *webauthn.WebAuthn) (*protocol.CredentialAssertion, error) {
	options, session, err := site.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, err
	}
	return options, g.keepChallenge(session)
}

func (g *gate) passkeyOK(site *webauthn.WebAuthn, answer string) error {
	parsed, err := protocol.ParseCredentialRequestResponseBody(strings.NewReader(answer))
	if err != nil {
		return errors.New("The passkey answer is not valid.")
	}
	session, err := g.takeChallenge(parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return err
	}
	find := func(_, user []byte) (webauthn.User, error) {
		o := g.owner(site.Config.RPID)
		if len(o.id) == 0 || subtle.ConstantTimeCompare(user, o.id) != 1 {
			return nil, errors.New("unknown user")
		}
		return o, nil
	}
	used, err := site.ValidateDiscoverableLogin(find, session, parsed)
	if err != nil || used.Authenticator.CloneWarning {
		return errors.New("This passkey was not accepted. Use the password instead.")
	}
	return g.set.update(func(c *config) {
		for i := range c.Passkeys {
			if string(c.Passkeys[i].Credential.ID) == string(used.ID) {
				c.Passkeys[i].Credential = *used
			}
		}
	})
}

func (g *gate) beginPasskey(site *webauthn.WebAuthn) (*protocol.CredentialCreation, error) {
	if len(g.set.get().PasskeyUser) == 0 {
		if err := g.set.update(func(c *config) { c.PasskeyUser = []byte(rand.Text()) }); err != nil {
			return nil, err
		}
	}
	o := g.owner(site.Config.RPID)
	options, session, err := site.BeginRegistration(o,
		webauthn.WithExclusions(webauthn.Credentials(o.keys).CredentialDescriptors()),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired,
		}))
	if err != nil {
		return nil, err
	}
	return options, g.keepChallenge(session)
}

// finishPasskey needs no password: only a right password got the challenge it answers.
func (g *gate) finishPasskey(site *webauthn.WebAuthn, name, answer string) error {
	parsed, err := protocol.ParseCredentialCreationResponseBody(strings.NewReader(answer))
	if err != nil {
		return errors.New("The passkey answer is not valid.")
	}
	session, err := g.takeChallenge(parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return err
	}
	if len(session.UserID) == 0 {
		return errors.New("The passkey request was for a login.")
	}
	made, err := site.CreateCredential(g.owner(site.Config.RPID), session, parsed)
	if err != nil {
		return errors.New("This passkey was not accepted.")
	}
	return g.set.update(func(c *config) {
		c.Passkeys = append(c.Passkeys, passkey{Name: name, Added: time.Now(), Site: site.Config.RPID, Credential: *made})
	})
}
