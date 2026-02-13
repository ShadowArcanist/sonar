package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/crane"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/uuid"
	"sonar/db"
)

// Client handles Docker Registry operations
type Client struct {
	registryURL string
	httpClient  *http.Client
}

// RepositoryInfo represents information about a repository in the registry
type RepositoryInfo struct {
	Name string
	Tags []string
	Size int64
}

// ImageInfo represents information about a specific image tag
type ImageInfo struct {
	Name      string
	Tag       string
	Size      int64
	Created   time.Time
	Digest    string
}

// NewClient creates a new Registry client
func NewClient(registryURL string) (*Client, error) {
	if registryURL == "" {
		return nil, fmt.Errorf("registry URL is required")
	}

	// Normalize URL
	registryURL = strings.TrimSuffix(registryURL, "/")
	if !strings.HasPrefix(registryURL, "http://") && !strings.HasPrefix(registryURL, "https://") {
		registryURL = "https://" + registryURL
	}

	return &Client{
		registryURL: registryURL,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// ListRepositories returns all repositories from the registry
func (c *Client) ListRepositories() ([]RepositoryInfo, error) {
	// List repositories using crane with registry option
	// This ensures we connect to the user's registry, not Docker Hub
	host := c.getRegistryHost()
	repos, err := crane.Catalog(host)
	if err != nil {
		fmt.Printf("Failed to list catalog from %s: %v\n", host, err)
		// If crane fails, try HTTP catalog API
		return c.listRepositoriesHTTP()
	}

	fmt.Printf("Found %d repositories in registry catalog\n", len(repos))
	for i, repo := range repos {
		fmt.Printf("  Repo %d: %s\n", i, repo)
	}

	var repoInfos []RepositoryInfo
	for _, repo := range repos {
		// Get tags for each repository
		tags, size, err := c.listTags(repo)
		if err != nil {
			fmt.Printf("Failed to get tags for %s: %v\n", repo, err)
			continue // Skip repos we can't get tags for
		}

		if len(tags) > 0 {
			repoInfos = append(repoInfos, RepositoryInfo{
				Name: repo,
				Tags: tags,
				Size: size,
			})
			fmt.Printf("  Added %s with tags: %v (size: %d bytes)\n", repo, tags, size)
		}
	}

	return repoInfos, nil
}

// listTags returns all tags and size for a repository from the registry
func (c *Client) listTags(repoName string) ([]string, int64, error) {
	// Construct full repository reference with registry host
	fullRepoName := fmt.Sprintf("%s/%s", c.getRegistryHost(), repoName)
	ref, err := name.NewRepository(fullRepoName)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to parse repository %s: %w", fullRepoName, err)
	}

	tags, err := remote.List(ref)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list tags for %s: %w", fullRepoName, err)
	}

	// Get image size by fetching manifest and summing layer sizes
	var size int64
	if len(tags) > 0 {
		size, err = c.getImageSize(repoName, tags[0])
		if err != nil {
			fmt.Printf("Warning: failed to get size for %s:%s: %v\n", repoName, tags[0], err)
		}
	}

	return tags, size, nil
}

