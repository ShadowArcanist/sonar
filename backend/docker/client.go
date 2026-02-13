package docker

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/google/uuid"
	"sonar/db"
)

// Client handles Docker operations
type Client struct {
	cli *client.Client
}

// ImageInfo represents information about a Docker image
type ImageInfo struct {
	ID       string
	Name     string
	Tag      string
	Size     int64
	Created  time.Time
}

// NewClient creates a new Docker client
func NewClient(socketPath string) (*Client, error) {
	if socketPath == "" {
		socketPath = "/var/run/docker.sock"
	}

	if _, err := os.Stat(socketPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("docker socket not found at %s", socketPath)
	}

	cli, err := client.NewClientWithOpts(
		client.WithHost("unix://" + socketPath),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create docker client: %w", err)
	}

	ping, err := cli.Ping(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to ping docker: %w", err)
	}

	cli, err = client.NewClientWithOpts(
		client.WithHost("unix://" + socketPath),
		client.WithVersion(ping.APIVersion),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create docker client: %w", err)
	}

	return &Client{cli: cli}, nil
}

// Close closes the Docker client
func (c *Client) Close() error {
	return c.cli.Close()
}

// IsAvailable checks if Docker is available
func (c *Client) IsAvailable() bool {
	_, err := c.cli.Ping(context.Background())
	return err == nil
}

// ListImages returns all local Docker images
func (c *Client) ListImages() ([]ImageInfo, error) {
	ctx := context.Background()
	
	images, err := c.cli.ImageList(ctx, image.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list images: %w", err)
	}

	var imageInfos []ImageInfo
	for _, image := range images {
		// Skip images without tags
		if len(image.RepoTags) == 0 {
			continue
		}

		for _, repoTag := range image.RepoTags {
			// Parse name and tag
			name, tag := parseRepoTag(repoTag)
			
			imageInfos = append(imageInfos, ImageInfo{
				ID:      image.ID,
				Name:    name,
				Tag:     tag,
				Size:    image.Size,
				Created: time.Unix(image.Created, 0),
			})
		}
	}

	return imageInfos, nil
}

// parseRepoTag parses a Docker repo tag into name and tag
func parseRepoTag(repoTag string) (name, tag string) {
	// Find the last colon to separate name and tag
	// But need to handle registry URLs with ports like localhost:5000/image:tag
	
	// Split by ":"
	parts := splitRepoTag(repoTag)
	if len(parts) >= 2 {
		return parts[0], parts[1]
	}
	return repoTag, "latest"
}

// splitRepoTag properly splits repo:tag, handling registry URLs with ports
func splitRepoTag(repoTag string) []string {
	// Find the last colon that's not part of a registry URL
	// Registry URLs look like: host:port/name or host/name
	
	// Count slashes to determine if we have a registry with port
	slashCount := 0
	for _, c := range repoTag {
		if c == '/' {
			slashCount++
		}
	}
	
	// If there's a slash, the last colon after the last slash is the tag separator
	if slashCount > 0 {
		lastSlash := -1
		for i := len(repoTag) - 1; i >= 0; i-- {
			if repoTag[i] == '/' {
				lastSlash = i
				break
			}
		}
		
		// Find the last colon after the last slash
		for i := len(repoTag) - 1; i > lastSlash; i-- {
			if repoTag[i] == ':' {
				return []string{repoTag[:i], repoTag[i+1:]}
			}
		}
	} else {
		// No slashes, just find the last colon
		for i := len(repoTag) - 1; i >= 0; i-- {
			if repoTag[i] == ':' {
				return []string{repoTag[:i], repoTag[i+1:]}
			}
		}
	}
	
	return []string{repoTag}
}

// ConvertImageInfoToRepo converts Docker image info to database repository
func ConvertImageInfoToRepo(info ImageInfo) *db.Repository {
	now := time.Now()
	
	return &db.Repository{
		ID:            uuid.New().String(),
		Name:          info.Name,
		Tag:           info.Tag,
		Size:          FormatSize(info.Size),
		Pulled:        "Local image",
		Source:        "Local",
		LastScanned:   now,
		CreatedAt:     now,
		Vulnerabilities: []db.Vulnerability{},
	}
}

// FormatSize formats bytes to human readable string
func FormatSize(bytes int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)

	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.1fGB", float64(bytes)/GB)
	case bytes >= MB:
		return fmt.Sprintf("%.0fMB", float64(bytes)/MB)
	case bytes >= KB:
		return fmt.Sprintf("%.0fKB", float64(bytes)/KB)
	default:
		return fmt.Sprintf("%dB", bytes)
	}
}
