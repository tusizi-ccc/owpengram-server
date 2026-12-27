//go:build aichat

package rpc

import (
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap/zaptest"
	"testing"
)

func TestAIChatSurface(t *testing.T) {
	r := New(Config{}, Deps{}, zaptest.NewLogger(t), clock.System)
	for m, want := range map[tlprofile.SemanticID]bool{
		tlprofile.SemanticMethodAuthSendCode:                 true,
		tlprofile.SemanticMethodMessagesGetHistory:           true,
		tlprofile.SemanticMethodMessagesSendMessage:          true,
		tlprofile.SemanticMethodMessagesSendMedia:            true,
		tlprofile.SemanticMethodUploadGetFile:                true,
		tlprofile.SemanticMethodUpdatesGetState:              true,
		tlprofile.SemanticMethodMessagesGetBotCallbackAnswer: true,
		tlprofile.SemanticMethodPhoneRequestCall:             false,
		tlprofile.SemanticMethodStoriesSendStory:             false,
		tlprofile.SemanticMethodPaymentsSendPaymentForm:      false,
		tlprofile.SemanticMethodChannelsCreateChannel:        false,
	} {
		if r.dispatcher.Has(m) != want {
			t.Errorf("%v: want registered=%v", m, want)
		}
	}
}
