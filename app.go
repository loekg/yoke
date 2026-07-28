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

	"github.com/google/uuid"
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
	// uploads waiting for the user to answer an overwrite prompt,
	// keyed by plan id
	pending map[string][]uploadItem
}

func NewApp() *App {
	return &App{pending: map[string][]uploadItem{}}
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
	a.pending = map[string][]uploadItem{}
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

// RetryTransfer runs a failed or cancelled transfer again, from the
// beginning.
func (a *App) RetryTransfer(id string) {
	a.transfers.Retry(id)
}

func (a *App) ClearFinishedTransfers() {
	a.transfers.ClearFinished()
}

// UploadFiles opens a file picker and plans an upload of the
// selection under prefix.
func (a *App) UploadFiles(prefix string) (UploadPlan, error) {
	if _, err := a.requireClient(); err != nil {
		return UploadPlan{}, err
	}
	paths, err := wruntime.OpenMultipleFilesDialog(a.ctx, wruntime.OpenDialogOptions{
		Title: "Select files to upload",
	})
	if err != nil {
		return UploadPlan{}, err
	}
	return a.PlanUpload(prefix, paths)
}

// uploadItem is one file an upload would write.
type uploadItem struct {
	key   string
	local string
	size  int64
}

// UploadConflict is a planned upload that would replace an object
// that is already in the bucket.
type UploadConflict struct {
	Key            string `json:"key"`
	Name           string `json:"name"`
	Size           int64  `json:"size"`
	RemoteSize     int64  `json:"remoteSize"`
	RemoteModified string `json:"remoteModified"`
}

// UploadPlan is the outcome of preparing an upload. With no conflicts
// the transfers are already queued and ID is empty; otherwise nothing
// is queued until StartUpload (or CancelUpload) answers for ID.
type UploadPlan struct {
	ID        string           `json:"id"`
	Total     int              `json:"total"`
	Conflicts []UploadConflict `json:"conflicts"`
	Warning   string           `json:"warning"`
}

// scanGroup is one destination to check for existing objects: the
// folder itself for loose files, the whole subtree for a directory.
type scanGroup struct {
	root      string
	recursive bool
	items     []uploadItem
}

// beyond this many files in a group, one listing of the destination
// beats a HEAD request per file
const uploadStatBudget = 20

// PlanUpload works out which objects uploading paths under prefix
// would write, and which of those already exist. Directories are
// recursed. Used by drag & drop and UploadFiles.
func (a *App) PlanUpload(prefix string, paths []string) (UploadPlan, error) {
	client, err := a.requireClient()
	if err != nil {
		return UploadPlan{}, err
	}

	loose := &scanGroup{root: prefix}
	var groups []*scanGroup
	var errs []string

	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if !info.IsDir() {
			loose.items = append(loose.items, uploadItem{key: prefix + filepath.Base(p), local: p, size: info.Size()})
			continue
		}
		base := filepath.Base(p)
		group := &scanGroup{root: prefix + base + "/", recursive: true}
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
			group.items = append(group.items, uploadItem{
				key:   prefix + base + "/" + filepath.ToSlash(rel),
				local: sub,
				size:  fi.Size(),
			})
			return nil
		})
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		groups = append(groups, group)
	}
	if len(loose.items) > 0 {
		groups = append(groups, loose)
	}

	plan := UploadPlan{}
	if len(errs) > 0 {
		plan.Warning = "some paths were skipped: " + strings.Join(errs, "; ")
	}

	var items []uploadItem
	for _, group := range groups {
		var existing map[string]s3.ObjectMeta
		if len(group.items) > uploadStatBudget {
			existing, err = client.ObjectsUnder(group.root, group.recursive)
			if err != nil {
				return UploadPlan{}, err
			}
		}
		for _, item := range group.items {
			items = append(items, item)

			var meta s3.ObjectMeta
			var found bool
			if existing != nil {
				meta, found = existing[item.key]
			} else if meta, found, err = client.StatMeta(a.ctx, item.key); err != nil {
				return UploadPlan{}, err
			}
			if !found {
				continue
			}
			plan.Conflicts = append(plan.Conflicts, UploadConflict{
				Key:            item.key,
				Name:           strings.TrimPrefix(item.key, prefix),
				Size:           item.size,
				RemoteSize:     meta.Size,
				RemoteModified: meta.LastModified,
			})
		}
	}

	plan.Total = len(items)
	if len(plan.Conflicts) == 0 {
		a.enqueueUploads(client, items)
		return plan, nil
	}
	plan.ID = uuid.NewString()
	a.pending[plan.ID] = items
	return plan, nil
}

// StartUpload queues a planned upload, leaving out the keys the user
// chose not to replace.
func (a *App) StartUpload(id string, skip []string) error {
	client, err := a.requireClient()
	if err != nil {
		return err
	}
	items, ok := a.pending[id]
	if !ok {
		return errors.New("this upload is no longer pending")
	}
	delete(a.pending, id)

	skipped := make(map[string]bool, len(skip))
	for _, key := range skip {
		skipped[key] = true
	}
	kept := items[:0]
	for _, item := range items {
		if !skipped[item.key] {
			kept = append(kept, item)
		}
	}
	a.enqueueUploads(client, kept)
	return nil
}

// CancelUpload drops a planned upload the user backed out of.
func (a *App) CancelUpload(id string) {
	delete(a.pending, id)
}

func (a *App) enqueueUploads(client *s3.Client, items []uploadItem) {
	for _, item := range items {
		a.enqueueUpload(client, item.key, item.local, item.size)
	}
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
