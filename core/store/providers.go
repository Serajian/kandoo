package store

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Serajian/kandoo/core"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/minio/minio-go/v7/pkg/signer"
	"github.com/secure-io/sio-go"
	"golang.org/x/crypto/argon2"
)

// provider knows how one service makes a key that can only write to one place.
type provider interface {
	// grant makes a place with a new name and a key for a peer.
	grant(ctx context.Context) (core.Place, core.Access, error)
	// shut deletes the key alone: what lies in the place can still be read.
	shut(ctx context.Context, p core.Place) error
	// revoke deletes the key, and the place when it was made for it alone.
	revoke(ctx context.Context, p core.Place) error
	// pictures is the bucket where the user keeps their own pictures.
	pictures(ctx context.Context) (bucket string, err error)
	// owner is the user's own access to all places.
	owner(ctx context.Context) (*minio.Client, error)
}

var web = &http.Client{Timeout: 30 * time.Second}

func providerOf(s core.Store, secret string) (provider, error) {
	b := base{s, secret}
	switch s.Kind {
	case "s3":
		return awsS3{b, "https://iam.amazonaws.com/"}, nil
	case "r2":
		return r2{b, "https://api.cloudflare.com/client/v4"}, nil
	case "b2":
		return b2{b, "https://api.backblazeb2.com"}, nil
	case "minio":
		return minIO{b}, nil
	case "garage":
		return garage{b}, nil
	}
	return nil, fmt.Errorf("unknown kind of space %q: %w", s.Kind, core.ErrInvalid)
}

type base struct {
	core.Store
	secret string
}

// newName fits the rules of buckets, prefixes and users of all services.
func newName() string { return "kandoo-" + strings.ToLower(rand.Text()[:20]) }

func client(endpoint, region, keyID, secret string) (*minio.Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("address %q: %w", endpoint, core.ErrInvalid)
	}
	return minio.New(u.Host, &minio.Options{Creds: credentials.NewStaticV4(keyID, secret, ""), Secure: u.Scheme == "https", Region: region})
}

