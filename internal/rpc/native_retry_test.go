//go:build aichat

package rpc

import (
	"context"
	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tgerr"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap/zaptest"
	"testing"
)

func TestAIChatNativeRetry(t *testing.T) {
	r := New(Config{}, Deps{}, zaptest.NewLogger(t), clock.System)
	self := &tg.InputPeerSelf{}
	for _, req := range []bin.Object{
		&tg.StoriesGetAllStoriesRequest{}, &tg.StoriesGetAllReadPeerStoriesRequest{}, &tg.StoriesGetPeerMaxIDsRequest{}, &tg.SMSJobsGetStatusRequest{}, &tg.StoriesGetPinnedStoriesRequest{Peer: self}, &tg.StoriesGetAlbumsRequest{Peer: self}, &tg.PaymentsGetSavedStarGiftsRequest{Peer: self}, &tg.PaymentsGetStarGiftCollectionsRequest{Peer: self}, &tg.ChannelsGetChannelRecommendationsRequest{},
	} {
		b := encodeExactLayerRPC(t, tlprofile.Profile237, req)
		a, err := r.AdmitLayer(tlprofile.Profile237, &b, tlprofile.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		_, m, err := r.DispatchAdmitted(context.Background(), [8]byte{1}, 10, 0, 0, a)
		if !tgerr.IsCode(err, 400) || !tgerr.Is(err, "METHOD_INVALID") {
			t.Errorf("%s: expected permanent rejection; got %v", m, err)
		}
	}
}
