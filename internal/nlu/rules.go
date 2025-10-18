package nlu

import (
	"strings"
	"router-agent/internal/memory"
)

type Intent string
const (
	IntentUnknown Intent = "unknown"
	IntentDiet Intent = "diet_suggestion"
	IntentInventory Intent = "inventory_check"
	IntentSchedule Intent = "schedule_check"
)

type Context struct {
	Intent Intent `json:"intent"`
	User   string `json:"user"`
	Member *memory.Member `json:"member,omitempty"`
	Items  []memory.Item `json:"items,omitempty"`
	Events []memory.Event `json:"events,omitempty"`
}

func Detect(q string) Intent {
	l := strings.ToLower(q)
	q = strings.ReplaceAll(l, " ", "")
	switch {
	case strings.Contains(q, "吃") || strings.Contains(q, "晚餐") || strings.Contains(q, "早餐") || strings.Contains(q, "午餐"):
		return IntentDiet
	case strings.Contains(q, "有没有") || strings.Contains(q, "还有没有") || strings.Contains(q, "库存") || strings.Contains(q, "剩下"):
		return IntentInventory
	case strings.Contains(q, "安排") || strings.Contains(q, "日程") || strings.Contains(q, "行程") || strings.Contains(q, "事件"):
		return IntentSchedule
	default:
		return IntentUnknown
	}
}

func BuildContext(intent Intent, user string, mems []memory.Member, items []memory.Item, evs []memory.Event) Context {
	var m *memory.Member
	for i := range mems {
		if strings.EqualFold(mems[i].Name, user) {
			m = &mems[i]
			break
		}
	}
	ctx := Context{Intent: intent, User: user, Member: m}
	switch intent {
	case IntentInventory:
		ctx.Items = items
	case IntentSchedule:
		ctx.Events = evs
	case IntentDiet:
		ctx.Items = items
	}
	return ctx
}
