package main

import (
	"fmt"
	"net/http"
	"os"

	"sonar/db"
	"sonar/docker"
	"sonar/handlers"
	"sonar/registry"
	"sonar/scanner"
)

const (
	defaultPort       = "8000"
	defaultDBPath     = "./data/scans.db"
	dockerSocketPath  = "/var/run/docker.sock"
	staticDir         = "./static"
)

func main() {
	// Get environment variables
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	registryURL := os.Getenv("REGISTRY_URL")

	// Validate that at least one source is available
	hasDocker := false
	hasRegistry := false

	// Check if Docker socket exists
	if _, err := os.Stat(dockerSocketPath); err == nil {
		hasDocker = true
	}

	// Check if registry URL is provided
	if registryURL != "" {
		hasRegistry = true
	}

	if !hasDocker && !hasRegistry {
		fmt.Println("ERROR: No image source configured.")
		fmt.Println("Please provide either:")
		fmt.Println("  - Docker socket mounted at /var/run/docker.sock")
		fmt.Println("  - REGISTRY_URL environment variable")
		fmt.Println("\nExample:")
		fmt.Println("  docker run -v /var/run/docker.sock:/var/run/docker.sock:ro sonar")
		fmt.Println("  docker run -e REGISTRY_URL=https://registry.example.com sonar")
		os.Exit(1)
	}

	// Initialize database
	fmt.Println("Initializing database...")
	database, err := db.New(defaultDBPath)
	if err != nil {
		fmt.Printf("Failed to initialize database: %v\n", err)
		os.Exit(1)
	}
	defer database.Close()

	// Initialize scanner
	fmt.Println("Initializing scanner...")
	scan := scanner.New(false)

	// Initialize Docker client if socket exists
	var dockerCli *docker.Client
	if hasDocker {
		fmt.Println("Connecting to Docker socket...")
		dockerCli, err = docker.NewClient(dockerSocketPath)
		if err != nil {
			fmt.Printf("Warning: Failed to connect to Docker: %v\n", err)
		} else {
			if dockerCli.IsAvailable() {
				fmt.Println("Docker connection established")
			} else {
				fmt.Println("Warning: Docker not available")
				dockerCli.Close()
				dockerCli = nil
			}
		}
	}

	// Initialize Registry client if URL provided
	var registryCli *registry.Client
	if hasRegistry {
		fmt.Printf("Connecting to registry: %s\n", registryURL)
		registryCli, err = registry.NewClient(registryURL)
		if err != nil {
			fmt.Printf("Warning: Failed to connect to registry: %v\n", err)
		} else {
			fmt.Println("Registry connection established")
		}
	}

	// Initialize handlers
	handlers.Init(database, scan, dockerCli, registryCli)

	// Set up routes
	mux := http.NewServeMux()
	handlers.SetupRoutes(mux)

	// Static file serving
	mux.HandleFunc("/", handlers.StaticFileHandler(staticDir))

	fmt.Printf("\nServer starting on http://localhost:%s\n", port)
	fmt.Printf("Static files directory: %s\n", staticDir)
	fmt.Printf("Database: %s\n", defaultDBPath)
	
	if dockerCli != nil {
		fmt.Println("Docker source: enabled")
	} else {
		fmt.Println("Docker source: disabled")
	}
	
	if registryCli != nil {
		fmt.Printf("Registry source: %s\n", registryURL)
	} else {
		fmt.Println("Registry source: disabled")
	}

	fmt.Println("\nPress Ctrl+C to stop the server")

	if err := http.ListenAndServe(":"+port, mux); err != nil {
		fmt.Printf("Server error: %v\n", err)
		os.Exit(1)
	}
}