func writeOnly(bucket, prefix string) string {
	return fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["s3:PutObject"],"Resource":["arn:aws:s3:::%s/%s/*"]}]}`, bucket, prefix)
}

// call sends JSON and reads JSON, and turns any other status into an error.
func call(ctx context.Context, method, address, auth string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Type", "application/json")
	raw, err := do(req)
	if err != nil || out == nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("answer of %s: %w", req.URL.Host, err)
	}
	return nil
}

type statusError struct {
	host   string
	status int
	text   string
}

func (e statusError) Error() string { return fmt.Sprintf("%s: %d %s", e.host, e.status, e.text) }

func do(req *http.Request) ([]byte, error) {
	resp, err := web.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, statusError{req.URL.Host, resp.StatusCode, string(raw[:min(len(raw), 300)])}
	}
	return raw, nil
}

// gone lets a second try of a revoke pass over what the first one deleted.
func gone(err error) error {
	if e, ok := errors.AsType[statusError](err); ok && e.status == http.StatusNotFound {
		return nil
	}
	return err
}

// awsS3 makes one IAM user for each peer.
type awsS3 struct {
	base
	iam string
}

var awsRegion = regexp.MustCompile(`s3[.-]([a-z0-9-]+)\.amazonaws\.com`)

func (a awsS3) region() string {
	if m := awsRegion.FindStringSubmatch(a.Endpoint); m != nil {
		return m[1]
	}
	return "us-east-1"
}

func (a awsS3) endpoint() string { return "https://s3." + a.region() + ".amazonaws.com" }

func (a awsS3) owner(context.Context) (*minio.Client, error) {
	return client(a.endpoint(), a.region(), a.KeyID, a.secret)
}

func (a awsS3) grant(ctx context.Context) (core.Place, core.Access, error) {
	name := newName()
	p := core.Place{Bucket: a.Bucket, Prefix: name}
	fail := func(err error) (core.Place, core.Access, error) {
		return p, core.Access{}, errors.Join(err, a.revoke(context.WithoutCancel(ctx), p))
	}
	if _, err := a.call(ctx, url.Values{"Action": {"CreateUser"}, "UserName": {name}}); err != nil {
		return p, core.Access{}, err
	}
	if _, err := a.call(ctx, url.Values{"Action": {"PutUserPolicy"}, "UserName": {name}, "PolicyName": {"kandoo"}, "PolicyDocument": {writeOnly(a.Bucket, name)}}); err != nil {
		return fail(err)
	}
	raw, err := a.call(ctx, url.Values{"Action": {"CreateAccessKey"}, "UserName": {name}})
	if err != nil {
		return fail(err)
	}
	var key struct {
		ID     string `xml:"CreateAccessKeyResult>AccessKey>AccessKeyId"`
		Secret string `xml:"CreateAccessKeyResult>AccessKey>SecretAccessKey"`
	}
	if err := xml.Unmarshal(raw, &key); err != nil || key.ID == "" {
		return fail(fmt.Errorf("answer of IAM without a key: %w", err))
	}
	p.KeyID = key.ID
	return p, core.Access{Kind: a.Kind, Endpoint: a.endpoint(), Region: a.region(), Bucket: a.Bucket, Prefix: name, KeyID: key.ID, Secret: key.Secret}, nil
}

func (a awsS3) shut(ctx context.Context, p core.Place) error { return a.revoke(ctx, p) }

func (a awsS3) revoke(ctx context.Context, p core.Place) error {
	// The user carries the name of the prefix. IAM deletes it only when empty.
	if p.KeyID != "" {
		if _, err := a.call(ctx, url.Values{"Action": {"DeleteAccessKey"}, "UserName": {p.Prefix}, "AccessKeyId": {p.KeyID}}); gone(err) != nil {
			return err
		}
	}
	if _, err := a.call(ctx, url.Values{"Action": {"DeleteUserPolicy"}, "UserName": {p.Prefix}, "PolicyName": {"kandoo"}}); gone(err) != nil {
		return err
	}
	_, err := a.call(ctx, url.Values{"Action": {"DeleteUser"}, "UserName": {p.Prefix}})
	return gone(err)
}

func (a awsS3) call(ctx context.Context, form url.Values) ([]byte, error) {
	form.Set("Version", "2010-05-08")
	body := form.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.iam, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	signIAM(req, body, a.KeyID, a.secret, time.Now())
	return do(req)
}

// signIAM is AWS Signature Version 4 for a POST to the root of IAM. The signer
// of the S3 client only signs for S3.
func signIAM(req *http.Request, body, keyID, secret string, now time.Time) {
	const scopeEnd = "us-east-1/iam/aws4_request"
	at, day := now.UTC().Format("20060102T150405Z"), now.UTC().Format("20060102")
	hash := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	mac := func(key []byte, s string) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte(s))
		return h.Sum(nil)
	}
	req.Header.Set("X-Amz-Date", at)
	const signed = "content-type;host;x-amz-date"
	canonical := strings.Join([]string{"POST", "/", "", "content-type:" + req.Header.Get("Content-Type"), "host:" + req.URL.Host, "x-amz-date:" + at, "", signed, hash(body)}, "\n")
	key := []byte("AWS4" + secret)
	for _, part := range []string{day, "us-east-1", "iam", "aws4_request"} {
		key = mac(key, part)
	}
	sum := mac(key, strings.Join([]string{"AWS4-HMAC-SHA256", at, day + "/" + scopeEnd, hash(canonical)}, "\n"))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s/%s, SignedHeaders=%s, Signature=%x", keyID, day, scopeEnd, signed, sum))
}

// minIO makes one service account for each peer.
type minIO struct{ base }

func (m minIO) owner(context.Context) (*minio.Client, error) {
	return client(m.Endpoint, "", m.KeyID, m.secret)
}

func (m minIO) grant(ctx context.Context) (core.Place, core.Access, error) {
	name := newName()
	p := core.Place{Bucket: m.Bucket, Prefix: name, KeyID: rand.Text()[:20]}
	a := core.Access{Kind: m.Kind, Endpoint: m.Endpoint, Bucket: m.Bucket, Prefix: name, KeyID: p.KeyID, Secret: (rand.Text() + rand.Text())[:40]}
	own, err := m.owner(ctx)
	if err != nil {
		return p, a, err
	}
	// The peer may not ask for it.
	if a.Region, err = own.GetBucketLocation(ctx, m.Bucket); err != nil {
		return p, a, err
	}
	body, err := json.Marshal(map[string]any{"policy": json.RawMessage(writeOnly(m.Bucket, name)), "accessKey": a.KeyID, "secretKey": a.Secret, "name": "kandoo"})
	if err != nil {
		return p, a, err
	}
	if body, err = encryptAdmin(m.secret, body); err != nil {
		return p, a, err
	}
	return p, a, m.call(ctx, http.MethodPut, "add-service-account", nil, body)
}

func (m minIO) shut(ctx context.Context, p core.Place) error { return m.revoke(ctx, p) }

func (m minIO) revoke(ctx context.Context, p core.Place) error {
	return gone(m.call(ctx, http.MethodDelete, "delete-service-account", url.Values{"accessKey": {p.KeyID}}, nil))
}

func (m minIO) call(ctx context.Context, method, op string, query url.Values, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(m.Endpoint, "/")+"/minio/admin/v3/"+op+"?"+query.Encode(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	req.Header.Set("X-Amz-Content-Sha256", hex.EncodeToString(sum[:]))
	_, err = do(signer.SignV4(*req, m.KeyID, m.secret, "", ""))
	return err
}

// encryptAdmin wraps a request the way the admin API of MinIO wants it: salt,
// cipher id, nonce and the data, with a key derived from the secret key.
func encryptAdmin(password string, data []byte) ([]byte, error) {
	const argon2idAESGCM = 0
	salt := make([]byte, 32)
	rand.Read(salt)
	block, err := aes.NewCipher(argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	stream := sio.NewStream(gcm, sio.BufSize)
	nonce := make([]byte, stream.NonceSize())
	rand.Read(nonce)
	var out bytes.Buffer
	out.Write(salt)
	out.WriteByte(argon2idAESGCM)
	out.Write(nonce)
	w := stream.EncryptWriter(&out, nonce, nil)
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil { // writes the last part
		return nil, err
	}
	return out.Bytes(), nil
}

// b2 makes one application key for each peer.
type b2 struct {
	base
	api string
}

type b2Session struct {
	Account string `json:"accountId"`
	Token   string `json:"authorizationToken"`
	API     struct {
		Storage struct {
			URL string `json:"apiUrl"`
			S3  string `json:"s3ApiUrl"`
		} `json:"storageApi"`
	} `json:"apiInfo"`
}

func (b b2) login(ctx context.Context) (s b2Session, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.api+"/b2api/v4/b2_authorize_account", nil)
	if err != nil {
		return s, err
	}
	req.SetBasicAuth(b.KeyID, b.secret)
	raw, err := do(req)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(raw, &s); err != nil || s.API.Storage.S3 == "" {
		return s, fmt.Errorf("answer of Backblaze without an S3 address: %w", err)
	}
	return s, nil
}

func (s b2Session) region() string {
	return strings.TrimSuffix(strings.TrimPrefix(s.API.Storage.S3, "https://s3."), ".backblazeb2.com")
}

func (s b2Session) call(ctx context.Context, op string, in, out any) error {
	return call(ctx, http.MethodPost, s.API.Storage.URL+"/b2api/v4/"+op, s.Token, in, out)
}

func (b b2) owner(ctx context.Context) (*minio.Client, error) {
	s, err := b.login(ctx)
	if err != nil {
		return nil, err
	}
	return client(s.API.Storage.S3, s.region(), b.KeyID, b.secret)
}

func (b b2) grant(ctx context.Context) (core.Place, core.Access, error) {
	name := newName()
	p := core.Place{Bucket: b.Bucket, Prefix: name}
	s, err := b.login(ctx)
	if err != nil {
		return p, core.Access{}, err
	}
	var found struct {
		Buckets []struct {
			ID string `json:"bucketId"`
		} `json:"buckets"`
	}
	if err := s.call(ctx, "b2_list_buckets", map[string]any{"accountId": s.Account, "bucketName": b.Bucket}, &found); err != nil {
		return p, core.Access{}, err
	}
	if len(found.Buckets) != 1 {
		return p, core.Access{}, fmt.Errorf("bucket %s: %w", b.Bucket, core.ErrNotFound)
	}
	var key struct {
		ID     string `json:"applicationKeyId"`
		Secret string `json:"applicationKey"`
	}
	err = s.call(ctx, "b2_create_key", map[string]any{"accountId": s.Account, "capabilities": []string{"writeFiles"}, "keyName": name,
		"bucketIds": []string{found.Buckets[0].ID}, "namePrefix": name + "/"}, &key)
	p.KeyID = key.ID
	return p, core.Access{Kind: b.Kind, Endpoint: s.API.Storage.S3, Region: s.region(), Bucket: b.Bucket, Prefix: name, KeyID: key.ID, Secret: key.Secret}, err
}

func (b b2) shut(ctx context.Context, p core.Place) error { return b.revoke(ctx, p) }

func (b b2) revoke(ctx context.Context, p core.Place) error {
	s, err := b.login(ctx)
	if err != nil {
		return err
	}
	return gone(s.call(ctx, "b2_delete_key", map[string]string{"applicationKeyId": p.KeyID}, nil))
}

// garage has no rules for a part of a bucket, so each channel gets its own.
// The secret is a token of the admin API; the own key is made on the way.
type garage struct{ base }

const garageRegion = "garage"

func (g garage) call(ctx context.Context, method, op string, query url.Values, in, out any) error {
	return call(ctx, method, strings.TrimSuffix(g.Admin, "/")+"/v2/"+op+"?"+query.Encode(), "Bearer "+g.secret, in, out)
}

type garageKey struct {
	ID     string `json:"accessKeyId"`
	Secret string `json:"secretAccessKey"`
}

const garageOwner = "kandoo-owner"

// ownKey finds the key of this user, or makes it the first time.
func (g garage) ownKey(ctx context.Context) (k garageKey, err error) {
	var all []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := g.call(ctx, http.MethodGet, "ListKeys", nil, nil, &all); err != nil {
		return k, err
	}
	for _, one := range all {
		if one.Name == garageOwner {
			return k, g.call(ctx, http.MethodGet, "GetKeyInfo", url.Values{"id": {one.ID}, "showSecretKey": {"true"}}, nil, &k)
		}
	}
	return k, g.call(ctx, http.MethodPost, "CreateKey", nil, map[string]string{"name": garageOwner}, &k)
}

func (g garage) owner(ctx context.Context) (*minio.Client, error) {
	k, err := g.ownKey(ctx)
	if err != nil {
		return nil, err
	}
	return client(g.Endpoint, garageRegion, k.ID, k.Secret)
}

func (g garage) grant(ctx context.Context) (core.Place, core.Access, error) {
	p := core.Place{Bucket: newName()}
	own, err := g.ownKey(ctx)
	if err != nil {
		return p, core.Access{}, err
	}
	var bucket struct {
		ID string `json:"id"`
	}
	if err := g.call(ctx, http.MethodPost, "CreateBucket", nil, map[string]string{"globalAlias": p.Bucket}, &bucket); err != nil {
		return p, core.Access{}, err
	}
	fail := func(err error) (core.Place, core.Access, error) {
		return p, core.Access{}, errors.Join(err, g.revoke(context.WithoutCancel(ctx), p))
	}
	var key garageKey
	if err := g.call(ctx, http.MethodPost, "CreateKey", nil, map[string]string{"name": p.Bucket}, &key); err != nil {
		return fail(err)
	}
	p.KeyID = key.ID
	for id, read := range map[string]bool{own.ID: true, key.ID: false} {
		in := map[string]any{"bucketId": bucket.ID, "accessKeyId": id, "permissions": map[string]bool{"read": read, "write": true, "owner": false}}
		if err := g.call(ctx, http.MethodPost, "AllowBucketKey", nil, in, nil); err != nil {
			return fail(err)
		}
	}
	return p, core.Access{Kind: g.Kind, Endpoint: g.Endpoint, Region: garageRegion, Bucket: p.Bucket, KeyID: key.ID, Secret: key.Secret}, nil
}

func (g garage) shut(ctx context.Context, p core.Place) error {
	if p.KeyID == "" {
		return nil
	}
	return gone(g.call(ctx, http.MethodPost, "DeleteKey", url.Values{"id": {p.KeyID}}, nil, nil))
}

func (g garage) revoke(ctx context.Context, p core.Place) error {
	if err := g.shut(ctx, p); err != nil {
		return err
	}
	var bucket struct {
		ID string `json:"id"`
	}
	if err := g.call(ctx, http.MethodGet, "GetBucketInfo", url.Values{"globalAlias": {p.Bucket}}, nil, &bucket); err != nil {
		return gone(err)
	}
	return gone(g.call(ctx, http.MethodPost, "DeleteBucket", url.Values{"id": {bucket.ID}}, nil, nil))
}

// r2 has no lasting key for a part of a bucket, so each channel gets its own.
// The secret is an account token that may edit R2 and make tokens.
type r2 struct {
	base
	api string
}

func (r r2) account() (string, error) {
	u, err := url.Parse(r.Endpoint)
	if err != nil || !strings.HasSuffix(u.Host, ".r2.cloudflarestorage.com") {
		return "", fmt.Errorf("address of R2, like https://ACCOUNT.r2.cloudflarestorage.com: %w", core.ErrInvalid)
	}
	id, _, _ := strings.Cut(u.Host, ".")
	return id, nil
}

func (r r2) call(ctx context.Context, method, path string, in, out any) error {
	id, err := r.account()
	if err != nil {
		return err
	}
	var answer struct {
		Result json.RawMessage `json:"result"`
	}
	if err := call(ctx, method, r.api+"/accounts/"+id+path, "Bearer "+r.secret, in, &answer); err != nil || out == nil {
		return err
	}
	return json.Unmarshal(answer.Result, out)
}

// s3Key is how R2 turns a token into a key for S3.
func s3Key(token string) string { h := sha256.Sum256([]byte(token)); return hex.EncodeToString(h[:]) }

func (r r2) owner(ctx context.Context) (*minio.Client, error) {
	var me struct {
		ID string `json:"id"`
	}
	if err := r.call(ctx, http.MethodGet, "/tokens/verify", nil, &me); err != nil {
		return nil, err
	}
	return client(r.Endpoint, "auto", me.ID, s3Key(r.secret))
}

func (r r2) grant(ctx context.Context) (core.Place, core.Access, error) {
	p := core.Place{Bucket: newName()}
	account, err := r.account()
	if err != nil {
		return p, core.Access{}, err
	}
	var groups []struct{ ID, Name string }
	if err := r.call(ctx, http.MethodGet, "/tokens/permission_groups", nil, &groups); err != nil {
		return p, core.Access{}, err
	}
	var group string
	for _, g := range groups {
		if g.Name == "Workers R2 Storage Bucket Item Write" {
			group = g.ID
		}
	}
	if group == "" {
		return p, core.Access{}, errors.New("Cloudflare lists no right to write into one bucket")
	}
	if err := r.call(ctx, http.MethodPost, "/r2/buckets", map[string]string{"name": p.Bucket}, nil); err != nil {
		return p, core.Access{}, err
	}
	var token struct{ ID, Value string }
	err = r.call(ctx, http.MethodPost, "/tokens", map[string]any{"name": p.Bucket, "policies": []any{map[string]any{
		"effect": "allow", "permission_groups": []any{map[string]string{"id": group}},
		"resources": map[string]string{"com.cloudflare.edge.r2.bucket." + account + "_default_" + p.Bucket: "*"}}}}, &token)
	if err != nil {
		return p, core.Access{}, errors.Join(err, r.revoke(context.WithoutCancel(ctx), p))
	}
	p.KeyID = token.ID
	return p, core.Access{Kind: r.Kind, Endpoint: r.Endpoint, Region: "auto", Bucket: p.Bucket, KeyID: token.ID, Secret: s3Key(token.Value)}, nil
}

func (r r2) shut(ctx context.Context, p core.Place) error {
	if p.KeyID == "" {
		return nil
	}
	return gone(r.call(ctx, http.MethodDelete, "/tokens/"+url.PathEscape(p.KeyID), nil, nil))
}

func (r r2) revoke(ctx context.Context, p core.Place) error {
	if err := r.shut(ctx, p); err != nil {
		return err
	}
	return gone(r.call(ctx, http.MethodDelete, "/r2/buckets/"+p.Bucket, nil, nil))
}
