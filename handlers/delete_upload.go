package handlers

import (
	"database/sql"
	"errors"
	"fmt"
	"goirc/db/model"
	"goirc/internal/responder"
	db "goirc/model"
	"os"
	"regexp"
	"strconv"
)

var uploadIDRE = regexp.MustCompile(`/uploads/(\d+)\b`)

// DeleteUpload deletes an uploaded file given its url. Anyone may delete any
// upload.
func DeleteUpload(params responder.Responder) error {
	ctx := params.Context()
	m := uploadIDRE.FindStringSubmatch(params.Match(1))
	if m == nil {
		params.Privmsgf(params.Target(), "%s: not an upload url", params.Nick())
		return nil
	}
	id, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return err
	}

	q := model.New(db.DB.DB)
	_, err = q.GetFile(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		params.Privmsgf(params.Target(), "%s: no such upload", params.Nick())
		return nil
	}
	if err != nil {
		return err
	}
	if err := q.DeleteFile(ctx, id); err != nil {
		return fmt.Errorf("DeleteFile: %w", err)
	}
	url := fmt.Sprintf("%s/uploads/%d", os.Getenv("ROOT_URL"), id)
	if err := q.DeleteLinkNotesByText(ctx, sql.NullString{String: url, Valid: true}); err != nil {
		return fmt.Errorf("DeleteLinkNotesByText: %w", err)
	}

	params.Privmsgf(params.Target(), "%s: deleted upload %d", params.Nick(), id)
	return nil
}
