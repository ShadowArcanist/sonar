package scanner

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"time"

	"github.com/google/uuid"
	"sonar/db"
)

// TrivyReport represents the JSON output from Trivy
type TrivyReport struct {
	SchemaVersion int    `json:"SchemaVersion"`
	ArtifactName  string `json:"ArtifactName"`
	ArtifactType  string `json:"ArtifactType"`
	Metadata      struct {
		OS struct {
			Family string `json:"Family"`
			Name   string `json:"Name"`
		} `json:"OS"`
	} `json:"Metadata"`
	Results []struct {
		Target          string `json:"Target"`
		Class           string `json:"Class"`
		Type            string `json:"Type"`
		Vulnerabilities []struct {
			VulnerabilityID  string   `json:"VulnerabilityID"`
			PkgName          string   `json:"PkgName"`
			InstalledVersion string   `json:"InstalledVersion"`
			FixedVersion     string   `json:"FixedVersion"`
			Status           string   `json:"Status"`
			Severity         string   `json:"Severity"`
			Description      string   `json:"Description"`
			Title            string   `json:"Title"`
			CVSS             map[string]struct {
				V3Score float64 `json:"V3Score,omitempty"`
				V2Score float64 `json:"V2Score,omitempty"`
			} `json:"CVSS,omitempty"`
		} `json:"Vulnerabilities"`
	} `json:"Results"`
}

// Scanner handles vulnerability scanning using Trivy
type Scanner struct {
	debug bool
}

// ScanResult represents the result of a vulnerability scan
type ScanResult struct {
	Target          string
	Vulnerabilities []db.Vulnerability
	Error           error
}

// New creates a new Scanner instance
func New(debug bool) *Scanner {
	return &Scanner{
		debug: debug,
	}
}

// ScanImage scans a Docker image for vulnerabilities using Trivy CLI
func (s *Scanner) ScanImage(imageRef string) (*ScanResult, error) {
	// Run trivy command
	cmd := exec.Command(
		"trivy",
		"image",
		"--format", "json",
		"--scanners", "vuln",
		"--severity", "CRITICAL,HIGH,MEDIUM,LOW",
		"-q",
		imageRef,
	)

	output, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return &ScanResult{
				Target: imageRef,
				Error:  fmt.Errorf("trivy scan failed: %s", string(exitErr.Stderr)),
			}, nil
		}
		return &ScanResult{
			Target: imageRef,
			Error:  fmt.Errorf("failed to run trivy: %w", err),
		}, nil
	}

	// Parse JSON output
	var report TrivyReport
	if err := json.Unmarshal(output, &report); err != nil {
		return &ScanResult{
			Target: imageRef,
			Error:  fmt.Errorf("failed to parse trivy output: %w", err),
		}, nil
	}

	// Convert report to vulnerabilities
	vulns := s.convertReportToVulnerabilities(&report)

	return &ScanResult{
		Target:          imageRef,
		Vulnerabilities: vulns,
	}, nil
}

// convertReportToVulnerabilities converts Trivy report to our vulnerability format
func (s *Scanner) convertReportToVulnerabilities(report *TrivyReport) []db.Vulnerability {
	var vulnerabilities []db.Vulnerability
	now := time.Now()

	for _, result := range report.Results {
		for _, vuln := range result.Vulnerabilities {
			vulnerability := db.Vulnerability{
				ID:           vuln.VulnerabilityID,
				Package:      vuln.PkgName,
				Severity:     normalizeSeverity(vuln.Severity),
				Version:      vuln.InstalledVersion,
				FixedVersion: vuln.FixedVersion,
				Description:  formatDescription(vuln),
				Score:        getCVSSScore(vuln),
				CreatedAt:    now,
			}
			vulnerabilities = append(vulnerabilities, vulnerability)
		}
	}

	return vulnerabilities
}

// normalizeSeverity converts Trivy severity to our format
func normalizeSeverity(severity string) string {
	switch severity {
	case "CRITICAL":
		return "critical"
	case "HIGH":
		return "high"
	case "MEDIUM":
		return "medium"
	case "LOW":
		return "low"
	default:
		return "unknown"
	}
}

// formatDescription creates a description from vulnerability data
func formatDescription(vuln struct {
	VulnerabilityID  string   `json:"VulnerabilityID"`
	PkgName          string   `json:"PkgName"`
	InstalledVersion string   `json:"InstalledVersion"`
	FixedVersion     string   `json:"FixedVersion"`
	Status           string   `json:"Status"`
	Severity         string   `json:"Severity"`
	Description      string   `json:"Description"`
	Title            string   `json:"Title"`
	CVSS             map[string]struct {
		V3Score float64 `json:"V3Score,omitempty"`
		V2Score float64 `json:"V2Score,omitempty"`
	} `json:"CVSS,omitempty"`
}) string {
	if vuln.Description != "" {
		return fmt.Sprintf("%s: %s", vuln.VulnerabilityID, vuln.Description)
	}
	if vuln.Title != "" {
		return fmt.Sprintf("%s: %s", vuln.VulnerabilityID, vuln.Title)
	}
	return vuln.VulnerabilityID
}

// getCVSSScore extracts the CVSS score from vulnerability data
func getCVSSScore(vuln struct {
	VulnerabilityID  string   `json:"VulnerabilityID"`
	PkgName          string   `json:"PkgName"`
	InstalledVersion string   `json:"InstalledVersion"`
	FixedVersion     string   `json:"FixedVersion"`
	Status           string   `json:"Status"`
	Severity         string   `json:"Severity"`
	Description      string   `json:"Description"`
	Title            string   `json:"Title"`
	CVSS             map[string]struct {
		V3Score float64 `json:"V3Score,omitempty"`
		V2Score float64 `json:"V2Score,omitempty"`
	} `json:"CVSS,omitempty"`
}) float64 {
	// Try CVSS v3 first
	for _, cvss := range vuln.CVSS {
		if cvss.V3Score != 0 {
			return cvss.V3Score
		}
		if cvss.V2Score != 0 {
			return cvss.V2Score
		}
	}

	// Fallback to severity-based score
	switch vuln.Severity {
	case "CRITICAL":
		return 9.0
	case "HIGH":
		return 7.5
	case "MEDIUM":
		return 5.0
	case "LOW":
		return 2.0
	default:
		return 0.0
	}
}

// ScanAndStore scans an image and stores results in the database
func (s *Scanner) ScanAndStore(database *db.Database, imageName, imageTag, source, size string) (*db.Repository, error) {
	imageRef := fmt.Sprintf("%s:%s", imageName, imageTag)
	
	result, err := s.ScanImage(imageRef)
	if err != nil {
		return nil, err
	}

	if result.Error != nil {
		return nil, result.Error
	}

	// Create repository record
	now := time.Now()
	repo := &db.Repository{
		ID:              uuid.New().String(),
		Name:            imageName,
		Tag:             imageTag,
		Size:            size,
		Pulled:          "Scanned",
		Source:          source,
		LastScanned:     now,
		CreatedAt:       now,
		Vulnerabilities: result.Vulnerabilities,
	}

	// Assign repository ID to vulnerabilities
	for i := range repo.Vulnerabilities {
		repo.Vulnerabilities[i].ID = uuid.New().String()
		repo.Vulnerabilities[i].RepositoryID = repo.ID
	}

	// Save to database
	if err := database.SaveRepository(repo); err != nil {
		return nil, fmt.Errorf("failed to save repository: %w", err)
	}

	return repo, nil
}
