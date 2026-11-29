package model

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupAliasCacheDB(t *testing.T) {
	t.Helper()
	oldDB, oldEnabled, oldCol := DB, common.MemoryCacheEnabled, commonGroupCol
	oldChannels, oldGroups, oldFormats := channelsIDM, group2model2channels, group2model2format2channels
	t.Cleanup(func() {
		DB = oldDB
		common.MemoryCacheEnabled = oldEnabled
		commonGroupCol = oldCol
		channelsIDM = oldChannels
		group2model2channels = oldGroups
		group2model2format2channels = oldFormats
	})
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	DB = db
	common.MemoryCacheEnabled = true
	commonGroupCol = "`group`"
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	if err = db.AutoMigrate(&Channel{}, &Ability{}); err != nil {
		t.Fatal(err)
	}
	for i, models := range []string{"gpt-4o|public,plain", "legacy"} {
		ch := Channel{Id: i + 1, Type: 1, Key: "test", Status: common.ChannelStatusEnabled, Group: "default", Models: models}
		if err = ch.Insert(); err != nil {
			t.Fatal(err)
		}
	}
	if DB.Migrator().HasColumn(&Channel{}, "model_aliases") {
		t.Fatal("runtime alias cache became a database column")
	}
	InitChannelCache()
}

func TestAliasCacheHotPathDoesNotAllocate(t *testing.T) {
	setupAliasCacheDB(t)
	for _, id := range []int{1, 2} {
		ch, err := CacheGetChannel(id)
		if err != nil {
			t.Fatal(err)
		}
		if allocations := testing.AllocsPerRun(100, func() { aliasCacheBenchmarkSink = ch.GetModelAliases() }); allocations != 0 {
			t.Errorf("channel %d: cached alias reads allocate %g times per call", id, allocations)
		}
	}
}

func TestAliasCacheRefreshKeepsOldRequestSnapshot(t *testing.T) {
	setupAliasCacheDB(t)
	old, _ := CacheGetChannel(1)
	oldAliases := old.GetModelAliases()
	data, err := common.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "modelAliases") || strings.Contains(string(data), "model_aliases") {
		t.Fatal("runtime alias cache leaked into the channel response")
	}
	for _, raw := range []string{"claude|public", "plain"} {
		ch := Channel{Id: 1, Type: 1, Key: "test", Status: common.ChannelStatusEnabled, Group: "default", Models: raw}
		if err := DB.Model(&Channel{}).Where("id = ?", 1).Update("models", raw).Error; err != nil {
			t.Fatal(err)
		}
		if err := ch.UpdateAbilities(nil); err != nil {
			t.Fatal(err)
		}
		InitChannelCache()
		current, _ := CacheGetChannel(1)
		if current == old {
			t.Fatal("refresh reused the published channel")
		}
		want := map[string]string{"public": "claude"}
		if raw == "plain" {
			want = nil
		}
		if !reflect.DeepEqual(current.GetModelAliases(), want) {
			t.Fatalf("current aliases=%v want %v", current.GetModelAliases(), want)
		}
		if oldAliases["public"] != "gpt-4o" || old.GetModelAliases()["public"] != "gpt-4o" {
			t.Fatal("refresh mutated in-flight request aliases")
		}
	}
}

func TestAliasCacheSingleUpdateAndFallback(t *testing.T) {
	setupAliasCacheDB(t)
	previous, _ := CacheGetChannel(1)
	// A copy may retain an old prepared snapshot; a changed Models must invalidate it.
	edited := *previous
	edited.Models = "claude|public"
	if got := edited.GetModelAliases()["public"]; got != "claude" {
		t.Fatalf("stale fallback: %s", got)
	}
	CacheUpdateChannel(&edited)
	cached, _ := CacheGetChannel(1)
	if cached == &edited {
		t.Fatal("cache published a mutable caller object")
	}
	if got := cached.GetModelAliases()["public"]; got != "claude" {
		t.Fatal(got)
	}
	if n := testing.AllocsPerRun(100, func() { aliasCacheBenchmarkSink = cached.GetModelAliases() }); n != 0 {
		t.Fatalf("replacement not prepared: %g", n)
	}
	if got := previous.GetModelAliases()["public"]; got != "gpt-4o" {
		t.Fatal("previous snapshot changed")
	}
	common.MemoryCacheEnabled = false
	fresh, err := CacheGetChannel(1)
	if err != nil {
		t.Fatal(err)
	}
	if got := fresh.GetModelAliases()["public"]; got != "gpt-4o" {
		t.Fatalf("database fallback=%s", got)
	}
}

func TestAliasCacheConcurrentReads(t *testing.T) {
	setupAliasCacheDB(t)
	ch, _ := CacheGetChannel(1)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				if ch.GetModelAliases()["public"] != "gpt-4o" {
					t.Error("wrong alias")
				}
			}
		}()
	}
	wg.Wait()
}

var aliasCacheBenchmarkSink map[string]string

func BenchmarkChannelModelAliases(b *testing.B) {
	for _, count := range []int{10, 100, 1000} {
		for _, aliased := range []bool{false, true} {
			entries := make([]string, count)
			for i := range entries {
				entries[i] = fmt.Sprintf("model-%d", i)
				if aliased {
					entries[i] += fmt.Sprintf("|public-%d", i)
				}
			}
			raw := strings.Join(entries, ",")
			b.Run(fmt.Sprintf("models=%d/aliases=%v/parse", count, aliased), func(b *testing.B) {
				ch := Channel{Models: raw}
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					aliasCacheBenchmarkSink = ch.GetModelAliases()
				}
			})
			b.Run(fmt.Sprintf("models=%d/aliases=%v/cached", count, aliased), func(b *testing.B) {
				// Use the actual cache loading path outside the timed section.
				// prepareModelAliases is tested through InitChannelCache above.
				ch := Channel{Models: raw}
				ch.prepareModelAliases()
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					aliasCacheBenchmarkSink = ch.GetModelAliases()
				}
			})
		}
	}
}
