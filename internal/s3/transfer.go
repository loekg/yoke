package s3

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/minio/minio-go/v7"
)

type progressReader struct {
	r     io.Reader
	fn    func(int64)
	total int64
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.total += int64(n)
		if p.fn != nil {
			p.fn(p.total)
		}
	}
	return n, err
}

type progressWriter struct {
	w     io.Writer
	fn    func(int64)
	total int64
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	if n > 0 {
		p.total += int64(n)
		if p.fn != nil {
			p.fn(p.total)
		}
	}
	return n, err
}

// Upload streams a local file to the bucket. minio-go switches to
// multipart automatically for large files.
func (c *Client) Upload(ctx context.Context, key, localPath string, progress func(int64)) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}

	contentType := mime.TypeByExtension(filepath.Ext(localPath))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	_, err = c.core.Client.PutObject(ctx, c.bucket, key, &progressReader{r: f, fn: progress}, info.Size(),
		minio.PutObjectOptions{ContentType: contentType})
	return err
}

// Download streams an object to localPath via a temporary .part file
// so an interrupted download never leaves a half-written target.
func (c *Client) Download(ctx context.Context, key, localPath string, progress func(int64)) error {
	obj, err := c.core.Client.GetObject(ctx, c.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return err
	}
	defer obj.Close()

	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return err
	}
	tmp := localPath + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}

	_, err = io.Copy(&progressWriter{w: f, fn: progress}, obj)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, localPath)
}

// Stat returns an object's size.
func (c *Client) Stat(ctx context.Context, key string) (int64, error) {
	info, err := c.core.StatObject(ctx, c.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return 0, fmt.Errorf("stat %s: %w", key, err)
	}
	return info.Size, nil
}

// ObjectMeta is what the overwrite check shows about the object an
// upload would replace.
type ObjectMeta struct {
	Size         int64  `json:"size"`
	LastModified string `json:"lastModified"`
}

// StatMeta looks an object up. A missing object is not an error:
// found is false and err is nil.
func (c *Client) StatMeta(ctx context.Context, key string) (ObjectMeta, bool, error) {
	info, err := c.core.StatObject(ctx, c.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		resp := minio.ToErrorResponse(err)
		if resp.StatusCode == http.StatusNotFound || resp.Code == "NoSuchKey" || resp.Code == "NotFound" {
			return ObjectMeta{}, false, nil
		}
		return ObjectMeta{}, false, fmt.Errorf("stat %s: %w", key, err)
	}
	return ObjectMeta{Size: info.Size, LastModified: info.LastModified.Format(time.RFC3339)}, true, nil
}

// ObjectsUnder maps every object under prefix to its metadata.
// Without recursive it stops at the folder delimiter, which is all a
// plain file upload into that folder can collide with.
func (c *Client) ObjectsUnder(prefix string, recursive bool) (map[string]ObjectMeta, error) {
	delimiter := "/"
	if recursive {
		delimiter = ""
	}
	out := make(map[string]ObjectMeta)
	token := ""
	for {
		res, err := c.core.ListObjectsV2(c.bucket, prefix, "", token, delimiter, 1000)
		if err != nil {
			return nil, err
		}
		for _, obj := range res.Contents {
			out[obj.Key] = ObjectMeta{Size: obj.Size, LastModified: obj.LastModified.Format(time.RFC3339)}
		}
		if !res.IsTruncated {
			return out, nil
		}
		token = res.NextContinuationToken
	}
}

// ListRecursive walks every object under prefix (no delimiter),
// calling fn for each. Used for folder downloads.
func (c *Client) ListRecursive(prefix string, fn func(key string, size int64) error) error {
	token := ""
	for {
		res, err := c.core.ListObjectsV2(c.bucket, prefix, "", token, "", 1000)
		if err != nil {
			return err
		}
		for _, obj := range res.Contents {
			if err := fn(obj.Key, obj.Size); err != nil {
				return err
			}
		}
		if !res.IsTruncated {
			return nil
		}
		token = res.NextContinuationToken
	}
}
