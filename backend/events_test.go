package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestCleanTags(t *testing.T) {
	got, msg := cleanTags([]string{"  #WarOfAsh ", "warofash", "Plague  Year", "", "#", "WAROFASH", "plague year"})
	if msg != "" {
		t.Fatalf("unexpected error %q", msg)
	}
	want := []string{"WarOfAsh", "Plague Year"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	if _, msg := cleanTags([]string{strings.Repeat("x", maxTagLength+1)}); msg == "" {
		t.Error("over-long tag should be rejected")
	}
	many := make([]string, maxTagsPerEvent+1)
	for i := range many {
		many[i] = strings.Repeat("a", 1) + string(rune('A'+i%26)) + string(rune('a'+i/26))
	}
	if _, msg := cleanTags(many); msg == "" {
		t.Error("too many tags should be rejected")
	}
}

func TestDateBeforeOrdersChronologically(t *testing.T) {
	// Text order would put "-0054" and "01-01-0999" in the wrong places.
	ordered := []string{"01-01--0200", "01-01--0054", "01-01-0001", "31-12-0999", "01-01-1000", "15-03-1054", "20-03-1054", "garbage", ""}
	for i := 0; i < len(ordered)-1; i++ {
		a, b := ordered[i], ordered[i+1]
		if !dateBefore(a, b) && !(i >= 7) { // the last two are both unreadable: neither is "before"
			t.Errorf("%q should sort before %q", a, b)
		}
		if dateBefore(b, a) {
			t.Errorf("%q must not sort before %q", b, a)
		}
	}
	if dateBefore("garbage", "") || dateBefore("", "garbage") {
		t.Error("two unreadable dates tie")
	}
}

func TestSourceEventName(t *testing.T) {
	if got := sourceEventName(eventSource{Type: "character", Name: "Aria"}); got != "Birth of Aria" {
		t.Errorf("got %q", got)
	}
	if got := sourceEventName(eventSource{Type: "location", Name: "Aldoria"}); got != "Founding of Aldoria" {
		t.Errorf("got %q", got)
	}
}

// A long list reads tags and people counts for every event at once, a short
// one event by event: both must say the same, in the same order.
func TestLongEventListMatchesTheShortOne(t *testing.T) {
	mgr, h := newTestServer(t)
	id := createStoryDirect(t, mgr, "Many")
	app, err := mgr.open(id)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := app.db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for c := 1; c <= 3; c++ {
		exec(`INSERT INTO characters (id) VALUES (?)`, c)
		exec(`INSERT INTO character_versions (character_id, is_current, name, level) VALUES (?, 0, 'Old', 1), (?, 1, 'Now', 2)`, c, c)
	}
	dates := []any{"01-01-1000", "05-02-1000", "01-01--0050", "", "someday", "7", "03-02-1000"}
	for i := 1; i <= 60; i++ {
		exec(`INSERT INTO events (id, name, event_date) VALUES (?, ?, ?)`, i, "Event", dates[i%len(dates)])
		for c := 1; c <= i%4; c++ {
			exec(`INSERT INTO event_characters (event_id, character_id) VALUES (?, ?)`, i, c)
		}
		if i%6 == 0 {
			exec(`INSERT INTO event_tags (event_id, tag) VALUES (?, 'few'), (?, 'also')`, i, i)
		}
	}
	list := func(query string) (out []eventSummary) {
		t.Helper()
		rec := do(t, h, "GET", "/api/s/"+id+"/events"+query, nil, "")
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %v %s", query, err, rec.Body.String())
		}
		return out
	}
	long, short := list(""), list("?tag=few")
	if len(long) != 60 || len(short) != 10 {
		t.Fatalf("%d and %d events", len(long), len(short))
	}
	var same []eventSummary
	for i, e := range long {
		if e.PeopleCount != int(e.ID%4) {
			t.Errorf("event %d: %d people", e.ID, e.PeopleCount)
		}
		if i > 0 && dateBefore(e.EventDate, long[i-1].EventDate) {
			t.Errorf("%q comes after %q", e.EventDate, long[i-1].EventDate)
		}
		if e.ID%6 == 0 {
			same = append(same, e)
		}
	}
	if !reflect.DeepEqual(same, short) {
		t.Errorf("the long list says\n%+v\nthe short one\n%+v", same, short)
	}
}
