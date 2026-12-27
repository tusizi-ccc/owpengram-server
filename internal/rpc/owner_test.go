//go:build owneronly

package rpc

import (
	"context"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tgerr"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap/zaptest"
	appaccount "telesrv/internal/app/account"
	"telesrv/internal/domain"
	"telesrv/internal/store/memory"
	"testing"
)

func TestOwnerIDParsing(t *testing.T) {
	for _, raw := range []string{"", "0", "-1", "bad", "9223372036854775808"} {
		if parseOwnerID(raw) != 0 {
			t.Fatalf("accepted %q", raw)
		}
	}
	if parseOwnerID(" 123 ") != 123 {
		t.Fatal("valid ID rejected")
	}
}
func TestOwnerPolicy(t *testing.T) {
	r := New(Config{}, Deps{}, zaptest.NewLogger(t), clock.System)
	ctx := context.Background()
	for _, m := range []string{"auth.signUp", "auth.signIn", "auth.resendCode", "auth.recoverPassword", "auth.exportLoginToken", "account.deleteAccount", "account.resetPassword", "account.sendVerifyEmailCode", "account.changePhone"} {
		if r.checkFrozenRPC(ctx, m) == nil {
			t.Errorf("not blocked: %s", m)
		}
	}
	for _, m := range []string{"auth.importBotAuthorization", "auth.sendCode", "account.getPassword", "auth.checkPassword", "messages.sendMessage"} {
		if err := r.checkFrozenRPC(ctx, m); err != nil {
			t.Error(m, err)
		}
	}
	b := encodeExactLayerRPC(t, tlprofile.Profile237, &tg.AuthSignUpRequest{PhoneNumber: "123456789", PhoneCodeHash: "invalid", FirstName: "test"})
	a, err := r.AdmitLayer(tlprofile.Profile237, &b, tlprofile.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = r.DispatchAdmitted(ctx, [8]byte{1}, 10, 0, 0, a)
	if !tgerr.Is(err, "METHOD_INVALID") {
		t.Errorf("registration %v", err)
	}
}
func TestOwnerPasswordGate(t *testing.T) {
	ctx := WithAuthKeyID(context.Background(), [8]byte{7})
	p := memory.NewPasswordStore()
	r := New(Config{}, Deps{Account: appaccount.NewService(p), Auth: &captureAuthService{}}, zaptest.NewLogger(t), clock.System)
	email, _ := domain.EncodeEmailPhone("private@example.org")
	req := &tg.AuthSendCodeRequest{PhoneNumber: email}
	if _, err := r.onAuthSendCode(ctx, req); !tgerr.Is(err, "PHONE_NUMBER_INVALID") {
		t.Fatalf("unconfigured: %v", err)
	}
	if err := p.Save(ctx, ownerID, domain.PasswordSettings{HasPassword: true, Hint: "private@example.org", SRPID: 99, SRPVerifier: []byte{1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.onAuthSendCode(ctx, &tg.AuthSendCodeRequest{PhoneNumber: "123456789"}); !tgerr.Is(err, "PHONE_NUMBER_INVALID") {
		t.Fatal(err)
	}
	if _, err := r.onAuthSendCode(ctx, req); !tgerr.Is(err, "SESSION_PASSWORD_NEEDED") {
		t.Fatal(err)
	}
	if _, err := r.onAccountGetPassword(WithAuthKeyID(context.Background(), [8]byte{8})); err == nil {
		t.Fatal("cross key")
	}
	challenge, err := r.onAccountGetPassword(ctx)
	if err != nil || !challenge.HasPassword || challenge.Hint != "" {
		t.Fatal("no private challenge", err)
	}
	if _, err := r.onAuthCheckPassword(ctx, &tg.InputCheckPasswordEmpty{}); err == nil {
		t.Fatal("empty proof")
	}
	if _, err := r.onAuthCheckPassword(ctx, &tg.InputCheckPasswordSRP{SRPID: 99}); err == nil {
		t.Fatal("invalid proof")
	}
}