// getImageSize fetches the manifest and sums up all layer sizes
func (c *Client) getImageSize(repoName, tag string) (int64, error) {
	url := fmt.Sprintf("%s/v2/%s/manifests/%s", c.registryURL, repoName, tag)
	fmt.Printf("DEBUG: Fetching manifest from: %s\n", url)
	
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, err
	}
	
	// Accept OCI manifest format (which this registry uses)
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json")
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("failed to fetch manifest: %s", resp.Status)
	}

	// Read the response body to check the media type
	body, _ := io.ReadAll(resp.Body)
	
	fmt.Printf("DEBUG: Raw manifest response for %s:%s (first 500 bytes): %.500s\n", repoName, tag, string(body))
	
	// Try to parse as image index
	var indexManifest struct {
		MediaType   string `json:"mediaType"`
		Annotations map[string]string `json:"annotations,omitempty"`
		Manifests []struct {
			Digest       string `json:"digest"`
			MediaType    string `json:"mediaType,omitempty"`
			Platform     struct {
				Architecture string `json:"architecture"`
				OS           string `json:"os"`
			} `json:"platform"`
			Annotations map[string]string `json:"annotations,omitempty"`
		} `json:"manifests"`
	}

	if err := json.Unmarshal(body, &indexManifest); err == nil {
		// This is an image index/manifest list
		if indexManifest.MediaType == "application/vnd.oci.image.index.v1+json" ||
		   indexManifest.MediaType == "application/vnd.docker.distribution.manifest.list.v2+json" {

			fmt.Printf("DEBUG: Parsed image index with %d manifests for %s:%s\n", len(indexManifest.Manifests), repoName, tag)

			// Filter out attestation manifests and find actual image
			var targetDigest string
			for _, m := range indexManifest.Manifests {
				// Skip attestation manifests - they have annotations with "vnd.docker.reference.digest"
				if m.Annotations != nil {
					if _, isAttestation := m.Annotations["vnd.docker.reference.digest"]; isAttestation {
						fmt.Printf("DEBUG: Skipping attestation manifest: %s\n", m.Digest[:20])
						continue
					}
				}

				// Also skip if mediaType indicates attestation
				if strings.Contains(m.MediaType, "attestation") {
					fmt.Printf("DEBUG: Skipping attestation mediaType manifest: %s\n", m.Digest[:20])
					continue
				}

				fmt.Printf("DEBUG: Valid manifest: %s arch=%s os=%s\n", m.Digest[:20], m.Platform.Architecture, m.Platform.OS)

				// Use linux/amd64 or linux/arm64
				if (m.Platform.Architecture == "amd64" || m.Platform.Architecture == "arm64") &&
				   m.Platform.OS == "linux" {
					targetDigest = m.Digest
					fmt.Printf("DEBUG: Selected amd64/arm64 manifest: %s\n", targetDigest[:20])
					break
				}

				// Fallback: if no amd64/arm64 found yet, store first valid
				if targetDigest == "" {
					targetDigest = m.Digest
				}
			}

			if targetDigest != "" {
				// Fetch the specific architecture manifest
				size, err := c.fetchManifestByDigest(repoName, targetDigest)
				if err == nil {
					return size, nil
				}
				fmt.Printf("DEBUG: Failed to fetch manifest by digest: %v\n", err)
			}
		}
	}
	
	// Parse as regular manifest
	var manifest struct {
		Layers []struct {
			Size int64 `json:"size"`
		} `json:"layers"`
		Config struct {
			Size int64 `json:"size"`
		} `json:"config"`
	}
	
	if err := json.Unmarshal(body, &manifest); err != nil {
		return 0, err
	}
	
	// Sum up all layer sizes + config size
	totalSize := manifest.Config.Size
	for _, layer := range manifest.Layers {
		totalSize += layer.Size
	}
	
	// If still 0, try to estimate from registry API or return 0
	if totalSize == 0 {
		fmt.Printf("DEBUG: Manifest for %s:%s has 0 size (config: %d, layers: %d)\n", repoName, tag, manifest.Config.Size, len(manifest.Layers))
	}
	
	return totalSize, nil
}

