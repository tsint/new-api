package model

import (
	"reflect"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestChannelModelAliases(t *testing.T) {
	ch := &Channel{Models: " gpt-4o | provider-a ,gpt-4o|provider-b,gpt-4o-mini,gpt-4o|provider-a"}
	if got := ch.GetVisibleModels(); !reflect.DeepEqual(got, []string{"provider-a", "provider-b", "gpt-4o-mini"}) {
		t.Fatalf("visible = %v", got)
	}
	if got := ch.GetModelAliases(); !reflect.DeepEqual(got, map[string]string{"provider-a": "gpt-4o", "provider-b": "gpt-4o"}) {
		t.Fatalf("aliases = %v", got)
	}
	if err := ch.ValidateModelAliases(); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"gpt|", "|alias", "gpt|a|b", "gpt|same,claude|same", "gpt|same,same", strings.Repeat("x", 256) + "|a", "gpt|" + strings.Repeat("a", 256)} {
		if err := (&Channel{Models: raw}).ValidateModelAliases(); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestChannelAliasRoutingAndUpdates(t *testing.T) {
	oldGroupCol := commonGroupCol
	commonGroupCol = "`group`"
	t.Cleanup(func() { commonGroupCol = oldGroupCol })
	oldDB, oldCache := DB, common.MemoryCacheEnabled
	oldChannels, oldGroups, oldFormats := channelsIDM, group2model2channels, group2model2format2channels
	t.Cleanup(func() {
		DB = oldDB
		common.MemoryCacheEnabled = oldCache
		channelsIDM = oldChannels
		group2model2channels = oldGroups
		group2model2format2channels = oldFormats
	})
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	DB = db
	if err = db.AutoMigrate(&Channel{}, &Ability{}); err != nil {
		t.Fatal(err)
	}
	for i, raw := range []string{"gpt-4o|provider-a,gpt-4o-mini", "gpt-4o|provider-b"} {
		ch := Channel{Id: i + 1, Type: 1, Models: raw, Group: "default", Status: common.ChannelStatusEnabled}
		if err = db.Create(&ch).Error; err != nil {
			t.Fatal(err)
		}
		if err = ch.AddAbilities(nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, cached := range []bool{false, true} {
		common.MemoryCacheEnabled = cached
		InitChannelCache()
		for name, id := range map[string]int{"provider-a": 1, "provider-b": 2, "gpt-4o-mini": 1} {
			ch, err := GetRandomSatisfiedChannel("default", name, 0, common.FormatGroupOpenAI)
			if err != nil || ch == nil || ch.Id != id {
				t.Fatalf("cache=%v name=%s ch=%v err=%v", cached, name, ch, err)
			}
		}
		ch, err := GetRandomSatisfiedChannel("default", "gpt-4o", 0, common.FormatGroupOpenAI)
		if err != nil || ch != nil {
			t.Fatalf("upstream leaked: %v %v", ch, err)
		}
	}
	ch := Channel{Id: 1, Type: 1, Models: "gpt-4o|renamed", Group: "default", Status: common.ChannelStatusEnabled}
	if err = db.Model(&Channel{}).Where("id = ?", 1).Update("models", ch.Models).Error; err != nil {
		t.Fatal(err)
	}
	if err = ch.UpdateAbilities(nil); err != nil {
		t.Fatal(err)
	}
	common.MemoryCacheEnabled = true
	InitChannelCache()
	if got := GetEnabledModels(); len(got) != 2 {
		t.Fatalf("models=%v", got)
	}
	if c, _ := GetRandomSatisfiedChannel("default", "provider-a", 0, common.FormatGroupOpenAI); c != nil {
		t.Fatal("old alias retained")
	}
	if c, e := GetRandomSatisfiedChannel("default", "renamed", 0, common.FormatGroupOpenAI); e != nil || c == nil {
		t.Fatalf("new alias missing: %v", e)
	}
}
