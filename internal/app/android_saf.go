package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/local"
)

// androidSAFStore adapts NSGo directories to the music catalog. Existing
// catalog entries retain their tree URL and provider document ID.
type androidSAFStore struct {
	cx   *core.Scope
	ctx  context.Context
	post func(func())

	mu      sync.Mutex
	folders map[string]safFolder
}

type safFolder struct {
	dir   core.Directory
	paths map[string]string // provider document ID to slash-separated path
}

func newAndroidSAFStore(cx *core.Scope, post func(func())) *androidSAFStore {
	if cx == nil || cx.Env().OS() != core.OSAndroid {
		return nil
	}
	return &androidSAFStore{cx: cx, ctx: cx.Context(), post: post, folders: map[string]safFolder{}}
}

func (s *androidSAFStore) reopen(ctx context.Context, token string) (core.Directory, error) {
	if err := ctx.Err(); err != nil {
		return core.Directory{}, err
	}
	type result struct {
		dir core.Directory
		err error
	}
	done := make(chan result, 1)
	s.post(func() {
		if s.cx.Disposed() {
			done <- result{err: context.Canceled}
			return
		}
		s.cx.OpenDirectory(token, func(dir core.Directory, err error) {
			done <- result{dir: dir, err: err}
		})
	})
	select {
	case reply := <-done:
		return reply.dir, wrapSAFError(reply.err)
	case <-ctx.Done():
		return core.Directory{}, ctx.Err()
	case <-s.ctx.Done():
		return core.Directory{}, s.ctx.Err()
	}
}

func (s *androidSAFStore) Walk(ctx context.Context, token string) ([]local.TreeEntry, error) {
	dir, err := s.reopen(ctx, token)
	if err != nil {
		if errors.Is(err, local.ErrPermissionLost) {
			s.mu.Lock()
			delete(s.folders, token)
			s.mu.Unlock()
		}
		return nil, err
	}
	if dir.FS == nil {
		return nil, core.Unavailable("Android did not return a document filesystem")
	}
	folder := safFolder{dir: dir, paths: map[string]string{}}
	var files []local.TreeEntry
	err = fs.WalkDir(dir.FS, ".", func(rel string, item fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if strings.HasPrefix(path.Base(rel), ".") {
			if item.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if item.IsDir() {
			return nil
		}
		info, err := item.Info()
		if err != nil {
			return err
		}
		uri, err := dir.MediaURI(rel)
		if err != nil {
			return err
		}
		id, err := safDocumentID(uri)
		if err != nil {
			return err
		}
		var mod int64
		if !info.ModTime().IsZero() {
			mod = info.ModTime().UnixNano()
		}
		files = append(files, local.TreeEntry{RelPath: rel, DocID: id, DocURI: uri, Size: info.Size(), Mod: mod})
		folder.paths[id] = rel
		return nil
	})
	if err != nil {
		return nil, wrapSAFError(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.folders[token] = folder
	return files, nil
}

// safDocumentID preserves the provider IDs already recorded in the catalog.
// EscapedPath keeps encoded slashes in the document ID until it is separated.
func safDocumentID(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err == nil && u.Scheme == "content" {
		_, encoded, ok := strings.Cut(u.EscapedPath(), "/document/")
		if ok && encoded != "" {
			return url.PathUnescape(encoded)
		}
	}
	return "", fmt.Errorf("invalid Android document URI %q", uri)
}

func (s *androidSAFStore) resolve(ctx context.Context, token, id string) (core.Directory, string, error) {
	if err := ctx.Err(); err != nil {
		return core.Directory{}, "", err
	}
	s.mu.Lock()
	folder, cached := s.folders[token]
	s.mu.Unlock()
	if !cached {
		if _, err := s.Walk(ctx, token); err != nil {
			return core.Directory{}, "", err
		}
		s.mu.Lock()
		folder = s.folders[token]
		s.mu.Unlock()
	}
	rel, ok := folder.paths[id]
	if !ok {
		return core.Directory{}, "", fs.ErrNotExist
	}
	return folder.dir, rel, nil
}

func (s *androidSAFStore) Open(ctx context.Context, token, id string, size int64) (local.TreeReader, error) {
	dir, rel, err := s.resolve(ctx, token, id)
	if err != nil {
		return nil, err
	}
	file, err := dir.Open(rel)
	if err != nil {
		return nil, wrapSAFError(err)
	}
	reader, ok := file.(local.TreeReader)
	if !ok {
		_ = file.Close()
		return nil, core.Unavailable("Android document does not support random-access reads")
	}
	if info, err := file.Stat(); err == nil && info.Size() > 0 {
		size = info.Size()
	}
	if size <= 0 {
		size = -1
	}
	// Keep the existing cache for tag readers' small unaligned reads.
	return local.NewBlockReader(size, func(offset int64, length int) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data := make([]byte, length)
		n, err := reader.ReadAt(data, offset)
		return data[:n], wrapSAFError(err)
	}, reader.Close), nil
}

func (s *androidSAFStore) ReadFile(ctx context.Context, token, id string, maxBytes int64) ([]byte, error) {
	reader, err := s.Open(ctx, token, id, -1)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("document exceeds its %d byte limit", maxBytes)
	}
	return data, nil
}

func (s *androidSAFStore) Stat(ctx context.Context, token, id string) (int64, bool) {
	dir, rel, err := s.resolve(ctx, token, id)
	if err != nil {
		return 0, false
	}
	info, err := dir.Stat(rel)
	if err != nil {
		return 0, false
	}
	return info.Size(), !info.IsDir()
}

func (s *androidSAFStore) Release(token string) {
	s.mu.Lock()
	delete(s.folders, token)
	s.mu.Unlock()
	s.post(func() { s.cx.ReleaseDirectory(token, nil) })
}

func wrapSAFError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, fs.ErrPermission),
		err.Error() == "directory grant is no longer held",
		err.Error() == "directory is no longer accessible":
		return fmt.Errorf("%w: %v", local.ErrPermissionLost, err)
	default:
		return err
	}
}

var _ local.TreeStore = (*androidSAFStore)(nil)
