package hub

import (
	"context"

	"github.com/NeilP211/exfil/server/internal/loot"
	"github.com/NeilP211/exfil/server/internal/store"
)

// PersistResults writes each extracted player's match inventory into their
// persistent Postgres stash. Players who died keep nothing. `playerIDs` maps a
// slot to the durable account id to persist under.
func (h *Hub) PersistResults(ctx context.Context, st *store.Store, playerIDs map[int]string) error {
	h.mu.Lock()
	type entry struct {
		id    string
		items []int16
	}
	var toWrite []entry
	for slot := 0; slot < len(h.outcomes); slot++ {
		if h.outcomes[slot] != Extracted {
			continue
		}
		id, ok := playerIDs[slot]
		if !ok {
			continue
		}
		var items []int16
		for _, it := range h.inventories[slot].Items() {
			items = append(items, int16(it))
		}
		toWrite = append(toWrite, entry{id: id, items: items})
	}
	h.mu.Unlock()

	for _, e := range toWrite {
		if len(e.items) == 0 {
			continue
		}
		if err := st.AddToStash(ctx, e.id, e.items); err != nil {
			return err
		}
	}
	return nil
}

// SeedInventoryForTest fills a slot's inventory with the given items. Test
// support only.
func (h *Hub) SeedInventoryForTest(slot int, items ...loot.ItemType) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.inventories[slot] = loot.NewInventory(loot.InventoryCapacity)
	for _, it := range items {
		h.inventories[slot].TryAdd(it)
	}
}

// SetOutcomeForTest forces a slot's match outcome. Test support only.
func (h *Hub) SetOutcomeForTest(slot int, o Outcome) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.outcomes[slot] = o
}
