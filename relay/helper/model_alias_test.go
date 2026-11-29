package helper

import (
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/gin-gonic/gin"
)

func TestModelAliasRelayAndRetry(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
	mapping := `{"provider-a":"wrong","gpt-4o":"also-wrong","plain":"legacy"}`
	for _, tc := range []struct {
		models, origin, want string
		mapped               bool
	}{
		{"gpt-4o|provider-a", "provider-a", "gpt-4o", true},
		{"claude|provider-a", "provider-a", "claude", true},
		{"plain", "plain", "legacy", true},
		{"gpt-4o-mini", "gpt-4o-mini", "gpt-4o-mini", false},
	} {
		ch := &model.Channel{Type: constant.ChannelTypeOpenAI, Key: "test", Models: tc.models, ModelMapping: &mapping}
		if err := middleware.SetupContextForSelectedChannel(c, ch, tc.origin); err != nil {
			t.Fatal(err)
		}
		info := &relaycommon.RelayInfo{OriginModelName: tc.origin, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: tc.origin}}
		req := &dto.GeneralOpenAIRequest{Model: tc.origin}
		if err := ModelMappedHelper(c, info, req); err != nil {
			t.Fatal(err)
		}
		if req.Model != tc.want || info.UpstreamModelName != tc.want || info.OriginModelName != tc.origin || info.IsModelMapped != tc.mapped {
			t.Fatalf("%+v => req=%s info=%+v", tc, req.Model, info)
		}
	}
}

func TestCompactModelAliasPreservesPublicBillingName(t *testing.T) {
	for _, entry := range []string{"gpt-4o|provider-a", "gpt-4o|provider-a-openai-compact"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", "/v1/responses/compact", nil)
		origin := "provider-a-openai-compact"
		ch := &model.Channel{Type: constant.ChannelTypeOpenAI, Key: "test", Models: entry}
		if err := middleware.SetupContextForSelectedChannel(c, ch, origin); err != nil {
			t.Fatal(err)
		}
		info := &relaycommon.RelayInfo{OriginModelName: origin, RelayMode: relayconstant.RelayModeResponsesCompact, ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: origin}}
		req := &dto.GeneralOpenAIRequest{Model: origin}
		if err := ModelMappedHelper(c, info, req); err != nil {
			t.Fatal(err)
		}
		if req.Model != "gpt-4o" || info.OriginModelName != origin {
			t.Fatalf("entry=%s upstream=%s origin=%s", entry, req.Model, info.OriginModelName)
		}
	}
}