// fetchManifestByDigest fetches a specific manifest by its digest
func (c *Client) fetchManifestByDigest(repoName, digest string) (int64, error) {
	url := fmt.Sprintf("%s/v2/%s/manifests/%s", c.registryURL, repoName, digest)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, err
	}

	// Accept both OCI and Docker manifest formats
	req.Header.Set("Accept", "application/vnd.oci.image.manifest.v1+json,application/vnd.docker.distribution.manifest.v2+json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("failed to fetch manifest: %s", resp.Status)
	}

	// Read body for inspection
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}

	// Check if this is still an image index (nested)
	var indexCheck struct {
		MediaType string `json:"mediaType"`
	}

	if err := json.Unmarshal(body, &indexCheck); err == nil {
		if indexCheck.MediaType == "application/vnd.oci.image.index.v1+json" ||
		   indexCheck.MediaType == "application/vnd.docker.distribution.manifest.list.v2+json" {
			fmt.Printf("DEBUG: Nested image index detected when fetching digest %s, parsing further\n", digest[:20])

			// Parse the nested index
			var indexManifest struct {
				MediaType string `json:"mediaType"`
				Manifests []struct {
					Digest    string `json:"digest"`
					MediaType string `json:"mediaType,omitempty"`
					Platform  struct {
						Architecture string `json:"architecture"`
						OS           string `json:"os"`
					} `json:"platform"`
					Annotations map[string]string `json:"annotations,omitempty"`
				} `json:"manifests"`
			}

			if err := json.Unmarshal(body, &indexManifest); err == nil {
				for _, m := range indexManifest.Manifests {
					// Skip attestation manifests
					if m.Annotations != nil {
						if _, isAttestation := m.Annotations["vnd.docker.reference.digest"]; isAttestation {
							continue
						}
					}
					if strings.Contains(m.MediaType, "attestation") {
						continue
					}

					// Use linux/amd64 if available
					if m.Platform.Architecture == "amd64" && m.Platform.OS == "linux" {
						return c.fetchManifestByDigest(repoName, m.Digest)
					}
				}

				// Fallback to first non-attestation manifest
				for _, m := range indexManifest.Manifests {
					if m.Annotations != nil {
						if _, isAttestation := m.Annotations["vnd.docker.reference.digest"]; isAttestation {
							continue
						}
					}
					return c.fetchManifestByDigest(repoName, m.Digest)
				}
			}
		}
	}

	// Parse as regular manifest
	var manifest struct {
		Layers []struct {
			Size int64 `json:"size"`
		} `json:"layers"`
		Config struct {
			Size int64 `json:"size"`
		} `json:"config"`
	}

	if err := json.Unmarshal(body, &manifest); err != nil {
		return 0, err
	}

	totalSize := manifest.Config.Size
	for _, layer := range manifest.Layers {
		totalSize += layer.Size
	}

	fmt.Printf("DEBUG: Manifest by digest %s for %s - config: %d, layers: %d, total: %d\n", digest[:20], repoName, manifest.Config.Size, len(manifest.Layers), totalSize)

	return totalSize, nil
}

// listRepositoriesHTTP tries to fetch repositories via HTTP API
func (c *Client) listRepositoriesHTTP() ([]RepositoryInfo, error) {
	// This is a fallback for registries that don't support the catalog API
	// For now, return empty - in production you might want to implement
	// proper registry API v2 catalog endpoint support
	return []RepositoryInfo{}, nil
}

// GetImageInfo returns detailed information about a specific image
func (c *Client) GetImageInfo(repoName, tag string) (*ImageInfo, error) {
	ref, err := name.NewTag(fmt.Sprintf("%s/%s:%s", c.getRegistryHost(), repoName, tag))
	if err != nil {
		return nil, fmt.Errorf("failed to parse image reference: %w", err)
	}

	desc, err := remote.Get(ref)
	if err != nil {
		return nil, fmt.Errorf("failed to get image descriptor: %w", err)
	}

	img, err := desc.Image()
	if err != nil {
		return nil, fmt.Errorf("failed to get image: %w", err)
	}

	config, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("failed to get config: %w", err)
	}

	return &ImageInfo{
		Name:    repoName,
		Tag:     tag,
		Size:    desc.Size,
		Created: config.Created.Time,
		Digest:  desc.Digest.String(),
	}, nil
}

// getRegistryHost extracts the host from registry URL
func (c *Client) getRegistryHost() string {
	host := c.registryURL
	host = strings.TrimPrefix(host, "https://")
	host = strings.TrimPrefix(host, "http://")
	return host
}

// GetRegistryHost returns the registry host (public method)
func (c *Client) GetRegistryHost() string {
	return c.getRegistryHost()
}

// ConvertImageInfoToRepo converts registry image info to database repository
func ConvertImageInfoToRepo(info *ImageInfo) *db.Repository {
	now := time.Now()
	
	return &db.Repository{
		ID:            uuid.New().String(),
		Name:          info.Name,
		Tag:           info.Tag,
		Size:          FormatSize(info.Size),
		Pulled:        "From registry",
		Source:        "Registry",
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
