package model

import (
	"fmt"
	"strings"
)

// SplitChannelModel separates an administrator's model entry into the upstream
// identifier and the public identifier. Entries without an alias retain their name.
func SplitChannelModel(entry string) (upstream, visible string) {
	upstream, visible, aliased := strings.Cut(entry, "|")
	if !aliased {
		// Existing ability rows use the original identifier. Normalizing it here
		// would make database and memory routing disagree after an upgrade.
		return entry, entry
	}
	return strings.TrimSpace(upstream), strings.TrimSpace(visible)
}

// ValidateModelAliases rejects ambiguous public names before any channel is saved.
func (channel *Channel) ValidateModelAliases() error {
	seen := make(map[string]string)
	for _, entry := range channel.GetModels() {
		upstream, visible := SplitChannelModel(entry)
		// Do not impose new alias validation on historical plain entries.
		// Existing rows may contain empty items or names accepted by older versions.
		aliased := strings.Contains(entry, "|")
		if aliased && (upstream == "" || visible == "" || strings.Count(entry, "|") > 1) {
			return fmt.Errorf("模型别名格式错误：%q，请使用 上游模型名|别名，且两侧不能为空", entry)
		}
		if aliased && (len(upstream) > 255 || len(visible) > 255) {
			return fmt.Errorf("模型名称过长：%q（上游名和别名分别最多 255 字节）", entry)
		}
		if previous, ok := seen[visible]; ok && previous != upstream {
			return fmt.Errorf("模型别名重复：%q 对应多个上游模型", visible)
		}
		seen[visible] = upstream
	}
	return nil
}

// GetVisibleModels supplies the public identifiers used for abilities and routing.
// Models itself remains the original configuration for editing and upstream sync.
func (channel *Channel) GetVisibleModels() []string {
	result := make([]string, 0)
	seen := make(map[string]bool)
	for _, entry := range channel.GetModels() {
		_, visible := SplitChannelModel(entry)
		if visible != "" && !seen[visible] {
			result = append(result, visible)
			seen[visible] = true
		}
	}
	return result
}

// channelModelAliases is immutable after its Channel snapshot is published.
// Keeping the source detects copied/admin objects whose Models has since changed.
type channelModelAliases struct {
	source  string
	aliases map[string]string
}

// prepareModelAliases runs before publishing a channel into the memory cache.
// It deliberately does not run lazily in GetModelAliases: requests share channels
// and must never mutate their snapshots during concurrent reads.
func (channel *Channel) prepareModelAliases() {
	if cached := channel.modelAliases; cached != nil && cached.source == channel.Models {
		return
	}
	channel.modelAliases = &channelModelAliases{source: channel.Models, aliases: channel.parseModelAliases()}
}

// GetModelAliases returns a read-only map. Callers must not modify its entries.
// Cached channels reuse their prepared snapshot; temporary/database-only objects
// retain the uncached fallback without publishing or mutating shared state.
func (channel *Channel) GetModelAliases() map[string]string {
	if cached := channel.modelAliases; cached != nil && cached.source == channel.Models {
		return cached.aliases
	}
	return channel.parseModelAliases()
}

func (channel *Channel) parseModelAliases() map[string]string {
	if !strings.Contains(channel.Models, "|") {
		return nil
	}
	aliases := make(map[string]string)
	for _, entry := range channel.GetModels() {
		if strings.Contains(entry, "|") {
			upstream, visible := SplitChannelModel(entry)
			if upstream != "" && visible != "" {
				aliases[visible] = upstream
			}
		}
	}
	return aliases
}
