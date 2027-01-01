package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png" // with jpeg, the formats an avatar may have
	"io"
	"regexp"
	"strings"

	"golang.org/x/image/draw"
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
			if avatar == "" { // somebody wants the one of Kandoo: no agent looks for a logo again
				if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, '1') ON CONFLICT (key) DO NOTHING`, noLogo+id); err != nil {
					return err
				}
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

const (
	noLogo    = "no_logo:"    // and the id
	logoAsked = "logo_asked:" // and the id of a role: there was a task for it, one is enough

	// ?1 is noLogo, r the role and p its project.
	roleWantsLogo    = `(r.avatar = '' AND NOT EXISTS (SELECT 1 FROM setting WHERE key = ?1 || r.id))`
	projectWantsLogo = `(p.avatar = '' AND p.device_id = '' AND NOT EXISTS (SELECT 1 FROM setting WHERE key = ?1 || p.id))`
)

// WantsLogo tells whether a role and its project have no picture yet, and
// nobody said that they need none.
func (c *Core) WantsLogo(ctx context.Context, roleID string) (role, project bool, err error) {
	err = c.db.QueryRowContext(ctx, `SELECT `+roleWantsLogo+`, `+projectWantsLogo+`
		FROM role r JOIN project p ON p.id = r.project_id WHERE r.id = ?2`, noLogo, roleID).Scan(&role, &project)
	return role, project, err
}

// logoless picks the roles with an agent here that WantsLogo is true of, and
// that never had a task for it.
const logoless = `FROM role r JOIN project p ON p.id = r.project_id
	WHERE r.device_id = '' AND NOT r.removed AND NOT r.person AND (r.claude OR r.codex)
	AND (` + roleWantsLogo + ` OR ` + projectWantsLogo + `)
	AND NOT EXISTS (SELECT 1 FROM setting WHERE key = ?2 || r.id)`

// Logoless are the ids of the roles whose agent can be asked for a logo.
func (c *Core) Logoless(ctx context.Context) ([]string, error) {
	return list(ctx, c.db, func(scan func(...any) error) (string, error) {
		var id string
		return id, scan(&id)
	}, `SELECT r.id `+logoless, noLogo, logoAsked)
}

// AskLogos puts a task for a logo on the board for each of these roles that is
// still without one. Nobody starts them but the user, or the line of the role.
func (c *Core) AskLogos(ctx context.Context, roles []string, title, body string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		for _, id := range roles {
			j := Job{RoleID: id, Manual: true, Title: title, Body: body, Checks: []Check{}, State: JobReady}
			err := tx.QueryRowContext(ctx, `SELECT r.project_id `+logoless+` AND r.id = ?3`, noLogo, logoAsked, id).Scan(&j.ProjectID)
			if errors.Is(err, sql.ErrNoRows) {
				continue // it got one meanwhile, or the button was pressed twice
			}
			if err != nil {
				return err
			}
			if err := c.insertJob(ctx, tx, &j, ""); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, '1')`, logoAsked+id); err != nil {
				return err
			}
		}
		return nil
	})
}

const (
	maxPictureFile   = 20 << 20
	maxPicturePixels = 40_000_000 // a small file can claim to be huge
)

// AgentPicture reads a picture from the folder of a role, for an agent. It
// comes back square, in the two sizes the app makes of what the user picks.
//
// shortcut: a photo that a camera only marked as turned stays on its side; read
// that mark when agents set photos and not only drawings.
func (c *Core) AgentPicture(ctx context.Context, roleID, path string) (small, large string, err error) {
	f, err := c.openInRole(ctx, roleID, path)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", "", err
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("not a file: %w", ErrInvalid)
	}
	if info.Size() > maxPictureFile {
		return "", "", fmt.Errorf("over %d MB: %w", maxPictureFile>>20, ErrInvalid)
	}
	size, _, err := image.DecodeConfig(f)
	if err != nil {
		return "", "", fmt.Errorf("want a PNG or JPEG picture, %w: %w", err, ErrInvalid)
	}
	if size.Width*size.Height > maxPicturePixels {
		return "", "", fmt.Errorf("%d by %d pixels is too large: %w", size.Width, size.Height, ErrInvalid)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", "", err
	}
	pic, _, err := image.Decode(io.LimitReader(f, maxPictureFile))
	if err != nil {
		return "", "", fmt.Errorf("want a PNG or JPEG picture, %w: %w", err, ErrInvalid)
	}
	if small, err = square(pic, 96); err != nil {
		return "", "", err
	}
	large, err = square(pic, 1024)
	return small, large, err
}

// square cuts the middle out of a picture, as square in ui/app.js does.
func square(pic image.Image, side int) (string, error) {
	b := pic.Bounds()
	n := min(b.Dx(), b.Dy())
	side = min(side, n)
	from := image.Rect(0, 0, n, n).Add(b.Min).Add(image.Pt((b.Dx()-n)/2, (b.Dy()-n)/2))
	to := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(to, to.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(to, to.Bounds(), pic, from, draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, to, &jpeg.Options{Quality: 88}); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

// Photos lists the large pictures that lie in a space.
func (c *Core) Photos(ctx context.Context, storeID string) ([]string, error) {
	return list(ctx, c.db, scanString, `SELECT photo FROM (SELECT photo FROM workspace UNION SELECT photo FROM project UNION SELECT photo FROM role)
		WHERE substr(photo, 1, length(?1) + 1) = ?1 || '/'`, storeID)
}

// MovePhoto notes that a large picture lies somewhere else now, "" for nowhere.
func (c *Core) MovePhoto(ctx context.Context, from, to string) error {
	return c.inTx(ctx, func(tx *sql.Tx) error {
		for _, table := range avatarTables {
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET photo = ? WHERE photo = ?`, to, from); err != nil {
				return err
			}
		}
		return nil
	})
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
