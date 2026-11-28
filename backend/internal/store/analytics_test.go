package store

import (
	"context"
	"testing"
)

func TestVisitorAnalytics(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer s.Close()

	if err := s.RecordVisitorEvent(ctx, VisitorEvent{
		VisitorID:   "v_test1",
		Username:    "alice",
		IP:          "203.0.113.10",
		DeviceType:  "mobile",
		DeviceModel: "iPhone",
		OS:          "iOS",
		Browser:     "Safari",
		Screen:      "390x844",
		Event:       "page_view",
		Target:      "/",
	}); err != nil {
		t.Fatalf("record page_view: %v", err)
	}
	if err := s.RecordVisitorEvent(ctx, VisitorEvent{
		VisitorID:   "v_test1",
		Username:    "alice",
		IP:          "203.0.113.10",
		DeviceType:  "mobile",
		DeviceModel: "iPhone",
		OS:          "iOS",
		Browser:     "Safari",
		Event:       "shop_taobao",
		Target:      "SPR-0001",
	}); err != nil {
		t.Fatalf("record click: %v", err)
	}

	sum, err := s.GetAnalyticsSummary(ctx)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if sum.TodayPV != 1 || sum.TodayUV != 1 || sum.TotalEvents != 2 || sum.MobileCount != 2 {
		t.Fatalf("unexpected summary: %+v", sum)
	}

	evs, err := s.ListVisitorEvents(ctx, "shop_taobao", "iPhone", 50)
	if err != nil || len(evs) != 1 || evs[0].Target != "SPR-0001" {
		t.Fatalf("unexpected filtered events: %+v err=%v", evs, err)
	}

	if err := s.ClearVisitorEvents(ctx); err != nil {
		t.Fatalf("clear: %v", err)
	}
	evsAfter, _ := s.ListVisitorEvents(ctx, "", "", 50)
	if len(evsAfter) != 0 {
		t.Fatalf("expected 0 events after clear, got %d", len(evsAfter))
	}
}
