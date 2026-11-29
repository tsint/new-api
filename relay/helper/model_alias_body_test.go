package helper

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

func TestAliasPassThroughPreservesUnknownFieldsZerosAndRetryBody(t *testing.T) {
	raw := `{"model":"public","temperature":0,"stream":false,"vendor":{"enabled":false},"large_id":9007199254740993}`
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(raw))
	t.Cleanup(func() { common.CleanupBodyStorage(c) })
	c.Set("channel_model_aliases", map[string]string{"public": "gpt-4o"})
	info := &relaycommon.RelayInfo{OriginModelName: "public", ChannelMeta: &relaycommon.ChannelMeta{UpstreamModelName: "public"}}
	if err := ModelMappedHelper(c, info, &dto.GeneralOpenAIRequest{Model: "public"}); err != nil {
		t.Fatal(err)
	}
	for _, upstream := range []string{"gpt-4o", "claude"} {
		info.UpstreamModelName = upstream
		body, err := GetPassThroughRequestBody(c, info)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err = common.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		for key, want := range map[string]string{"model": `"` + upstream + `"`, "temperature": "0", "stream": "false", "vendor": `{"enabled":false}`, "large_id": "9007199254740993"} {
			if string(fields[key]) != want {
				t.Fatalf("%s=%s want %s", key, fields[key], want)
			}
		}
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		t.Fatal(err)
	}
	original, _ := storage.Bytes()
	if string(original) != raw {
		t.Fatalf("retry body changed: %s", original)
	}
	info.IsModelAlias = false
	body, err := GetPassThroughRequestBody(c, info)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(body)
	if string(plain) != raw {
		t.Fatal("plain passthrough changed")
	}
}
