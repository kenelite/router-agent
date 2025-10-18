package alerts

import (
	"context"
	"log"
	"strings"
	"time"

	"router-agent/internal/homeassistant"
	"router-agent/internal/memory"
)

// CheckAndNotifyLowStock scans items and sends a shopping list via HA notification
func CheckAndNotifyLowStock(ctx context.Context, store *memory.Store, ha *homeassistant.Client) {
	items, _ := store.ListItems()
	var low []string
	for _, it := range items {
		if it.AlertEnabled && it.MinThreshold > 0 && it.Qty < it.MinThreshold {
			low = append(low, it.Name)
		}
	}
	if len(low) == 0 {
		return
	}
	msg := "补货清单：" + strings.Join(low, ", ")
	if err := ha.SendNotification(ctx, "库存提醒", msg); err != nil {
		log.Printf("alerts notify: %v", err)
	}
}

// StartDailyScheduler runs a daily check at given HH:MM local time
func StartDailyScheduler(ctx context.Context, store *memory.Store, ha *homeassistant.Client, hhmm string) {
	// compute next run
	next := nextAt(hhmm)
	timer := time.NewTimer(time.Until(next))
	go func() {
		for {
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				CheckAndNotifyLowStock(ctx, store, ha)
				// schedule next day
				next = next.Add(24 * time.Hour)
				timer.Reset(time.Until(next))
			}
		}
	}()
}

func nextAt(hhmm string) time.Time {
	now := time.Now()
	parts := strings.Split(hhmm, ":")
	h, m := 9, 0
	if len(parts) == 2 {
		if v, err := time.Parse("15:04", hhmm); err == nil {
			h = v.Hour()
			m = v.Minute()
		}
	}
	t := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	if !t.After(now) {
		t = t.Add(24 * time.Hour)
	}
	return t
}
