package rpc

import (
	"context"
	"errors"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tgerr"
	"os"
	"strconv"
	"strings"
	"sync"
	"telesrv/internal/domain"
	"time"
)

// Never infer the owner from signup order. Read once, before accepting traffic.
var ownerID = parseOwnerID(os.Getenv("OG_OWNER_ID"))

func parseOwnerID(raw string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}
func ValidateOwnerConfig() error {
	if ownerOnly && ownerID <= 0 {
		return errors.New("owneronly requires a positive OG_OWNER_ID in the process environment")
	}
	return nil
}

// Both legacy and exact-layer dispatchers pass through the frozen-account gate.
func (r *Router) ownerPolicy(ctx context.Context, m string) error {
	if id, ok := UserIDFrom(ctx); ok && id != ownerID {
		if r.deps.Users == nil {
			return authKeyUnregisteredErr()
		}
		u, err := r.deps.Users.Self(ctx, id)
		if err != nil || u.ID != id || !u.Bot || u.Deleted {
			return authKeyUnregisteredErr()
		}
	}
	if strings.HasPrefix(m, "auth.") {
		switch m {
		case "auth.sendCode", "auth.checkPassword", "auth.importBotAuthorization", "auth.logOut", "auth.resetAuthorizations", "auth.bindTempAuthKey", "auth.dropTempAuthKeys", "auth.exportAuthorization", "auth.importAuthorization":
			return nil
		default:
			return tgerr.New(400, "METHOD_INVALID")
		}
	}
	switch m {
	case "account.deleteAccount", "account.resetPassword", "account.declinePasswordReset", "account.sendChangePhoneCode", "account.changePhone", "account.sendVerifyPhoneCode", "account.verifyPhone", "account.sendConfirmPhoneCode", "account.confirmPhone", "account.sendVerifyEmailCode", "account.verifyEmail", "account.confirmPasswordEmail", "account.resendPasswordEmail", "account.cancelPasswordEmail", "account.initPasskeyRegistration", "account.registerPasskey":
		return tgerr.New(400, "METHOD_INVALID")
	}
	return nil
}

// A single, short-lived, key-bound challenge; no pending user/session is saved.
// The account service verifies the existing SRP proof before any authorization.
type ownerChallenge struct {
	mu                      sync.Mutex
	key                     [8]byte
	expires, window         time.Time
	attempts, reads, checks int
	issued                  bool
}

func (c *ownerChallenge) valid(ctx context.Context) bool {
	k, ok := AuthKeyIDFrom(ctx)
	return ok && k != ([8]byte{}) && k == c.key && time.Now().Before(c.expires)
}

type ownerPasswordReader interface {
	GetPasswordWithoutRefresh(context.Context, int64) (domain.PasswordSettings, error)
}

func (r *Router) beginOwnerLogin(ctx context.Context, req *tg.AuthSendCodeRequest) error {
	k, ok := AuthKeyIDFrom(ctx)
	_, authorized := UserIDFrom(ctx)
	if !ok || authorized || k == ([8]byte{}) || req == nil || r.deps.Auth == nil {
		return phoneNumberInvalidErr()
	}
	alias, ok := domain.DecodeEmailPhone(req.PhoneNumber)
	if !ok {
		return phoneNumberInvalidErr()
	}
	reader, ok := r.deps.Account.(ownerPasswordReader)
	if !ok {
		return phoneNumberInvalidErr()
	}
	c := &r.ownerLogin
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if now.Sub(c.window) >= time.Minute {
		c.window = now
		c.attempts = 0
		c.reads = 0
		c.checks = 0
	}
	c.attempts++
	if c.attempts > 12 {
		return floodWaitErr(60)
	}
	settings, err := reader.GetPasswordWithoutRefresh(ctx, ownerID)
	if err != nil || !settings.HasPassword || settings.Hint == "" || settings.Hint != domain.NormalizeEmailForPhone(alias) {
		return phoneNumberInvalidErr()
	}
	c.key = k
	c.issued = false
	c.expires = now.Add(3 * time.Minute)
	r.rememberClientAPIID(ctx, req.APIID)
	return tgerr.New(401, "SESSION_PASSWORD_NEEDED")
}
func (r *Router) getOwnerChallenge(ctx context.Context) (*tg.AccountPassword, error) {
	c := &r.ownerLogin
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.valid(ctx) {
		return nil, passwordHashInvalidErr()
	}
	c.reads++
	if c.reads > 12 {
		return nil, floodWaitErr(60)
	}
	settings, err := r.deps.Account.GetPassword(ctx, ownerID)
	if err != nil || !settings.HasPassword {
		return nil, passwordHashInvalidErr()
	}
	// The hint field stores an identifier, not a recovery mailbox or password hint.
	settings.Hint = ""
	c.issued = true
	return tgPassword(settings), nil
}
func (r *Router) verifyOwnerLogin(ctx context.Context, p tg.InputCheckPasswordSRPClass) (tg.AuthAuthorizationClass, error) {
	c := &r.ownerLogin
	c.mu.Lock()
	defer c.mu.Unlock()
	check := domainPasswordCheck(p)
	if !c.valid(ctx) || !c.issued || check.Empty || len(check.A) != 256 || len(check.M1) != 32 {
		return nil, passwordHashInvalidErr()
	}
	c.checks++
	if c.checks > 6 {
		c.key = [8]byte{}
		return nil, floodWaitErr(60)
	}
	if err := r.deps.Account.CheckPassword(ctx, ownerID, check); err != nil {
		return nil, passwordErr(err)
	}
	c.key = [8]byte{}
	c.issued = false
	u, err := r.deps.Auth.BindVerifiedLogin(ctx, r.authzFromCtx(ctx), ownerID)
	if err != nil || u.ID != ownerID {
		return nil, passwordHashInvalidErr()
	}
	return r.finishAuthSignIn(ctx, u, false, nil)
}
