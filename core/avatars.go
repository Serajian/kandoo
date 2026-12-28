package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // the formats an avatar may have
	_ "image/png"
	"regexp"
	"strings"
)

// An avatar is "" for the one Kandoo gives by itself, mark:NAME for one of its
// drawings, or a small picture that is part of the data. The large picture
// lies in a space of the user, and Photo says where.

const (
	maxAvatar     = 32 << 10 // characters
	maxAvatarSide = 256      // pixels: a tiny file can claim to be huge
)

var (
	avatarMark    = regexp.MustCompile(`^mark:[a-z]{1,20}$`)
	avatarPicture = regexp.MustCompile(`^data:image/(?:jpeg|png);base64,`)
	avatarTables  = []string{"workspace", "project", "role"}
)

// Marks are the drawings to choose from. ui/marks.js draws them.
var Marks = []string{"globe", "store", "code", "palette", "phone", "database", "server", "flask", "rocket", "robot",
	"book", "shield", "chart", "chat", "cloud", "bolt", "cart", "star"}

func validAvatar(s string) bool {
	if s == "" || avatarMark.MatchString(s) {
		return true
	}
	if len(s) > maxAvatar || !avatarPicture.MatchString(s) {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(s[strings.IndexByte(s, ',')+1:])
	if err != nil {
		return false
	}
	p, _, err := image.DecodeConfig(bytes.NewReader(raw))
	return err == nil && p.Width <= maxAvatarSide && p.Height <= maxAvatarSide
}

// tidy drops an avatar of a peer that is none. The rest of what they sent is
// still good.
func (r *Remote) tidy() {
	if !validAvatar(r.Avatar) {
		r.Avatar = ""
	}
}

// SetAvatar changes the picture of a workspace, project or role of this device,
// and returns where the large picture was that it had before.
func (c *Core) SetAvatar(ctx context.Context, id, avatar, photo string) (old string, err error) {
	if !validAvatar(avatar) {
		return "", fmt.Errorf("avatar: %w", ErrInvalid)
	}
	err = c.inTx(ctx, func(tx *sql.Tx) error {
		for _, table := range avatarTables {
			err := tx.QueryRowContext(ctx, `SELECT photo FROM `+table+` WHERE id = ? AND device_id = ''`, id).Scan(&old)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET avatar = ?, photo = ? WHERE id = ?`, avatar, photo, id); err != nil {
				return err
			}
			if table == "role" {
				return c.tellCard(ctx, tx, id)
			}
			return nil
		}
		return fmt.Errorf("avatar of %s: %w", id, ErrNotFound)
	})
	return old, err
}

// Photos lists the large pictures that lie in a space.
func (c *Core) Photos(ctx context.Context, storeID string) ([]string, error) {
	return list(ctx, c.db, scanString, `SELECT photo FROM (SELECT photo FROM workspace UNION SELECT photo FROM project UNION SELECT photo FROM role)
		WHERE substr(photo, 1, length(?1) + 1) = ?1 || '/'`, storeID)
}

// forgetPhotos is for a space that goes. The small pictures stay.
func forgetPhotos(ctx context.Context, tx *sql.Tx, storeID string) error {
	for _, table := range avatarTables {
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET photo = '' WHERE substr(photo, 1, length(?1) + 1) = ?1 || '/'`, storeID); err != nil {
			return err
		}
	}
	return nil
}
