package topic

import (
	"slices"
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

func TestPrepend(t *testing.T) {
	for _, tc := range []struct{ text, current, want string }{
		{"new", "", "new"},
		{"new", "old", "new | old"},
		{"new", "b | a", "new | b | a"},
	} {
		if got := Prepend(tc.text, tc.current); got != tc.want {
			t.Errorf("Prepend(%q, %q) = %q, want %q", tc.text, tc.current, got, tc.want)
		}
	}
}

// fakeChannel holds a topic and records every SetTopic call.
type fakeChannel struct {
	topic string
	set   []string
}

func (c *fakeChannel) Topic() string { return c.topic }
func (c *fakeChannel) SetTopic(topic string) {
	c.set = append(c.set, topic)
	c.topic = topic
}

const pattern = `^!topic (.+)$`

type topicRow struct{ Nick, Text string }

func topics(t *testing.T) []topicRow {
	t.Helper()
	var rows []topicRow
	if err := db.DB.Select(&rows, `select nick, text from topics order by id`); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestHandle(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "topics")
	ch := &fakeChannel{topic: "old"}

	r := respondertest.Run(t, Handle(ch), "bob", "#chan", "!topic new", pattern)
	r.AssertNothingSent(t)

	if want := []string{"new | old"}; !slices.Equal(ch.set, want) {
		t.Errorf("SetTopic calls = %q, want %q", ch.set, want)
	}
	if got, want := topics(t), []topicRow{{"bob", "new"}}; !slices.Equal(got, want) {
		t.Errorf("topics = %+v, want %+v", got, want)
	}
}

func TestHandleBlank(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "topics")
	ch := &fakeChannel{topic: "old"}

	respondertest.Run(t, Handle(ch), "bob", "#chan", "!topic   ", pattern).AssertNothingSent(t)

	if len(ch.set) != 0 {
		t.Errorf("SetTopic calls = %q, want none", ch.set)
	}
	if got := topics(t); len(got) != 0 {
		t.Errorf("topics = %+v, want none", got)
	}
}
