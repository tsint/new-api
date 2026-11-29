package helper

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

// GetPassThroughRequestBody translates explicit aliases even when DTO conversion
// is bypassed. RawMessage preserves unknown fields, large numbers and zero values.
// The stored client body is never changed, so retries can select another upstream.
func GetPassThroughRequestBody(c *gin.Context, info *relaycommon.RelayInfo) (io.Reader, error) {
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, err
	}
	if !info.IsModelAlias {
		return common.ReaderOnly(storage), nil
	}
	data, err := storage.Bytes()
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err = common.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	// Gemini carries its model in the URL, rather than the JSON body.
	if _, exists := fields["model"]; !exists {
		return common.ReaderOnly(storage), nil
	}
	fields["model"], err = common.Marshal(info.UpstreamModelName)
	if err != nil {
		return nil, err
	}
	data, err = common.Marshal(fields)
	if err != nil {
		return nil, err
	}
	return bytes.NewReader(data), nil
}
