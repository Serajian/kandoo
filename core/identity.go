package core

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"filippo.io/age"
)

// Identity is the key pair of a person. Every device of theirs holds the same
// one; the public signing key is their id for everybody else.
type Identity struct {
	Sign ed25519.PrivateKey
	Box  *age.X25519Identity
}

func (id Identity) ID() string {
	return base64.RawURLEncoding.EncodeToString(id.Sign.Public().(ed25519.PublicKey))
}

func (id Identity) BoxKey() string { return id.Box.Recipient().String() }

// Export and ParseIdentity move an identity to another device or a backup.
func (id Identity) Export() string {
	return base64.RawURLEncoding.EncodeToString(id.Sign.Seed()) + "." + id.Box.String()
}

func ParseIdentity(s string) (Identity, error) {
	seed, box, ok := strings.Cut(s, ".")
	if !ok {
		return Identity{}, fmt.Errorf("identity key: %w", ErrInvalid)
	}
	raw, err := base64.RawURLEncoding.DecodeString(seed)
	if err != nil || len(raw) != ed25519.SeedSize {
		return Identity{}, fmt.Errorf("signing key: %w", ErrInvalid)
	}
	b, err := age.ParseX25519Identity(box)
	if err != nil {
		return Identity{}, fmt.Errorf("encryption key: %w", ErrInvalid)
	}
	return Identity{Sign: ed25519.NewKeyFromSeed(raw), Box: b}, nil
}

func NewIdentity() (Identity, error) {
	_, sign, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return Identity{}, err
	}
	box, err := age.GenerateX25519Identity()
	return Identity{Sign: sign, Box: box}, err
}

// PublicKey reads the signing key out of a person's id.
func PublicKey(id string) (ed25519.PublicKey, error) {
	raw, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("public key: %w", ErrInvalid)
	}
	return raw, nil
}

const identitySecret = "identity"

func (c *Core) Identity() Identity {
	c.mu.Lock()
	defer c.mu.Unlock()
	return *c.identity
}

func (c *Core) loadIdentity() error {
	s, err := c.secrets.Get(identitySecret)
	if errors.Is(err, ErrNotFound) {
		id, err := NewIdentity()
		if err != nil {
			return fmt.Errorf("create identity: %w", err)
		}
		return c.SetIdentity(id)
	}
	if err != nil {
		return fmt.Errorf("read identity: %w", err)
	}
	id, err := ParseIdentity(s)
	if err != nil {
		return err
	}
	c.identity = &id
	return nil
}

func (c *Core) SetIdentity(id Identity) error {
	if err := c.secrets.Set(identitySecret, id.Export()); err != nil {
		return fmt.Errorf("keep identity: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.identity = &id
	return nil
}

func toJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only our own plain structs come here
	}
	return string(b)
}

func fromJSON(s string, v any) error { return json.Unmarshal([]byte(s), v) }
