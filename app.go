package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"yoke/internal/profiles"
	"yoke/internal/s3"
	"yoke/internal/transfers"
)

// App is the Wails binding layer between the frontend and the
// profile store / S3 client / transfer queue.
type App struct {
	ctx       context.Context
	store     *profiles.Store
	client    *s3.Client
	transfers *transfers.Manager
	initErr   error
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.store, a.initErr = profiles.NewStore()
	a.transfers = transfers.NewManager(3, func(snap []transfers.View) {
		wruntime.EventsEmit(a.ctx, "transfers", snap)
	})
}

func (a *App) requireStore() error {
	if a.initErr != nil {
		return fmt.Errorf("profile store unavailable: %w", a.initErr)
	}
	if a.store == nil {
		return errors.New("profile store not initialised")
	}
	return nil
}

func (a *App) requireClient() (*s3.Client, error) {
	if a.client == nil {
		return nil, errors.New("not connected")
	}
	return a.client, nil
}

func (a *App) ListProfiles() ([]profiles.Profile, error) {
	if err := a.requireStore(); err != nil {
		return nil, err
	}
	return a.store.List(), nil
}

// SaveProfile creates or updates a profile. An empty secretKey on an
// existing profile keeps the stored secret.
func (a *App) SaveProfile(p profiles.Profile, secretKey string) (profiles.Profile, error) {
	if err := a.requireStore(); err != nil {
		return profiles.Profile{}, err
	}
	return a.store.Save(p, secretKey)
}

func (a *App) DeleteProfile(id string) error {
	if err := a.requireStore(); err != nil {
		return err
	}
	return a.store.Delete(id)
}

// Connect opens an S3 session for the given profile and verifies it
// by listing the bucket.
func (a *App) Connect(id string) error {
	if err := a.requireStore(); err != nil {
		return err
	}
	p, err := a.store.Get(id)
	if err != nil {
		return err
	}
	secret, err := a.store.Secret(id)
	if err != nil {
		return err
	}
	client, err := s3.Connect(s3.Config{
		Endpoint:  p.Endpoint,
		AccessKey: p.AccessKey,
		SecretKey: secret,
		Bucket:    p.Bucket,
		Region:    p.Region,
	})
	if err != nil {
		return err
	}
	a.client = client
	return nil
}

func (a *App) Disconnect() {
	a.transfers.Reset()
	a.client = nil
}

// List returns one page of the current bucket's listing under prefix.
func (a *App) List(prefix, token string) (s3.ListPage, error) {
	client, err := a.requireClient()
	if err != nil {
		return s3.ListPage{}, err
	}
	return client.List(prefix, token, 500)
}

// --- transfers ---

func (a *App) GetTransfers() []transfers.View {
	return a.transfers.Snapshot()
}

func (a *App) CancelTransfer(id string) {
	a.transfers.Cancel(id)
}

func (a *App) ClearFinishedTransfers() {
	a.transfers.ClearFinished()
}

// UploadFiles opens a file picker and queues the selection for
// upload under prefix.
func (a *App) UploadFiles(prefix string) error {
	if _, err := a.requireClient(); err != nil {
		return err
	}
	paths, err := wruntime.OpenMultipleFilesDialog(a.ctx, wruntime.OpenDialogOptions{
		Title: "Select files to upload",
	})
	if err != nil {
		return err
	}
	return a.UploadPaths(prefix, paths)
}

// UploadPaths queues local files or directories (recursed) for
// upload under prefix. Used by drag & drop and UploadFiles.
func (a *App) UploadPaths(prefix string, paths []string) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}
	var errs []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if !info.IsDir() {
			a.enqueueUpload(client, prefix+filepath.Base(p), p, info.Size())
			continue
		}
		base := filepath.Base(p)
		err = filepath.WalkDir(p, func(sub string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(p, sub)
			if err != nil {
				return err
			}
			a.enqueueUpload(client, prefix+base+"/"+filepath.ToSlash(rel), sub, fi.Size())
			return nil
		})
		if err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func (a *App) enqueueUpload(client *s3.Client, key, localPath string, size int64) {
	a.transfers.Enqueue("upload", filepath.Base(localPath), key, size,
		func(ctx context.Context, progress func(int64)) error {
			return client.Upload(ctx, key, localPath, progress)
		})
}

// DownloadObjects asks for a target directory and queues the given
// object keys for download.
func (a *App) DownloadObjects(keys []string) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}
	dir, err := wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{
		Title: "Choose download location",
	})
	if err != nil || dir == "" {
		return err
	}
	for _, key := range keys {
		size, err := client.Stat(a.ctx, key)
		if err != nil {
			return err
		}
		a.enqueueDownload(client, key, uniquePath(filepath.Join(dir, path.Base(key))), size)
	}
	return nil
}

// DownloadPrefix asks for a target directory and queues every object
// under prefix for download, preserving the folder structure.
func (a *App) DownloadPrefix(prefix string) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}
	dir, err := wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{
		Title: "Choose download location",
	})
	if err != nil || dir == "" {
		return err
	}
	root := uniquePath(filepath.Join(dir, path.Base(strings.TrimSuffix(prefix, "/"))))
	return client.ListRecursive(prefix, func(key string, size int64) error {
		rel := strings.TrimPrefix(key, prefix)
		a.enqueueDownload(client, key, filepath.Join(root, filepath.FromSlash(rel)), size)
		return nil
	})
}

func (a *App) enqueueDownload(client *s3.Client, key, localPath string, size int64) {
	a.transfers.Enqueue("download", path.Base(key), key, size,
		func(ctx context.Context, progress func(int64)) error {
			return client.Download(ctx, key, localPath, progress)
		})
}

// uniquePath appends " (n)" before the extension until the path does
// not exist, so downloads never overwrite local files.
func uniquePath(p string) string {
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return p
	}
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}
