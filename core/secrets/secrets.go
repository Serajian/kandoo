// Package secrets keeps keys and tokens in the keychain of the system.
package secrets

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Serajian/kandoo/core"
	"github.com/zalando/go-keyring"
)

// Keychain is the store of the real app. Service separates the test mode from
// the real data.
type Keychain struct{ Service string }

func (k Keychain) Get(name string) (string, error) {
	v, err := keyring.Get(k.Service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", fmt.Errorf("secret %s: %w", name, core.ErrNotFound)
	}
	return v, err
}

func (k Keychain) Set(name, value string) error { return keyring.Set(k.Service, name, value) }

func (k Keychain) Delete(name string) error {
	if err := keyring.Delete(k.Service, name); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

// Memory forgets everything with the process.
type Memory struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *Memory) Get(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[name]
	if !ok {
		return "", fmt.Errorf("secret %s: %w", name, core.ErrNotFound)
	}
	return v, nil
}

func (s *Memory) Set(name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]string{}
	}
	s.m[name] = value
	return nil
}

func (s *Memory) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, name)
	return nil
}
