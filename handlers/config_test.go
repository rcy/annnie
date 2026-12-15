package handlers

import (
	"testing"

	"goirc/db/model"
	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const (
	getPattern = `^!get (\S+)$`
	setPattern = `^!set (\S+) (.+)$`
)

func configs(t *testing.T) []model.Config {
	t.Helper()
	var rows []model.Config
	if err := db.DB.Select(&rows, `select key, value, nick from configs order by key`); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestGetConfig(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "configs")

	r := respondertest.Run(t, GetConfig, "bob", "#chan", "!get k", getPattern)
	r.AssertTexts(t, "bob: k not found")

	mustExec(t,`insert into configs(key, value, nick) values('k', 'v', 'alice')`)
	r = respondertest.Run(t, GetConfig, "bob", "#chan", "!get k", getPattern)
	r.AssertTexts(t, "bob: k = v")
}

func TestSetConfigNew(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "configs")

	r := respondertest.Run(t, SetConfig, "bob", "#chan", "!set k v", setPattern)
	r.AssertTexts(t, "bob: k = v")

	want := []model.Config{{Key: "k", Value: "v", Nick: "bob"}}
	if got := configs(t); len(got) != 1 || got[0] != want[0] {
		t.Errorf("configs = %+v, want %+v", got, want)
	}
}

func TestSetConfigOverwrite(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "configs")
	mustExec(t,`insert into configs(key, value, nick) values('k', 'v', 'alice')`)

	r := respondertest.Run(t, SetConfig, "bob", "#chan", "!set k v2", setPattern)
	r.AssertTexts(t, "bob: k = v2 (was v)")

	want := model.Config{Key: "k", Value: "v2", Nick: "bob"}
	if got := configs(t); len(got) != 1 || got[0] != want {
		t.Errorf("configs = %+v, want [%+v]", got, want)
	}
}

func TestSetConfigReference(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "configs")
	mustExec(t,`insert into configs(key, value, nick) values('other', 'copied', 'alice')`)

	r := respondertest.Run(t, SetConfig, "bob", "#chan", "!set k $other", setPattern)
	r.AssertTexts(t, "bob: k = copied")

	got := configs(t)
	if len(got) != 2 || got[0] != (model.Config{Key: "k", Value: "copied", Nick: "bob"}) {
		t.Errorf("configs = %+v, want k = copied by bob", got)
	}
}

func TestSetConfigMissingReference(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "configs")

	r := respondertest.Run(t, SetConfig, "bob", "#chan", "!set k $other", setPattern)
	r.AssertTexts(t, "bob: other is not set")

	if got := configs(t); len(got) != 0 {
		t.Errorf("configs = %+v, want none", got)
	}
}
