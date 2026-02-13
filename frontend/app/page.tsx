'use client'

import { useState, useMemo, useEffect, useCallback } from 'react'
import { Header } from '@/components/header'
import { StatsSummary } from '@/components/stats-summary'
import { RepositoryCard } from '@/components/repository-card'

interface Vulnerability {
  id: string
  package: string
  severity: 'critical' | 'high' | 'medium' | 'low'
  version: string
  fixedVersion: string
  description: string
  score: number
}

interface Repository {
  id: string
  name: string
  size: string
  pulled: string
  tag: string
  source: string
  vulnerabilities: Vulnerability[]
}

interface Stats {
  totalImages: number
  totalVulnerabilities: number
  criticalCount: number
  lastScanned: string
}

export default function DashboardPage() {
  const [searchQuery, setSearchQuery] = useState('')
  const [repositories, setRepositories] = useState<Repository[]>([])
  const [stats, setStats] = useState<Stats>({
    totalImages: 0,
    totalVulnerabilities: 0,
    criticalCount: 0,
    lastScanned: 'Never',
  })
  const [loading, setLoading] = useState(true)
  const [isScanning, setIsScanning] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // Fetch repositories from API
  const fetchRepositories = useCallback(async () => {
    try {
      const response = await fetch('/api/repositories')
      if (response.ok) {
        const data = await response.json()
        if (Array.isArray(data) && data.length > 0) {
          setRepositories(data)
          prevRepositoriesRef.current = data
        }
      } else {
        console.error('Failed to fetch repositories:', response.status)
      }
    } catch (error) {
      console.error('Failed to fetch repositories:', error)
    }
  }, [])

  // Fetch stats from API
  const fetchStats = useCallback(async () => {
    try {
      const response = await fetch('/api/stats')
      if (response.ok) {
        const data = await response.json()
        setStats(data || {
          totalImages: 0,
          totalVulnerabilities: 0,
          criticalCount: 0,
          lastScanned: 'Never',
        })
      } else {
        console.error('Failed to fetch stats:', response.status)
      }
    } catch (error) {
      console.error('Failed to fetch stats:', error)
    }
  }, [])

  // Fetch scan status
  const fetchScanStatus = useCallback(async () => {
    try {
      const response = await fetch('/api/scan-status')
      if (response.ok) {
        const data = await response.json()
        setIsScanning(data.status === 'scanning')
      }
    } catch (error) {
      console.error('Failed to fetch scan status:', error)
    }
  }, [])

  // Trigger refresh
  const handleRefresh = useCallback(async () => {
    try {
      const response = await fetch('/api/refresh', { method: 'POST' })
      if (response.ok) {
        setIsScanning(true)
        setError(null)
        setRepositories([])
        setStats({
          totalImages: 0,
          totalVulnerabilities: 0,
          criticalCount: 0,
          lastScanned: 'Never',
        })
      } else {
        const data = await response.json().catch(() => ({}))
        setError(data.message || 'Failed to start scan')
      }
    } catch (error) {
      console.error('Failed to trigger refresh:', error)
      setError('Failed to connect to backend')
    }
  }, [])

  // Initial data load
  useEffect(() => {
    const loadData = async () => {
      setLoading(true)
      setError(null)
      try {
        await Promise.all([fetchRepositories(), fetchStats(), fetchScanStatus()])
      } catch (err) {
        console.error('Error loading data:', err)
        setError('Failed to load data')
      } finally {
        setLoading(false)
      }
    }
    loadData()
  }, [fetchRepositories, fetchStats, fetchScanStatus])

  // Poll for updates during scanning
  useEffect(() => {
    if (!isScanning) return

    const interval = setInterval(async () => {
      await fetchScanStatus()
      await fetchRepositories()
      await fetchStats()
    }, 3000)

    return () => clearInterval(interval)
  }, [isScanning, fetchScanStatus, fetchRepositories, fetchStats])

  // Poll for stats updates (Last Scanned timestamp)
  useEffect(() => {
    const interval = setInterval(async () => {
      await fetchStats()
    }, 60000)

    return () => clearInterval(interval)
  }, [fetchStats])

  const filteredImages = useMemo(() => {
    if (!repositories || !Array.isArray(repositories)) {
      return []
    }
    return repositories.filter((repo) =>
      repo?.name?.toLowerCase().includes(searchQuery.toLowerCase())
    )
  }, [repositories, searchQuery])

  const displayStats = useMemo(() => {
    if (searchQuery && filteredImages) {
      // Calculate stats for filtered results
      const totalVulnerabilities = filteredImages.reduce(
        (sum, repo) => sum + (repo?.vulnerabilities?.length || 0),
        0
      )
      const criticalCount = filteredImages.reduce(
        (sum, repo) =>
          sum +
          (repo?.vulnerabilities?.filter((v) => v?.severity === 'critical')?.length || 0),
        0
      )
      return {
        totalImages: filteredImages.length,
        totalVulnerabilities,
        criticalCount,
        lastScanned: stats?.lastScanned || 'Never',
      }
    }
    return stats
  }, [filteredImages, stats, searchQuery])

  if (loading) {
    return (
      <div className="min-h-screen bg-background">
        <div className="flex items-center justify-center h-screen">
          <div className="text-center">
            <div className="animate-spin rounded-full h-12 w-12 border-b-2 border-primary mx-auto mb-4"></div>
            <p className="text-muted-foreground">Loading...</p>
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen bg-background">
      <Header 
        searchQuery={searchQuery} 
        setSearchQuery={setSearchQuery} 
        onRefresh={handleRefresh}
        isScanning={isScanning}
      />

      <main className="max-w-6xl mx-auto px-4 py-8">
        {error && (
          <div className="bg-destructive/10 text-destructive rounded-lg p-4 mb-4">
            <p className="text-sm font-medium">{error}</p>
          </div>
        )}

        <StatsSummary {...displayStats} />

        <div className="space-y-3">
          {isScanning && (
            <div className="bg-muted dark:bg-white/5 rounded-lg p-4 text-center">
              <div className="animate-spin rounded-full h-6 w-6 border-b-2 border-primary mx-auto mb-2"></div>
              <p className="text-sm text-muted-foreground">Scan in progress. It may take a few minutes.</p>
            </div>
          )}

          {!isScanning && filteredImages && filteredImages.length > 0 ? (
            filteredImages.map((repo) => (
              <RepositoryCard key={repo?.id || Math.random()} {...repo} />
            ))
          ) : (
            !isScanning && (
              <div className="text-center py-12">
                <p className="text-sm text-muted-foreground">
                  {searchQuery ? 'No images found matching your search' : 'No images scanned yet. Click "rescan" button to start scanning.'}
                </p>
              </div>
            )
          )}
        </div>
      </main>
    </div>
  )
}
