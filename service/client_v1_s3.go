package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ClientV1S3Config configures S3-compatible object storage (Rainyun ROS, Cloudflare R2, OSS, MinIO).
type ClientV1S3Config struct {
	Endpoint        string
	Bucket          string
	AccessKey       string
	SecretKey       string
	PublicBaseURL   string
	Region          string
	ForcePathStyle  bool
	KeyPrefix       string
	PresignRedirect bool
}

// LoadClientV1S3ConfigFromEnv reads S3 settings from CLIENT_V1_S3_* environment variables.
func LoadClientV1S3ConfigFromEnv() ClientV1S3Config {
	region := strings.TrimSpace(os.Getenv("CLIENT_V1_S3_REGION"))
	if region == "" {
		region = "us-east-1"
	}
	prefix := strings.Trim(strings.TrimSpace(os.Getenv("CLIENT_V1_S3_KEY_PREFIX")), "/")
	if prefix == "" {
		prefix = "cloud-assets"
	}
	forcePathStyle := true
	if raw := strings.TrimSpace(os.Getenv("CLIENT_V1_S3_FORCE_PATH_STYLE")); raw != "" {
		forcePathStyle = !strings.EqualFold(raw, "false") && raw != "0"
	}
	presignRedirect := strings.EqualFold(strings.TrimSpace(os.Getenv("CLIENT_V1_S3_PRESIGN_REDIRECT")), "true") ||
		strings.TrimSpace(os.Getenv("CLIENT_V1_S3_PRESIGN_REDIRECT")) == "1"
	return ClientV1S3Config{
		Endpoint:        strings.TrimRight(strings.TrimSpace(os.Getenv("CLIENT_V1_S3_ENDPOINT")), "/"),
		Bucket:          strings.TrimSpace(os.Getenv("CLIENT_V1_S3_BUCKET")),
		AccessKey:       strings.TrimSpace(os.Getenv("CLIENT_V1_S3_ACCESS_KEY")),
		SecretKey:       strings.TrimSpace(os.Getenv("CLIENT_V1_S3_SECRET_KEY")),
		PublicBaseURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("CLIENT_V1_S3_PUBLIC_BASE_URL")), "/"),
		Region:          region,
		ForcePathStyle:  forcePathStyle,
		KeyPrefix:       prefix,
		PresignRedirect: presignRedirect,
	}
}

func (c ClientV1S3Config) IsConfigured() bool {
	return c.Endpoint != "" && c.Bucket != "" && c.AccessKey != "" && c.SecretKey != ""
}

// ClientV1S3Client is a zero-dependency AWS Signature V4 S3 client using only the Go standard library.
type ClientV1S3Client struct {
	cfg        ClientV1S3Config
	httpClient *http.Client
	now        func() time.Time
}

func NewClientV1S3Client(cfg ClientV1S3Config) *ClientV1S3Client {
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	if cfg.KeyPrefix == "" {
		cfg.KeyPrefix = "cloud-assets"
	}
	return &ClientV1S3Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
		now: time.Now,
	}
}

func (c *ClientV1S3Client) BuildObjectKey(userID int, assetID, ext string) string {
	cleanExt := strings.TrimSpace(ext)
	if cleanExt != "" && !strings.HasPrefix(cleanExt, ".") {
		cleanExt = "." + cleanExt
	}
	prefix := strings.Trim(c.cfg.KeyPrefix, "/")
	if prefix == "" {
		return fmt.Sprintf("%d/%s%s", userID, assetID, cleanExt)
	}
	return fmt.Sprintf("%s/%d/%s%s", prefix, userID, assetID, cleanExt)
}

func (c *ClientV1S3Client) objectURLAndCanonicalPath(key string) (rawURL, hostHeader, canonicalURI string, err error) {
	parsed, err := url.Parse(strings.TrimRight(c.cfg.Endpoint, "/"))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", "", "", errors.New("invalid S3 endpoint")
	}
	cleanKey := strings.TrimLeft(key, "/")
	encodedKey := s3EncodePath(cleanKey)
	basePath := strings.TrimRight(parsed.Path, "/")

	if c.cfg.ForcePathStyle {
		canonicalURI = basePath + "/" + s3EncodeSegment(c.cfg.Bucket) + "/" + encodedKey
		hostHeader = parsed.Host
		rawURL = fmt.Sprintf("%s://%s%s", parsed.Scheme, parsed.Host, canonicalURI)
		return rawURL, hostHeader, canonicalURI, nil
	}

	hostHeader = c.cfg.Bucket + "." + parsed.Host
	canonicalURI = basePath + "/" + encodedKey
	rawURL = fmt.Sprintf("%s://%s%s", parsed.Scheme, hostHeader, canonicalURI)
	return rawURL, hostHeader, canonicalURI, nil
}

