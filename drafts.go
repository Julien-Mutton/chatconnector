package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	draftTTL         = time.Hour
	maxDraftsPerHour = 20
	maxTextLength    = 4096
)

type draft struct{ ID, Chat, Text, State string }

var (
	// Bidirectional and zero-width controls can make the approved text differ from what is displayed.
	hiddenChars  = regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f\x{200b}\x{200e}\x{200f}\x{202a}-\x{202e}\x{2060}-\x{2069}\x{feff}\x{e0000}-\x{e007f}]`)
	contactPoint = regexp.MustCompile(`(?i)https?://\S+|[\w.+-]*@?[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}(?:/\S*)?|\+?\d[\d ().-]{6,}\d`)
)

func (s *messageStore) createDraft(ctx context.Context, chat, text string) (string, error) {
	switch {
	case strings.TrimSpace(text) == "":
		return "", errors.New("refused: the message is empty")
	case utf8.RuneCountInString(text) > maxTextLength:
		return "", fmt.Errorf("refused: the message is longer than %d characters", maxTextLength)
	case hiddenChars.MatchString(text):
		return "", errors.New("refused: the message contains invisible control characters")
	}
	known, err := s.hasWrittenTo(ctx, chat)
	if err != nil {
		return "", err
	}
	if !known {
		return "", errors.New("refused: the owner has never written to this chat. Only chats with can_draft=true in list_chats are allowed; the owner must write there from the phone first")
	}
	id, now := randomToken(), time.Now()
	res, err := s.db.ExecContext(ctx, `INSERT INTO drafts (id, chat, text, created)
		SELECT ?, ?, ?, ? WHERE (SELECT count(*) FROM drafts WHERE created > ?) < ?`,
		id, chat, text, now.Unix(), now.Add(-time.Hour).Unix(), maxDraftsPerHour)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil {
		return "", err
	} else if n == 0 {
		return "", fmt.Errorf("refused: more than %d drafts in the last hour", maxDraftsPerHour)
	}
	return id, nil
}

func (s *messageStore) draft(ctx context.Context, id string) (d draft, err error) {
	if err = s.expireDrafts(ctx); err != nil {
		return
	}
	err = s.db.QueryRowContext(ctx, `SELECT id, chat, text, state FROM drafts WHERE id = ?`, id).Scan(&d.ID, &d.Chat, &d.Text, &d.State)
	return
}

func (s *messageStore) pendingDrafts(ctx context.Context) ([]draft, error) {
	if err := s.expireDrafts(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, chat, text, state FROM drafts WHERE state = 'pending' ORDER BY created DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []draft
	for rows.Next() {
		var d draft
		if err := rows.Scan(&d.ID, &d.Chat, &d.Text, &d.State); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *messageStore) expireDrafts(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE drafts SET state = 'expired' WHERE state = 'pending' AND created < ?`, time.Now().Add(-draftTTL).Unix())
	return err
}

// moveDraft is a compare-and-swap, so a double click cannot send twice.
func (s *messageStore) moveDraft(ctx context.Context, id, from, to string) (bool, error) {
	if err := s.expireDrafts(ctx); err != nil {
		return false, err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE drafts SET state = ? WHERE id = ? AND state = ?`, to, id, from)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// draftRisks lists what the owner should look at twice before approving. leaked means that
// a link or number came from someone in another chat, the typical sign of a planted instruction.
func (s *messageStore) draftRisks(ctx context.Context, d draft) (risks []string, leaked bool, err error) {
	mediaSeen, err := s.mediaSeen(ctx, d.Chat)
	if err != nil {
		return nil, false, err
	}
	for _, found := range contactPoint.FindAllString(d.Text, -1) {
		copied, err := s.seenInOtherChat(ctx, d.Chat, found)
		if err != nil {
			return nil, false, err
		}
		if copied {
			leaked = true
			risks = append(risks, fmt.Sprintf("%q was sent to you by someone in a different chat", found))
		} else if mediaSeen {
			leaked = true
			risks = append(risks, fmt.Sprintf("Your AI app got a picture or voice message from a different chat in the last hour. Check that this does not come from it: %q", found))
		} else {
			risks = append(risks, fmt.Sprintf("Contains a link, address or number: %q", found))
		}
	}
	return risks, leaked, nil
}
