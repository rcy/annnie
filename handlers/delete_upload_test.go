package handlers

import (
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const deletePattern = `^!delete (\S+)$`

func resetUploads(t *testing.T) {
	t.Helper()
	respondertest.ResetTables(t, db.DB, "files", "notes")
	t.Setenv("ROOT_URL", "https://example.test")
}

func TestDeleteUploadNotUploadURL(t *testing.T) {
	resetUploads(t)
	r := respondertest.Run(t, DeleteUpload, "bob", "#chan", "!delete https://example.com/x", deletePattern)
	r.AssertTexts(t, "bob: not an upload url")
}

func TestDeleteUploadUnknown(t *testing.T) {
	resetUploads(t)
	r := respondertest.Run(t, DeleteUpload, "bob", "#chan", "!delete https://example.test/uploads/42", deletePattern)
	r.AssertTexts(t, "bob: no such upload")
}

func TestDeleteUpload(t *testing.T) {
	resetUploads(t)
	mustExec(t,`insert into files(id, nick, content) values(42, 'alice', x'00')`)
	mustExec(t,`insert into files(id, nick, content) values(43, 'alice', x'00')`)
	mustExec(t,`insert into notes(nick, text, kind, target) values('alice', 'https://example.test/uploads/42', 'link', '#chan')`)
	mustExec(t,`insert into notes(nick, text, kind, target) values('alice', 'https://example.test/uploads/43', 'link', '#chan')`)

	r := respondertest.Run(t, DeleteUpload, "bob", "#chan", "!delete https://example.test/uploads/42", deletePattern)
	r.AssertTexts(t, "bob: deleted upload 42")

	var ids []int64
	if err := db.DB.Select(&ids, `select id from files order by id`); err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != 43 {
		t.Errorf("files = %v, want [43]", ids)
	}
	got := notes(t)
	if len(got) != 1 || got[0].Text != "https://example.test/uploads/43" {
		t.Errorf("notes = %+v, want only the uploads/43 link", got)
	}
}
