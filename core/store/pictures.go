package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Serajian/kandoo/core"
	"github.com/minio/minio-go/v7"
)

// pictures is the folder for the avatars of the user, and the bucket where a
// service has none that all channels share.
const pictures = "kandoo-pictures"

func (b base) pictures(context.Context) (string, error) { return b.Bucket, nil }

func (g garage) pictures(ctx context.Context) (string, error) {
	own, err := g.ownKey(ctx)
	if err != nil {
		return "", err
	}
	var bucket struct {
		ID string `json:"id"`
	}
	if err := g.call(ctx, http.MethodGet, "GetBucketInfo", url.Values{"globalAlias": {pictures}}, nil, &bucket); gone(err) != nil {
		return "", err
	}
	if bucket.ID == "" {
		if err := g.call(ctx, http.MethodPost, "CreateBucket", nil, map[string]string{"globalAlias": pictures}, &bucket); err != nil {
			return "", err
		}
	}
	// Every time, in case the last try ended between the two.
	return pictures, g.call(ctx, http.MethodPost, "AllowBucketKey", nil, map[string]any{"bucketId": bucket.ID, "accessKeyId": own.ID,
		"permissions": map[string]bool{"read": true, "write": true, "owner": false}}, nil)
}

func (r r2) pictures(ctx context.Context) (string, error) {
	var bucket struct {
		Name string `json:"name"`
	}
	if err := r.call(ctx, http.MethodGet, "/r2/buckets/"+pictures, nil, &bucket); gone(err) != nil {
		return "", err
	}
	if bucket.Name != "" {
		return pictures, nil
	}
	return pictures, r.call(ctx, http.MethodPost, "/r2/buckets", map[string]string{"name": pictures}, nil)
}

// album opens the place for pictures in a space.
func (m *Manager) album(ctx context.Context, storeID string) (*minio.Client, string, error) {
	_, p, err := m.open(ctx, storeID)
	if err != nil {
		return nil, "", err
	}
	bucket, err := p.pictures(ctx)
	if err != nil {
		return nil, "", err
	}
	c, err := p.owner(ctx)
	return c, bucket, err
}

// PutPicture keeps a picture in a space of the user, sealed for the user alone,
// and returns where it lies.
func (m *Manager) PutPicture(ctx context.Context, storeID, picture string) (string, error) {
	me := m.core.Identity()
	id := strings.ToLower(rand.Text())
	body, err := json.Marshal(picture)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := seal(&b, me, core.Peer{ID: me.ID(), BoxKey: me.BoxKey()}, core.Outgoing{Envelope: core.Envelope{ID: id, Kind: "picture", Body: body}}); err != nil {
		return "", err
	}
	c, bucket, err := m.album(ctx, storeID)
	if err != nil {
		return "", err
	}
	if _, err := c.PutObject(ctx, bucket, key(pictures, id), &b, int64(b.Len()), minio.PutObjectOptions{ContentType: "application/octet-stream"}); err != nil {
		return "", err
	}
	return storeID + "/" + id, nil
}

// Picture reads what PutPicture has written.
func (m *Manager) Picture(ctx context.Context, at string) (picture string, err error) {
	storeID, id, ok := strings.Cut(at, "/")
	if !ok {
		return "", fmt.Errorf("picture: %w", core.ErrNotFound)
	}
	c, bucket, err := m.album(ctx, storeID)
	if err != nil {
		return "", err
	}
	obj, err := c.GetObject(ctx, bucket, key(pictures, id), minio.GetObjectOptions{})
	if err != nil {
		return "", err
	}
	defer obj.Close()
	me := m.core.Identity()
	e, _, err := unseal(obj, me, me.ID())
	if err != nil {
		return "", err
	}
	return picture, json.Unmarshal(e.Body, &picture)
}

// DropPicture deletes a picture that is no longer used.
func (m *Manager) DropPicture(ctx context.Context, at string) error {
	storeID, id, ok := strings.Cut(at, "/")
	if !ok {
		return nil
	}
	c, bucket, err := m.album(ctx, storeID)
	if err != nil {
		return err
	}
	return c.RemoveObject(ctx, bucket, key(pictures, id), minio.RemoveObjectOptions{})
}
