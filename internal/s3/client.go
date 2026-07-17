package s3

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
}

type Client struct {
	core   *minio.Core
	bucket string
}

// Entry is one row in the browser: a folder (common prefix) or an object.
type Entry struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	IsFolder     bool   `json:"isFolder"`
	Size         int64  `json:"size"`
	LastModified string `json:"lastModified"`
}

type ListPage struct {
	Entries   []Entry `json:"entries"`
	NextToken string  `json:"nextToken"`
	HasMore   bool    `json:"hasMore"`
}

// Connect builds a client and verifies it by listing the bucket.
// MinIO setups differ in addressing style, so a few candidates are
// tried: if the endpoint host already starts with the bucket name
// (e.g. loek.store01.example.nl for bucket loek), the parent domain
// with virtual-host lookup reconstructs that exact host; otherwise
// path-style is tried first, then virtual-host.
func Connect(cfg Config) (*Client, error) {
	host, secure, err := parseEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	if cfg.Bucket == "" {
		return nil, errors.New("bucket is required")
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}

	type candidate struct {
		host   string
		lookup minio.BucketLookupType
	}
	var candidates []candidate
	if parent, ok := strings.CutPrefix(host, cfg.Bucket+"."); ok {
		candidates = append(candidates, candidate{parent, minio.BucketLookupDNS})
	}
	candidates = append(candidates,
		candidate{host, minio.BucketLookupPath},
		candidate{host, minio.BucketLookupDNS},
	)

	var attempts []string
	for _, c := range candidates {
		core, err := minio.NewCore(c.host, &minio.Options{
			Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
			Secure:       secure,
			Region:       region,
			BucketLookup: c.lookup,
		})
		if err != nil {
			attempts = append(attempts, fmt.Sprintf("%s: %v", c.host, err))
			continue
		}
		client := &Client{core: core, bucket: cfg.Bucket}
		if _, err := client.List("", "", 1); err != nil {
			attempts = append(attempts, fmt.Sprintf("%s: %v", c.host, err))
			continue
		}
		return client, nil
	}
	return nil, fmt.Errorf("could not connect to bucket %q: %s", cfg.Bucket, strings.Join(attempts, "; "))
}

func parseEndpoint(raw string) (host string, secure bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false, errors.New("endpoint is required")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", false, fmt.Errorf("invalid endpoint %q", raw)
	}
	return u.Host, u.Scheme != "http", nil
}

// List returns one page of a folder listing. Folders (common
// prefixes) come first, then objects. An empty token starts at the
// beginning; pass NextToken from the previous page to continue.
func (c *Client) List(prefix, token string, maxKeys int) (ListPage, error) {
	if maxKeys <= 0 {
		maxKeys = 500
	}
	res, err := c.core.ListObjectsV2(c.bucket, prefix, "", token, "/", maxKeys)
	if err != nil {
		return ListPage{}, err
	}

	page := ListPage{Entries: []Entry{}}
	for _, cp := range res.CommonPrefixes {
		page.Entries = append(page.Entries, Entry{
			Key:      cp.Prefix,
			Name:     strings.TrimSuffix(strings.TrimPrefix(cp.Prefix, prefix), "/"),
			IsFolder: true,
		})
	}
	for _, obj := range res.Contents {
		// skip the zero-byte placeholder some clients create for "folders"
		if obj.Key == prefix {
			continue
		}
		page.Entries = append(page.Entries, Entry{
			Key:          obj.Key,
			Name:         strings.TrimPrefix(obj.Key, prefix),
			Size:         obj.Size,
			LastModified: obj.LastModified.Format(time.RFC3339),
		})
	}
	page.NextToken = res.NextContinuationToken
	page.HasMore = res.IsTruncated
	return page, nil
}
