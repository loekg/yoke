package s3

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
)

func (c *Client) Delete(ctx context.Context, key string) error {
	return c.core.Client.RemoveObject(ctx, c.bucket, key, minio.RemoveObjectOptions{})
}

// PrefixStats is what a recursive delete confirmation shows.
type PrefixStats struct {
	Count int64 `json:"count"`
	Size  int64 `json:"size"`
}

func (c *Client) StatPrefix(prefix string) (PrefixStats, error) {
	var stats PrefixStats
	err := c.ListRecursive(prefix, func(key string, size int64) error {
		stats.Count++
		stats.Size += size
		return nil
	})
	return stats, err
}

// DeletePrefix bulk-deletes every object under prefix (1000 per
// request via RemoveObjects). progress reports objects queued for
// deletion.
func (c *Client) DeletePrefix(ctx context.Context, prefix string, progress func(int64)) error {
	objectsCh := make(chan minio.ObjectInfo)
	var listErr error
	go func() {
		defer close(objectsCh)
		var count int64
		listErr = c.ListRecursive(prefix, func(key string, size int64) error {
			select {
			case objectsCh <- minio.ObjectInfo{Key: key}:
			case <-ctx.Done():
				return ctx.Err()
			}
			count++
			if progress != nil {
				progress(count)
			}
			return nil
		})
	}()

	var deleteErrs []string
	for e := range c.core.Client.RemoveObjects(ctx, c.bucket, objectsCh, minio.RemoveObjectsOptions{}) {
		if len(deleteErrs) < 3 {
			deleteErrs = append(deleteErrs, fmt.Sprintf("%s: %v", e.ObjectName, e.Err))
		}
	}
	if listErr != nil {
		return fmt.Errorf("listing objects to delete: %w", listErr)
	}
	if len(deleteErrs) > 0 {
		return fmt.Errorf("some objects could not be deleted: %s", strings.Join(deleteErrs, "; "))
	}
	return nil
}

// Rename moves an object via server-side copy + delete (S3 has no
// rename). ComposeObject is used because plain CopyObject caps out
// at 5GiB.
func (c *Client) Rename(ctx context.Context, oldKey, newKey string) error {
	if oldKey == newKey {
		return nil
	}
	dst := minio.CopyDestOptions{Bucket: c.bucket, Object: newKey}
	src := minio.CopySrcOptions{Bucket: c.bucket, Object: oldKey}
	if _, err := c.core.Client.ComposeObject(ctx, dst, src); err != nil {
		return fmt.Errorf("copying to %s: %w", newKey, err)
	}
	return c.Delete(ctx, oldKey)
}

// CreateFolder writes the conventional zero-byte "folder/" placeholder.
func (c *Client) CreateFolder(ctx context.Context, prefix string) error {
	if !strings.HasSuffix(prefix, "/") {
		return fmt.Errorf("folder key %q must end with /", prefix)
	}
	_, err := c.core.Client.PutObject(ctx, c.bucket, prefix, bytes.NewReader(nil), 0, minio.PutObjectOptions{})
	return err
}

// PresignGet returns a time-limited public download URL.
func (c *Client) PresignGet(ctx context.Context, key string, expiry time.Duration) (string, error) {
	u, err := c.core.Client.PresignedGetObject(ctx, c.bucket, key, expiry, url.Values{})
	if err != nil {
		return "", err
	}
	return u.String(), nil
}
