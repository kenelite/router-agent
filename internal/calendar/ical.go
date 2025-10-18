package calendar

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"router-agent/internal/memory"

	ical "github.com/arran4/golang-ical"
)

// FetchICS downloads an ICS feed and returns its content bytes
func FetchICS(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ics http %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// ParseICS parses ICS data into a list of memory.Event
func ParseICS(data []byte, owner string) ([]memory.Event, error) {
	cal, err := ical.ParseCalendar(strings.NewReader(string(data)))
	if err != nil {
		return nil, err
	}
	var out []memory.Event
	for _, comp := range cal.Components {
		ve, ok := comp.(*ical.VEvent)
		if !ok {
			continue
		}

		uid := safeText(ve.GetProperty(ical.ComponentPropertyUniqueId))
		title := safeText(ve.GetProperty(ical.ComponentPropertySummary))
		desc := safeText(ve.GetProperty(ical.ComponentPropertyDescription))
		loc := safeText(ve.GetProperty(ical.ComponentPropertyLocation))

		// Parse DTSTART (all-day or time-aware)
		startProp := ve.GetProperty(ical.ComponentPropertyDtStart)
		var whenStr string
		if t, ok := parsePropTime(startProp); ok {
			whenStr = formatTime(t)
		}

		// Build tags
		tags := []string{"calendar:" + owner}
		if loc != "" {
			tags = append(tags, "loc:"+loc)
		}

		// Notes prefer description; include location if present
		notes := desc
		if loc != "" {
			if notes != "" {
				notes += " | "
			}
			notes += "地点:" + loc
		}

		id := makeEventID(owner, uid, title, whenStr)
		out = append(out, memory.Event{
			ID:    id,
			Title: title,
			When:  whenStr,
			Who:   []string{owner},
			Notes: notes,
			Tags:  tags,
		})
	}
	return out, nil
}

// ParseICSRange parses and filters events that start within [start,end]
func ParseICSRange(data []byte, owner string, start, end time.Time) ([]memory.Event, error) {
	evs, err := ParseICS(data, owner)
	if err != nil {
		return nil, err
	}
	var out []memory.Event
	for _, ev := range evs {
		if t, err := time.Parse("2006-01-02 15:04", ev.When); err == nil {
			if (t.Equal(start) || t.After(start)) && (t.Equal(end) || t.Before(end)) {
				out = append(out, ev)
			}
		} else {
			// If unparsable time, keep it (best-effort)
			out = append(out, ev)
		}
	}
	return out, nil
}

// ParseICSWindow parses and filters events that start within now..now+days
func ParseICSWindow(data []byte, owner string, days int) ([]memory.Event, error) {
	if days <= 0 {
		days = 7
	}
	now := time.Now()
	end := now.Add(time.Duration(days) * 24 * time.Hour)
	return ParseICSRange(data, owner, now, end)
}

func safeText(p *ical.IANAProperty) string {
	if p == nil {
		return ""
	}
	// IANAProperty exposes Value as string field
	return strings.TrimSpace(p.Value)
}

// parsePropTime handles all-day and timezoned DTSTART
func parsePropTime(p *ical.IANAProperty) (time.Time, bool) {
	if p == nil {
		return time.Time{}, false
	}
	v := safeText(p)
	if v == "" {
		return time.Time{}, false
	}
	// Try common ICS formats
	layouts := []string{
		"20060102T150405Z07:00", // with TZ offset (rare)
		"20060102T150405Z",      // UTC Z
		"20060102T150405",       // local/no zone
		"20060102",              // all-day
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}
	// Try offset without colon (e.g., -0700)
	if len(v) == len("20060102T150405-0700") {
		if t, err := time.Parse("20060102T150405-0700", v); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04")
}

func makeEventID(owner, uid, title, when string) string {
	if uid != "" {
		return fmt.Sprintf("calendar-%s-%s", owner, uid)
	}
	// Stable fallback
	h := sha1.Sum([]byte(owner + "|" + title + "|" + when))
	return "calendar-" + owner + "-" + hex.EncodeToString(h[:8])
}
