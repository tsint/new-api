package model

import (
	"reflect"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestLegacyChannelModelsRemainUnchanged(t *testing.T) {
	for _, entry := range []string{"gpt-4o", "claude-3-7-sonnet", "vendor/model:latest", " legacy-model ", "", strings.Repeat("x", 256)} {
		upstream, visible := SplitChannelModel(entry)
		if upstream != entry || visible != entry {
			t.Errorf("legacy entry %q changed to %q/%q", entry, upstream, visible)
		}
		ch := &Channel{Models: entry}
		if err := ch.ValidateModelAliases(); err != nil {
			t.Errorf("legacy entry %q rejected: %v", entry, err)
		}
		if len(ch.GetModelAliases()) != 0 {
			t.Errorf("legacy entry %q generated an alias", entry)
		}
	}
	if err := (&Channel{Models: "gpt-4o,,gpt-4o-mini"}).ValidateModelAliases(); err != nil {
		t.Fatalf("historical empty list entry rejected: %v", err)
	}
}

func TestLegacyDatabaseUpgradeRequiresNoAbilityRebuild(t *testing.T) {
	oldDB, oldCache, oldCol := DB, common.MemoryCacheEnabled, commonGroupCol
	oldChannels, oldGroups, oldFormats := channelsIDM, group2model2channels, group2model2format2channels
	t.Cleanup(func() {
		DB = oldDB
		common.MemoryCacheEnabled = oldCache
		commonGroupCol = oldCol
		channelsIDM = oldChannels
		group2model2channels = oldGroups
		group2model2format2channels = oldFormats
	})
	var err error
	DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	commonGroupCol = "`group`"
	if err = DB.AutoMigrate(&Channel{}, &Ability{}); err != nil {
		t.Fatal(err)
	}
	priority := int64(0)
	raw := "gpt-4o,gpt-4o-mini,vendor/model:latest, legacy-model "
	legacy := Channel{Id: 1, Type: 1, Key: "legacy-key", Status: common.ChannelStatusEnabled, Group: "default", Models: raw, Priority: &priority}
	// Seed the exact old persisted layout; do not invoke the new save/index helpers.
	if err = DB.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	names := strings.Split(raw, ",")
	for _, name := range names {
		ability := Ability{ChannelId: 1, Group: "default", Model: name, Enabled: true, Priority: &priority}
		if err = DB.Create(&ability).Error; err != nil {
			t.Fatal(err)
		}
	}
	verify := func() {
		t.Helper()
		for _, cached := range []bool{false, true} {
			common.MemoryCacheEnabled = cached
			InitChannelCache()
			for _, name := range names {
				ch, err := GetRandomSatisfiedChannel("default", name, 0, common.FormatGroupOpenAI)
				if err != nil || ch == nil || ch.Id != 1 {
					t.Fatalf("cache=%v legacy model=%q channel=%v err=%v", cached, name, ch, err)
				}
			}
		}
	}
	verify()
	// New aliased channels can be added alongside untouched old rows.
	added := Channel{Id: 2, Type: 1, Key: "new-key", Status: common.ChannelStatusEnabled, Group: "default", Models: "gpt-4o|provider-new", Priority: &priority}
	if err = added.Insert(); err != nil {
		t.Fatal(err)
	}
	verify()
	for _, cached := range []bool{false, true} {
		common.MemoryCacheEnabled = cached
		InitChannelCache()
		ch, err := GetRandomSatisfiedChannel("default", "provider-new", 0, common.FormatGroupOpenAI)
		if err != nil || ch == nil || ch.Id != 2 {
			t.Fatalf("new alias: cache=%v channel=%v err=%v", cached, ch, err)
		}
	}
	var saved Channel
	if err = DB.First(&saved, 1).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Models != raw || !reflect.DeepEqual(saved.GetVisibleModels(), names) {
		t.Fatalf("legacy names changed: %q / %v", saved.Models, saved.GetVisibleModels())
	}
	// A later manual index repair must also remain compatible.
	if err = saved.UpdateAbilities(nil); err != nil {
		t.Fatal(err)
	}
	verify()
}
