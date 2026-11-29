package controller

import (
	"github.com/QuantumNous/new-api/model"
	"reflect"
	"strings"
	"testing"
)

func TestValidateChannelAliasOnCreateAndEdit(t *testing.T) {
	for _, add := range []bool{true, false} {
		for _, entry := range []string{"gpt|", "|public", "gpt|public|extra", "gpt|public,claude|public"} {
			if err := validateChannel(&model.Channel{Type: 1, Key: "test", Models: entry}, add); err == nil {
				t.Errorf("accepted add=%v %s", add, entry)
			}
		}
	}
	if err := model.EditChannelByTag("test", nil, nil, strPtrAlias("gpt|"), nil, nil, nil, nil, nil); err == nil {
		t.Fatal("tag edit accepted invalid alias")
	}
}
func strPtrAlias(s string) *string { return &s }

func TestUpstreamSyncPreservesAliases(t *testing.T) {
	add, remove := collectPendingUpstreamModelChangesFromModels([]string{"gpt-4o|a", "gpt-4o|b", "removed|old", "plain"}, []string{"gpt-4o", "plain", "new"}, nil, nil)
	if !reflect.DeepEqual(add, []string{"new"}) || !reflect.DeepEqual(remove, []string{"removed|old"}) {
		t.Fatalf("add=%v remove=%v", add, remove)
	}
}

func TestLegacyPlainModelLengthValidationKeepsExistingSemantics(t *testing.T) {
	ch := &model.Channel{Type: 1, Key: "test", Models: strings.Repeat("x", 256)}
	if err := validateChannel(ch, true); err == nil {
		t.Fatal("new plain model exceeding existing length limit accepted")
	}
	if err := validateChannel(ch, false); err != nil {
		t.Fatalf("historical plain name rejected on edit: %v", err)
	}
	ch.Models = strings.Repeat("u", 255) + "|" + strings.Repeat("a", 255)
	if err := validateChannel(ch, true); err != nil {
		t.Fatalf("valid alias rejected using combined expression length: %v", err)
	}
}
