package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"

	"sonar/db"
	"sonar/docker"
	"sonar/registry"
	"sonar/scanner"
)

var (
	database   *db.Database
	scan       *scanner.Scanner
	dockerCli  *docker.Client
	registryCli *registry.Client
	isScanning bool
	scanMutex  sync.Mutex
)

// Init initializes the handlers with dependencies
func Init(db *db.Database, scanr *scanner.Scanner, dCli *docker.Client, rCli *registry.Client) {
	database = db
	scan = scanr
	dockerCli = dCli
	registryCli = rCli
}

// enableCORS adds CORS headers to the response
func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

// handleOptions handles preflight requests
func handleOptions(w http.ResponseWriter) {
	enableCORS(w)
	w.WriteHeader(http.StatusOK)
}

// GetRepositoriesHandler returns all repositories with vulnerabilities
func GetRepositoriesHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodOptions {
		handleOptions(w)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	repos, err := database.GetAllRepositories()
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to get repositories: %v", err), http.StatusInternalServerError)
		return
	}

	// Ensure we return an empty array instead of null
	if repos == nil {
		repos = []db.Repository{}
	}

	json.NewEncoder(w).Encode(repos)
}

// GetStatsHandler returns dashboard statistics
func GetStatsHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodOptions {
		handleOptions(w)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	stats, err := database.GetStats()
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to get stats: %v", err), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(stats)
}

// RefreshHandler triggers a new scan
func RefreshHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodOptions {
		handleOptions(w)
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	scanMutex.Lock()
	if isScanning {
		scanMutex.Unlock()
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{
			"status":  "error",
			"message": "Scan already in progress",
		})
		return
	}
	isScanning = true
	scanMutex.Unlock()

	// Start scan in background
	go PerformScan()

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{
		"status":  "accepted",
		"message": "Scan started",
	})
}

// GetScanStatusHandler returns the current scan status
func GetScanStatusHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodOptions {
		handleOptions(w)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	scanMutex.Lock()
	scanning := isScanning
	scanMutex.Unlock()

	status := "idle"
	if scanning {
		status = "scanning"
	}

	json.NewEncoder(w).Encode(map[string]string{
		"status": status,
	})
}

// PerformScan performs the actual scanning (exported for use in main)
func PerformScan() {
	defer func() {
		scanMutex.Lock()
		isScanning = false
		scanMutex.Unlock()
	}()

	fmt.Println("Starting vulnerability scan...")

	// Clear existing data
	if err := database.ClearAll(); err != nil {
		fmt.Printf("Failed to clear database: %v\n", err)
		return
	}

	var imagesToScan []imageRef

	// Get images from Docker socket if available
	if dockerCli != nil && dockerCli.IsAvailable() {
		dockerImages, err := dockerCli.ListImages()
		if err != nil {
			fmt.Printf("Failed to list Docker images: %v\n", err)
		} else {
			for _, img := range dockerImages {
				imagesToScan = append(imagesToScan, imageRef{
					name:   img.Name,
					tag:    img.Tag,
					source: "Local",
					size:   docker.FormatSize(img.Size),
				})
			}
			fmt.Printf("Found %d images from Docker\n", len(dockerImages))
		}
	}

	// Get images from registry if available
	if registryCli != nil {
		regRepos, err := registryCli.ListRepositories()
		if err != nil {
			fmt.Printf("Failed to list registry repositories: %v\n", err)
		} else {
			for _, repo := range regRepos {
				for _, tag := range repo.Tags {
					// Use full image reference with registry URL
					fullImageName := fmt.Sprintf("%s/%s", registryCli.GetRegistryHost(), repo.Name)
					// Use the size from manifest if available
					size := registry.FormatSize(repo.Size)
					if repo.Size == 0 {
						size = "Unavailable"
					}
					imagesToScan = append(imagesToScan, imageRef{
						name:   fullImageName,
						tag:    tag,
						source: "Registry",
						size:   size,
					})
				}
			}
			fmt.Printf("Found %d images from registry\n", len(regRepos))
		}
	}

	if len(imagesToScan) == 0 {
		fmt.Println("No images found to scan")
		return
	}

	fmt.Printf("Scanning %d images...\n", len(imagesToScan))

	// Scan each image
	for _, img := range imagesToScan {
		imageRef := fmt.Sprintf("%s:%s", img.name, img.tag)
		fmt.Printf("  - %s\n", imageRef)

		_, err := scan.ScanAndStore(database, img.name, img.tag, img.source, img.size)
		if err != nil {
			fmt.Printf("Failed to scan %s: %v\n", imageRef, err)
			continue
		}

		fmt.Printf("Successfully scanned %s (%s)\n", imageRef, img.source)
	}

	fmt.Println("Scan completed")
}

type imageRef struct {
	name   string
	tag    string
	source string
	size   string
}

// HealthHandler returns health status
func HealthHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodOptions {
		handleOptions(w)
		return
	}

	status := map[string]interface{}{
		"status":    "healthy",
		"docker":    dockerCli != nil && dockerCli.IsAvailable(),
		"registry":  registryCli != nil,
		"scanning":  isScanning,
	}

	json.NewEncoder(w).Encode(status)
}

// NotFoundHandler handles 404s for API routes
func NotFoundHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	
	json.NewEncoder(w).Encode(map[string]string{
		"error": "API endpoint not found",
	})
}

// SetupRoutes sets up all API routes
func SetupRoutes(mux *http.ServeMux) {
	// API routes
	mux.HandleFunc("/api/repositories", GetRepositoriesHandler)
	mux.HandleFunc("/api/stats", GetStatsHandler)
	mux.HandleFunc("/api/refresh", RefreshHandler)
	mux.HandleFunc("/api/scan-status", GetScanStatusHandler)
	mux.HandleFunc("/api/health", HealthHandler)
}

// isDir checks if path is a directory
func isDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

// StaticFileHandler creates a handler for static files with SPA support
func StaticFileHandler(staticDir string) http.HandlerFunc {
	fileServer := http.FileServer(http.Dir(staticDir))

	return func(w http.ResponseWriter, r *http.Request) {
		// Check if it's an API request
		if strings.HasPrefix(r.URL.Path, "/api/") {
			NotFoundHandler(w, r)
			return
		}

		// Add cache control headers
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")

		// Check if file exists
		path := staticDir + r.URL.Path
		_, err := os.Stat(path)

		// SPA routing: serve index.html for non-existent paths
		if os.IsNotExist(err) || isDir(path) {
			http.ServeFile(w, r, staticDir+"/index.html")
			return
		}

		// Serve the file
		fileServer.ServeHTTP(w, r)
	}
}
