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
	"time"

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

// DownloadObjects queues object keys for download. A single file
// gets a save dialog with its name prefilled; multiple files get a
// directory picker.
func (a *App) DownloadObjects(keys []string) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}

	if len(keys) == 1 {
		target, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
			Title:                "Save file",
			DefaultFilename:      path.Base(keys[0]),
			CanCreateDirectories: true,
		})
		if err != nil || target == "" {
			return err
		}
		size, err := client.Stat(a.ctx, keys[0])
		if err != nil {
			return err
		}
		// no uniquePath here: the save dialog already confirmed overwriting
		a.enqueueDownload(client, keys[0], target, size)
		return nil
	}

	dir, err := wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{
		Title:                "Choose download location",
		CanCreateDirectories: true,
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
		Title:                "Choose where to save the folder",
		CanCreateDirectories: true,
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

// --- manage ---

// DeleteObjects removes individual objects (files, not folders).
func (a *App) DeleteObjects(keys []string) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}
	var errs []string
	for _, key := range keys {
		if err := client.Delete(a.ctx, key); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", key, err))
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// StatPrefix counts objects and bytes under a prefix, for the
// recursive-delete confirmation dialog.
func (a *App) StatPrefix(prefix string) (s3.PrefixStats, error) {
	client, err := a.requireClient()
	if err != nil {
		return s3.PrefixStats{}, err
	}
	return client.StatPrefix(prefix)
}

// DeletePrefix queues a recursive delete of everything under prefix.
// count (from StatPrefix) drives the progress bar in object counts.
func (a *App) DeletePrefix(prefix string, count int64) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}
	name := path.Base(strings.TrimSuffix(prefix, "/"))
	a.transfers.Enqueue("delete", name, prefix, count,
		func(ctx context.Context, progress func(int64)) error {
			return client.DeletePrefix(ctx, prefix, progress)
		})
	return nil
}

// RenameObject gives an object a new name within its folder.
func (a *App) RenameObject(oldKey, newName string) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}
	newName = strings.TrimSpace(newName)
	if newName == "" || strings.Contains(newName, "/") {
		return errors.New("invalid name")
	}
	dir := ""
	if i := strings.LastIndex(oldKey, "/"); i >= 0 {
		dir = oldKey[:i+1]
	}
	return client.Rename(a.ctx, oldKey, dir+newName)
}

// CreateFolder creates an empty folder under prefix.
func (a *App) CreateFolder(prefix, name string) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.Contains(name, "/") {
		return errors.New("invalid folder name")
	}
	return client.CreateFolder(a.ctx, prefix+name+"/")
}

// ShareLink returns a presigned download URL valid for the given
// number of days (S3 caps presigned URLs at 7 days).
func (a *App) ShareLink(key string, days int) (string, error) {
	client, err := a.requireClient()
	if err != nil {
		return "", err
	}
	if days < 1 || days > 7 {
		days = 7
	}
	return client.PresignGet(a.ctx, key, time.Duration(days)*24*time.Hour)
}

// PreviewURL returns a short-lived presigned URL the webview loads
// directly, so previews stream from storage instead of through Go.
func (a *App) PreviewURL(key string) (string, error) {
	client, err := a.requireClient()
	if err != nil {
		return "", err
	}
	return client.PresignGet(a.ctx, key, time.Hour)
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
