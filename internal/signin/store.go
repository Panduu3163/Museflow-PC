package signin

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"os"

	"github.com/egoist/mygo"

	"museflow/internal/fsutil"
)

// ErrNone means nobody is signed in.
var ErrNone = errors.New("not signed in")

// Keys keeps small secrets in the system's credential store.
type Keys interface {
	Get(name string) ([]byte, error)
	Set(name string, value []byte) error
	Delete(name string) error
}

// Store keeps the session in a file encrypted with a key that only the
// Windows user's Credential Manager holds. The cookie itself is too long for
// the Credential Manager.
type Store struct {
	Path string
	Keys Keys
	// Name of the key in the credential store.
	Name string
}

var sealed = []byte("museflow-session-1\n")

// Service is the name the keys are filed under in the credential store. A copy
// with a name of its own sets it, so as not to share them.
var Service = "MuseFlow"

// NewStore keeps the session at path, with the key in the credential store.
func NewStore(path string) *Store {
	return &Store{Path: path, Keys: mygo.Secrets.Service(Service), Name: "session-key"}
}

func (s *Store) cipher(create bool) (cipher.AEAD, error) {
	key, err := s.Keys.Get(s.Name)
	if create && (errors.Is(err, mygo.ErrSecretNotFound) || err == nil && len(key) != 32) {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
		err = s.Keys.Set(s.Name, key)
	}
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Save encrypts the cookie to disk. It is never written readably.
func (s *Store) Save(value string) error {
	gcm, err := s.cipher(true)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	data := append(append([]byte{}, sealed...), nonce...)
	return fsutil.WriteFileAtomic(s.Path, gcm.Seal(data, nonce, []byte(value), sealed))
}

// Load returns the saved cookie, or ErrNone.
func (s *Store) Load() (string, error) {
	f, err := os.Open(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNone
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return "", err
	}
	rest, ok := bytes.CutPrefix(data, sealed)
	gcm, err := s.cipher(false)
	if err != nil {
		// The file is here but its key is not: another copy's, or the
		// credential was removed. To the listener nothing is saved.
		if errors.Is(err, mygo.ErrSecretNotFound) {
			return "", ErrNone
		}
		return "", err
	}
	if !ok || len(rest) < gcm.NonceSize() {
		return "", errors.New("the saved session is damaged; sign in again")
	}
	value, err := gcm.Open(nil, rest[:gcm.NonceSize()], rest[gcm.NonceSize():], sealed)
	if err != nil {
		return "", errors.New("the saved session cannot be opened; sign in again")
	}
	return string(value), nil
}

// Delete forgets the session and its key.
func (s *Store) Delete() error {
	err := os.Remove(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if keyErr := s.Keys.Delete(s.Name); keyErr != nil && !errors.Is(keyErr, mygo.ErrSecretNotFound) && err == nil {
		err = keyErr
	}
	return err
}
