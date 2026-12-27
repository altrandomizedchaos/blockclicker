package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

// Pictures and sounds the person adds are stored once, named after their contents.
var assetRe = regexp.MustCompile(`^[0-9a-f]{20}\.(png|jpg|gif|webp|bmp|mp3|wav|ogg|m4a|flac)$`)

const maxAsset = 60 << 20

func (s *Store) assetPath(id string) (string, error) {
	if !assetRe.MatchString(id) {
		return "", errors.New("unknown file")
	}
	return filepath.Join(s.dir, "files", id), nil
}

func (s *Store) AddAsset(b []byte, ext string) (string, error) {
	if len(b) == 0 {
		return "", errors.New("that file is empty")
	}
	sum := sha256.Sum256(b)
	id := hex.EncodeToString(sum[:10]) + "." + ext
	p, err := s.assetPath(id)
	if err != nil {
		return "", errors.New("that kind of file isn't supported")
	}
	if _, err := os.Stat(p); err == nil {
		return id, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return "", err
	}
	return id, os.Rename(tmp, p)
}

func (s *Store) Asset(id string) ([]byte, error) {
	p, err := s.assetPath(id)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}
