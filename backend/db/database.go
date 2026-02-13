package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Vulnerability represents a security vulnerability
type Vulnerability struct {
	ID            string    `json:"id"`
	Package       string    `json:"package"`
	Severity      string    `json:"severity"`
	Version       string    `json:"version"`
	FixedVersion  string    `json:"fixedVersion"`
	Description   string    `json:"description"`
	Score         float64   `json:"score"`
	RepositoryID  string    `json:"repositoryId"`
	CreatedAt     time.Time `json:"createdAt"`
}

// Repository represents a Docker image/repository
type Repository struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	Size           string          `json:"size"`
	Pulled         string          `json:"pulled"`
	Tag            string          `json:"tag"`
	Source         string          `json:"source"`
	Vulnerabilities []Vulnerability `json:"vulnerabilities"`
	LastScanned    time.Time       `json:"lastScanned"`
	CreatedAt      time.Time       `json:"createdAt"`
}

// Stats represents dashboard statistics
type Stats struct {
	TotalImages           int    `json:"totalImages"`
	TotalVulnerabilities  int    `json:"totalVulnerabilities"`
	CriticalCount         int    `json:"criticalCount"`
	LastScanned           string `json:"lastScanned"`
}

// Database handles all database operations
type Database struct {
	db *sql.DB
}

// New creates a new Database instance
func New(dbPath string) (*Database, error) {
	// Create data directory if it doesn't exist
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	database := &Database{db: db}
	if err := database.initSchema(); err != nil {
		return nil, fmt.Errorf("failed to init schema: %w", err)
	}

	return database, nil
}

// Close closes the database connection
func (d *Database) Close() error {
	return d.db.Close()
}

