package calendar

import (
	"context"
	"log"
	"time"

	"router-agent/internal/memory"
)

// SyncMemberCalendars fetches and upserts events for a member
func SyncMemberCalendars(ctx context.Context, store *memory.Store, m memory.Member) error {
	for _, url := range m.CalendarURLs {
		data, err := FetchICS(ctx, url)
		if err != nil {
			log.Printf("calendar: fetch %s: %v", url, err)
			continue
		}
		events, err := ParseICS(data, m.Name)
		if err != nil {
			log.Printf("calendar: parse %s: %v", url, err)
			continue
		}
		for _, ev := range events {
			_ = store.UpsertEvent(ev)
		}
	}
	return nil
}

// StartScheduler runs periodic calendar sync
func StartScheduler(ctx context.Context, store *memory.Store, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				mems, _ := store.ListMembers()
				for _, m := range mems {
					if len(m.CalendarURLs) == 0 {
						continue
					}
					_ = SyncMemberCalendars(ctx, store, m)
				}
			}
		}
	}()
}
