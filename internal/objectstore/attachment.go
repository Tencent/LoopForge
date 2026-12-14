package objectstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strconv"

	"agentflow/internal/domain"
)

// A private sidecar stays on the shared assistant volume. HTTP responses only
// serialize AssistantAttachment, never a locator or the storage credentials.
type Attachment struct {
	domain.AssistantAttachment
	ProjectID    string `json:"projectId"`
	Token        string `json:"objectToken,omitempty"`
	Digest       string `json:"objectSHA256,omitempty"`
	RetiredToken string `json:"retiredObjectToken,omitempty"`
}

func ValidID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
func attachmentKey(owner int64, id string) string {
	return Identity("attachments", strconv.FormatInt(owner, 10), id)
}

func ReadMetadata(root *os.Root, id string) (Attachment, error) {
	var a Attachment
	if !ValidID(id) {
		return a, os.ErrNotExist
	}
	data, err := root.ReadFile(id + ".json")
	if err != nil {
		return a, err
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return a, err
	}
	if a.ID != "" && a.ID != id {
		return Attachment{}, ErrIntegrity
	}
	return a, nil
}

func putFile(root *os.Root, name string, data []byte) error {
	temp := ".upload-" + rand.Text()
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closer := f.Close()
	if err != nil {
		return err
	}
	if closer != nil {
		return closer
	}
	return root.Rename(temp, name)
}

func saveMetadata(root *os.Root, a Attachment) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return putFile(root, a.ID+".json", raw)
}