// initSchema creates the database tables
func (d *Database) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS repositories (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		size TEXT,
		pulled TEXT,
		tag TEXT,
		source TEXT,
		last_scanned DATETIME,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS vulnerabilities (
		id TEXT PRIMARY KEY,
		package TEXT NOT NULL,
		severity TEXT NOT NULL,
		version TEXT,
		fixed_version TEXT,
		description TEXT,
		score REAL,
		repository_id TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (repository_id) REFERENCES repositories(id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_vuln_repo ON vulnerabilities(repository_id);
	CREATE INDEX IF NOT EXISTS idx_vuln_severity ON vulnerabilities(severity);
	`

	_, err := d.db.Exec(schema)
	return err
}

// ClearAll removes all repositories and vulnerabilities
func (d *Database) ClearAll() error {
	_, err := d.db.Exec("DELETE FROM vulnerabilities")
	if err != nil {
		return err
	}
	_, err = d.db.Exec("DELETE FROM repositories")
	return err
}

// SaveRepository saves a repository and its vulnerabilities
func (d *Database) SaveRepository(repo *Repository) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Insert or replace repository
	_, err = tx.Exec(
		`INSERT OR REPLACE INTO repositories (id, name, size, pulled, tag, source, last_scanned, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		repo.ID, repo.Name, repo.Size, repo.Pulled, repo.Tag, repo.Source, repo.LastScanned, repo.CreatedAt,
	)
	if err != nil {
		return err
	}

	// Delete existing vulnerabilities for this repository
	_, err = tx.Exec("DELETE FROM vulnerabilities WHERE repository_id = ?", repo.ID)
	if err != nil {
		return err
	}

	// Insert new vulnerabilities
	for _, vuln := range repo.Vulnerabilities {
		_, err = tx.Exec(
			`INSERT INTO vulnerabilities (id, package, severity, version, fixed_version, description, score, repository_id, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			vuln.ID, vuln.Package, vuln.Severity, vuln.Version, vuln.FixedVersion, vuln.Description, vuln.Score, repo.ID, vuln.CreatedAt,
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetAllRepositories retrieves all repositories with their vulnerabilities
func (d *Database) GetAllRepositories() ([]Repository, error) {
	rows, err := d.db.Query(`
		SELECT id, name, size, pulled, tag, source, last_scanned, created_at
		FROM repositories
		ORDER BY last_scanned DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	repos := []Repository{}
	for rows.Next() {
		var repo Repository
		err := rows.Scan(&repo.ID, &repo.Name, &repo.Size, &repo.Pulled, &repo.Tag, &repo.Source, &repo.LastScanned, &repo.CreatedAt)
		if err != nil {
			return nil, err
		}

		// Get vulnerabilities for this repository
		vulns, err := d.GetVulnerabilitiesByRepoID(repo.ID)
		if err != nil {
			return nil, err
		}
		repo.Vulnerabilities = vulns

		repos = append(repos, repo)
	}

	return repos, rows.Err()
}

// GetVulnerabilitiesByRepoID retrieves vulnerabilities for a specific repository
func (d *Database) GetVulnerabilitiesByRepoID(repoID string) ([]Vulnerability, error) {
	rows, err := d.db.Query(`
		SELECT id, package, severity, version, fixed_version, description, score, repository_id, created_at
		FROM vulnerabilities
		WHERE repository_id = ?
		ORDER BY 
			CASE severity
				WHEN 'critical' THEN 1
				WHEN 'high' THEN 2
				WHEN 'medium' THEN 3
				WHEN 'low' THEN 4
				ELSE 5
			END,
			score DESC
	`, repoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	vulns := []Vulnerability{}
	for rows.Next() {
		var vuln Vulnerability
		err := rows.Scan(&vuln.ID, &vuln.Package, &vuln.Severity, &vuln.Version, &vuln.FixedVersion, &vuln.Description, &vuln.Score, &vuln.RepositoryID, &vuln.CreatedAt)
		if err != nil {
			return nil, err
		}
		vulns = append(vulns, vuln)
	}

	return vulns, rows.Err()
}

// GetStats retrieves dashboard statistics
func (d *Database) GetStats() (*Stats, error) {
	stats := &Stats{}

	// Count repositories
	err := d.db.QueryRow("SELECT COUNT(*) FROM repositories").Scan(&stats.TotalImages)
	if err != nil {
		return nil, err
	}

	// Count vulnerabilities
	err = d.db.QueryRow("SELECT COUNT(*) FROM vulnerabilities").Scan(&stats.TotalVulnerabilities)
	if err != nil {
		return nil, err
	}

	// Count critical vulnerabilities
	err = d.db.QueryRow("SELECT COUNT(*) FROM vulnerabilities WHERE severity = 'critical'").Scan(&stats.CriticalCount)
	if err != nil {
		return nil, err
	}

	// Get last scanned time
	var lastScannedStr sql.NullString
	err = d.db.QueryRow("SELECT MAX(last_scanned) FROM repositories").Scan(&lastScannedStr)
	if err != nil {
		return nil, err
	}

	if lastScannedStr.Valid && lastScannedStr.String != "" {
		// Try multiple timestamp formats
		var lastScanned time.Time
		var err error
		
		// List of formats to try
		formats := []string{
			time.RFC3339,
			time.RFC3339Nano,
			"2006-01-02 15:04:05",
			"2006-01-02 15:04:05.999999999",
			"2006-01-02T15:04:05Z",
			"2006-01-02T15:04:05.999999999Z",
			"2006-01-02 15:04:05.999999999-07:00",
			"2006-01-02 15:04:05.999999999+00:00",
		}
		
		for _, format := range formats {
			lastScanned, err = time.Parse(format, lastScannedStr.String)
			if err == nil {
				break
			}
		}
		
		if err == nil {
			stats.LastScanned = formatRelativeTime(lastScanned)
		} else {
			// If we can't parse it, just show the raw timestamp
			stats.LastScanned = lastScannedStr.String
		}
	} else {
		stats.LastScanned = "Never"
	}

	return stats, nil
}

// formatRelativeTime formats a time as a relative string
func formatRelativeTime(t time.Time) string {
	duration := time.Since(t)

	if duration < time.Minute {
		return "Just now"
	} else if duration < time.Hour {
		minutes := int(duration.Minutes())
		if minutes == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", minutes)
	} else if duration < 24*time.Hour {
		hours := int(duration.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", hours)
	} else if duration < 30*24*time.Hour {
		days := int(duration.Hours() / 24)
		if days == 1 {
			return "1 day ago"
		}
		return fmt.Sprintf("%d days ago", days)
	} else {
		return t.Format("Jan 2, 2006")
	}
}