// PutObject uploads bytes to S3 using AWS Signature V4.
func (c *ClientV1S3Client) PutObject(ctx context.Context, key, contentType string, data []byte) error {
	if !c.cfg.IsConfigured() {
		return errors.New("S3 storage is not configured")
	}
	rawURL, hostHeader, canonicalURI, err := c.objectURLAndCanonicalPath(key)
	if err != nil {
		return err
	}
	now := c.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256Hex(data)

	if strings.TrimSpace(contentType) == "" {
		contentType = "application/octet-stream"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, rawURL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Host = hostHeader
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("x-amz-date", amzDate)

	canonicalHeaders := fmt.Sprintf("content-type:%s\nhost:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		strings.TrimSpace(contentType), hostHeader, payloadHash, amzDate)
	signedHeaders := "content-type;host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		http.MethodPut,
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, c.cfg.Region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	sig := signAWSV4(c.cfg.SecretKey, dateStamp, c.cfg.Region, "s3", stringToSign)
	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.cfg.AccessKey, scope, signedHeaders, sig)
	req.Header.Set("Authorization", authHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("S3 PutObject failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

// GetObject fetches an object from S3, forwarding an optional Range header.
func (c *ClientV1S3Client) GetObject(ctx context.Context, key, rangeHeader string) (*http.Response, error) {
	if !c.cfg.IsConfigured() {
		return nil, errors.New("S3 storage is not configured")
	}
	rawURL, hostHeader, canonicalURI, err := c.objectURLAndCanonicalPath(key)
	if err != nil {
		return nil, err
	}
	now := c.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	payloadHash := sha256Hex(nil)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Host = hostHeader
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("x-amz-date", amzDate)
	if strings.TrimSpace(rangeHeader) != "" {
		req.Header.Set("Range", strings.TrimSpace(rangeHeader))
	}

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n",
		hostHeader, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		canonicalURI,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, c.cfg.Region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	sig := signAWSV4(c.cfg.SecretKey, dateStamp, c.cfg.Region, "s3", stringToSign)
	authHeader := fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.cfg.AccessKey, scope, signedHeaders, sig)
	req.Header.Set("Authorization", authHeader)

	return c.httpClient.Do(req)
}

// PresignGetURL generates a time-limited SigV4 presigned GET URL.
func (c *ClientV1S3Client) PresignGetURL(key string, ttl time.Duration) (string, error) {
	if !c.cfg.IsConfigured() {
		return "", errors.New("S3 storage is not configured")
	}
	rawURL, hostHeader, canonicalURI, err := c.objectURLAndCanonicalPath(key)
	if err != nil {
		return "", err
	}
	expiresSec := int64(ttl.Seconds())
	if expiresSec <= 0 {
		expiresSec = 900
	}
	if expiresSec > 7*24*3600 {
		expiresSec = 7 * 24 * 3600
	}

	now := c.now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, c.cfg.Region)

	params := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    c.cfg.AccessKey + "/" + scope,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       strconv.FormatInt(expiresSec, 10),
		"X-Amz-SignedHeaders": "host",
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	qParts := make([]string, 0, len(keys))
	for _, k := range keys {
		qParts = append(qParts, s3EncodeSegment(k)+"="+s3EncodeSegment(params[k]))
	}
	canonicalQuery := strings.Join(qParts, "&")
	canonicalHeaders := "host:" + hostHeader + "\n"
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")
	sig := signAWSV4(c.cfg.SecretKey, dateStamp, c.cfg.Region, "s3", stringToSign)
	return rawURL + "?" + canonicalQuery + "&X-Amz-Signature=" + sig, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}

func signAWSV4(secretKey, dateStamp, region, serviceName, stringToSign string) string {
	kDate := hmacSHA256([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(serviceName))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	return hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))
}

func s3EncodePath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		parts[i] = s3EncodeSegment(p)
	}
	return strings.Join(parts, "/")
}

// s3EncodeSegment follows RFC 3986 encoding required by AWS SigV4 (spaces as %20, not +).
func s3EncodeSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