// SaveAttachment is used by uploads, assistant reply files and fork copies.
// Never inherit the source object's token when copying a file.
func SaveAttachment(ctx context.Context, dir string, owner int64, a Attachment, data []byte) error {
	if !ValidID(a.ID) || owner <= 0 {
		return os.ErrInvalid
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	s, err := Configured()
	if err != nil {
		return err
	}
	a.Size = int64(len(data))
	a.Token = ""
	a.RetiredToken = ""
	a.Digest = ""
	if s.Eligible(a.Size) {
		return publish(ctx, root, owner, a, data, s)
	}
	if err := putFile(root, a.ID+".bin", data); err != nil {
		return err
	}
	if err := saveMetadata(root, a); err != nil {
		_ = root.Remove(a.ID + ".bin")
		return err
	}
	return nil
}

func publish(ctx context.Context, root *os.Root, owner int64, a Attachment, data []byte, s *Store) error {
	a.Token = s.NewToken()
	a.Digest = Digest(data)
	key := attachmentKey(owner, a.ID)
	err := s.Upload(ctx, key, a.Token, data, a.Digest)
	if err == nil {
		err = saveMetadata(root, a)
	}
	if err != nil {
		_ = s.Delete(context.WithoutCancel(ctx), key, a.Token)
	}
	return err
}

// OpenAttachment returns a seekable file for the thumbnailer and Range
// support. Remote bytes are never exposed before verification. On supported
// server platforms the scratch file has no directory entry and dies on close.
func OpenAttachment(ctx context.Context, dir string, owner int64, a Attachment) (*os.File, error) {
	if !ValidID(a.ID) || owner <= 0 {
		return nil, os.ErrInvalid
	}
	if a.Token == "" {
		return os.OpenInRoot(dir, a.ID+".bin")
	}
	s, err := Required()
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp("", "lf-object-")
	if err != nil {
		return nil, err
	}
	if err = os.Remove(f.Name()); err != nil {
		f.Close()
		_ = os.Remove(f.Name())
		return nil, err
	}
	if err = s.VerifyTo(ctx, attachmentKey(owner, a.ID), a.Token, a.Size, a.Digest, f); err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// DeleteAttachment preserves the pointer on failure so the existing durable
// garbage collection queue can retry after a network or configuration outage.
func DeleteAttachment(ctx context.Context, dir string, owner int64, id string) (bool, error) {
	if owner <= 0 || !ValidID(id) {
		return false, os.ErrInvalid
	}
	root, err := os.OpenRoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer root.Close()
	a, err := ReadMetadata(root, id)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	for _, token := range []string{a.Token, a.RetiredToken} {
		if token == "" {
			continue
		}
		s, err := Required()
		if err != nil {
			return false, err
		}
		if err := s.Delete(ctx, attachmentKey(owner, id), token); err != nil {
			return false, err
		}
	}
	removed := false
	for _, name := range []string{id + ".bin", id + ".json"} {
		if err := root.Remove(name); err == nil {
			removed = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
	}
	return removed, nil
}

// Verify the durable local replacement immediately before retiring its
// remote copy. On retry the file can have disappeared or changed since the
// previous process wrote the sidecar. Never drop the last verified copy.
func (s *Store) verifyRestoredAttachment(ctx context.Context, root *os.Root, key string, a Attachment) error {
	name := a.ID + ".bin"
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != a.Size {
		return ErrIntegrity
	}
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, opened) {
		return ErrIntegrity
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, a.Size+1))
	if err != nil {
		return err
	}
	if n != a.Size {
		return ErrIntegrity
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if a.Digest == "" {
		// Earlier releases cleared the digest before deleting the object.
		if err := s.VerifyTo(ctx, key, a.RetiredToken, a.Size, digest, io.Discard); err != nil {
			return err
		}
		// Persist the recovered digest before the first successful delete.
		// A crash after it must not require reading an already removed object.
		a.Digest = digest
		return saveMetadata(root, a)
	}
	if digest != a.Digest {
		return ErrIntegrity
	}
	return nil
}

// TransferAttachment is an offline operator action on one owner's file. The
// original is retained until the replacement has been verified and published.
func TransferAttachment(ctx context.Context, dir string, owner int64, id, action string, apply bool) (int64, error) {
	if owner <= 0 || !ValidID(id) {
		return 0, os.ErrInvalid
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	a, err := ReadMetadata(root, id)
	if err != nil {
		return 0, err
	}
	if a.ID != id || a.Size < 1 || a.Size > MaxBytes {
		return 0, ErrIntegrity
	}
	s, err := Required()
	if err != nil {
		return 0, err
	}
	key := attachmentKey(owner, id)
	switch action {
	case "migrate":
		if a.Token != "" || a.RetiredToken != "" || !s.Eligible(a.Size) {
			return 0, os.ErrInvalid
		}
		if !apply {
			return a.Size, nil
		}
		f, err := root.Open(id + ".bin")
		if err != nil {
			return 0, err
		}
		data, err := io.ReadAll(io.LimitReader(f, a.Size+1))
		f.Close()
		if err != nil {
			return 0, err
		}
		if int64(len(data)) != a.Size {
			return 0, ErrIntegrity
		}
		if err := publish(ctx, root, owner, a, data, s); err != nil {
			return 0, err
		}
		return a.Size, root.Remove(id + ".bin")
	case "verify":
		if a.Token == "" {
			return 0, os.ErrInvalid
		}
		return a.Size, s.VerifyTo(ctx, key, a.Token, a.Size, a.Digest, io.Discard)
	case "restore":
		// The local file becomes authoritative first. An interrupted or denied
		// remote delete retains the old locator for a subsequent restore retry.
		finish := func() (int64, error) {
			if err := s.verifyRestoredAttachment(ctx, root, key, a); err != nil {
				return 0, err
			}
			if err := s.Delete(ctx, key, a.RetiredToken); err != nil {
				return 0, err
			}
			a.RetiredToken, a.Digest = "", ""
			return a.Size, saveMetadata(root, a)
		}
		if a.Token == "" && a.RetiredToken != "" {
			if !apply {
				return a.Size, nil
			}
			return finish()
		}
		if a.Token == "" {
			return 0, os.ErrInvalid
		}
		if !apply {
			return a.Size, nil
		}
		data, err := s.Bytes(ctx, key, a.Token, a.Size, a.Digest)
		if err != nil {
			return 0, err
		}
		if err := putFile(root, id+".bin", data); err != nil {
			return 0, err
		}
		a.RetiredToken = a.Token
		a.Token = ""
		if err := saveMetadata(root, a); err != nil {
			return 0, err
		}
		return finish()
	default:
		return 0, os.ErrInvalid
	}
}
