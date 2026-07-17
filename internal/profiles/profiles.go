package profiles

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/zalando/go-keyring"
)

// keyringService identifies yoke's entries in the OS keychain
// (macOS Keychain, Windows Credential Manager, libsecret on Linux).
const keyringService = "nl.devnomads.yoke"

// Profile holds the connection settings for one endpoint + bucket.
// The secret key is never stored in the config file; it lives in the
// OS keychain under the profile's ID.
type Profile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Endpoint  string `json:"endpoint"`
	AccessKey string `json:"accessKey"`
	Bucket    string `json:"bucket"`
	Region    string `json:"region"`
}

// Store persists profiles as JSON in the user's config directory.
type Store struct {
	path     string
	profiles []Profile
}

func NewStore() (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("locating config directory: %w", err)
	}
	s := &Store{path: filepath.Join(dir, "yoke", "profiles.json")}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.profiles = []Profile{}
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", s.path, err)
	}
	if err := json.Unmarshal(data, &s.profiles); err != nil {
		return fmt.Errorf("parsing %s: %w", s.path, err)
	}
	return nil
}

func (s *Store) persist() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.profiles, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}

func (s *Store) List() []Profile {
	return s.profiles
}

func (s *Store) Get(id string) (Profile, error) {
	for _, p := range s.profiles {
		if p.ID == id {
			return p, nil
		}
	}
	return Profile{}, fmt.Errorf("profile %q not found", id)
}

// Save creates or updates a profile. For new profiles a secret key is
// required; on update an empty secretKey keeps the stored one.
func (s *Store) Save(p Profile, secretKey string) (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Endpoint = strings.TrimSpace(p.Endpoint)
	p.AccessKey = strings.TrimSpace(p.AccessKey)
	p.Bucket = strings.TrimSpace(p.Bucket)
	p.Region = strings.TrimSpace(p.Region)
	secretKey = strings.TrimSpace(secretKey)

	if p.Name == "" || p.Endpoint == "" || p.AccessKey == "" || p.Bucket == "" {
		return Profile{}, errors.New("name, endpoint, access key and bucket are required")
	}
	if p.Region == "" {
		p.Region = "us-east-1"
	}

	isNew := p.ID == ""
	if isNew {
		if secretKey == "" {
			return Profile{}, errors.New("secret key is required")
		}
		p.ID = uuid.NewString()
		s.profiles = append(s.profiles, p)
	} else {
		found := false
		for i := range s.profiles {
			if s.profiles[i].ID == p.ID {
				s.profiles[i] = p
				found = true
				break
			}
		}
		if !found {
			return Profile{}, fmt.Errorf("profile %q not found", p.ID)
		}
	}

	if secretKey != "" {
		if err := keyring.Set(keyringService, p.ID, secretKey); err != nil {
			if isNew {
				s.profiles = s.profiles[:len(s.profiles)-1]
			}
			return Profile{}, fmt.Errorf("storing secret key in keychain: %w", err)
		}
	}

	if err := s.persist(); err != nil {
		return Profile{}, fmt.Errorf("saving profiles: %w", err)
	}
	return p, nil
}

func (s *Store) Delete(id string) error {
	for i := range s.profiles {
		if s.profiles[i].ID == id {
			s.profiles = append(s.profiles[:i], s.profiles[i+1:]...)
			// best effort: a missing keychain entry should not block deletion
			_ = keyring.Delete(keyringService, id)
			return s.persist()
		}
	}
	return fmt.Errorf("profile %q not found", id)
}

func (s *Store) Secret(id string) (string, error) {
	secret, err := keyring.Get(keyringService, id)
	if err != nil {
		return "", fmt.Errorf("reading secret key from keychain: %w", err)
	}
	return secret, nil
}
