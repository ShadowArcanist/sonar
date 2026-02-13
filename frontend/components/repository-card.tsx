'use client'

import { useState } from 'react'
import { Badge } from '@/components/ui/badge'
import { ChevronRight, ShieldAlert, AlertTriangle, Box } from 'lucide-react'
import { VulnerabilityTable } from './vulnerability-table'
import { cn } from '@/lib/utils'

interface Vulnerability {
  id: string
  Box: string
  severity: 'critical' | 'high' | 'medium' | 'low'
  version: string
  fixedVersion: string
  description: string
  score: number
}

interface RepositoryCardProps {
  name: string
  size: string
  pulled: string
  tag: string
  source: string
  vulnerabilities: Vulnerability[]
}

const severityConfig = {
  critical: {
    badge: 'bg-red-500/15 text-red-600 border-red-500/20 dark:bg-red-950/50 dark:text-red-300 dark:border-red-900',
    icon: ShieldAlert,
  },
  high: {
    badge: 'bg-orange-500/15 text-orange-600 border-orange-500/20 dark:bg-orange-950/50 dark:text-orange-300 dark:border-orange-900',
    icon: AlertTriangle,
  },
  medium: {
    badge: 'bg-yellow-500/15 text-yellow-600 border-yellow-500/20 dark:bg-yellow-950/50 dark:text-yellow-300 dark:border-yellow-900',
    icon: AlertTriangle,
  },
  low: {
    badge: 'bg-blue-500/15 text-blue-600 border-blue-500/20 dark:bg-blue-950/50 dark:text-blue-300 dark:border-blue-900',
    icon: AlertTriangle,
  },
}

export function RepositoryCard({
  name,
  size,
  pulled,
  tag,
  source,
  vulnerabilities,
}: RepositoryCardProps) {
  const [isExpanded, setIsExpanded] = useState(false)

  const criticalCount = vulnerabilities.filter((v) => v.severity === 'critical').length
  const highCount = vulnerabilities.filter((v) => v.severity === 'high').length
  const mediumCount = vulnerabilities.filter((v) => v.severity === 'medium').length
  const lowCount = vulnerabilities.filter((v) => v.severity === 'low').length

  const hasVulnerabilities = vulnerabilities.length > 0

  // Get highest severity for icon color
  const getHighestSeverity = (): 'critical' | 'high' | 'medium' | 'low' | 'none' => {
    if (!hasVulnerabilities) return 'none'
    if (criticalCount > 0) return 'critical'
    if (highCount > 0) return 'high'
    if (mediumCount > 0) return 'medium'
    return 'low'
  }

  const highestSeverity = getHighestSeverity()
  
  const severityIconColors = {
    none: 'text-green-600 dark:text-green-400',
    critical: 'text-red-600 dark:text-red-400',
    high: 'text-orange-600 dark:text-orange-400',
    medium: 'text-yellow-600 dark:text-yellow-400',
    low: 'text-blue-600 dark:text-blue-400',
  }

  return (
    <div className="border border-border rounded-lg overflow-hidden bg-card">
      <button
        onClick={() => setIsExpanded(!isExpanded)}
        className="w-full px-4 py-4 flex items-center justify-between hover:bg-secondary/50 transition-all duration-200"
      >
        <div className="flex items-center gap-4 flex-1 text-left">
          {/* Icon */}
          <div className="h-10 w-10 rounded-lg bg-secondary flex items-center justify-center shrink-0">
            <Box className={`h-5 w-5 ${severityIconColors[highestSeverity]}`} />
          </div>

          {/* Name & Tag */}
          <div className="flex-1 min-w-0">
            <p className="text-sm font-semibold truncate">{name}</p>
            <p className="text-xs text-muted-foreground mt-0.5">{tag}</p>
          </div>

          {/* Vulnerability Badges */}
          <div className="flex items-center gap-1.5 shrink-0">
            {!hasVulnerabilities ? (
              <Badge
                variant="outline"
                className="bg-green-500/10 text-green-600 border-green-500/20 dark:bg-green-950/50 dark:text-green-300 dark:border-green-900 text-xs"
              >
                ✓ Safe
              </Badge>
            ) : (
              <>
                {criticalCount > 0 && (
                  <Badge
                    variant="outline"
                    className={`${severityConfig.critical.badge} text-xs font-medium`}
                  >
                    {criticalCount} Critical
                  </Badge>
                )}
                {highCount > 0 && (
                  <Badge
                    variant="outline"
                    className={`${severityConfig.high.badge} text-xs font-medium`}
                  >
                    {highCount} High
                  </Badge>
                )}
                {mediumCount > 0 && (
                  <Badge
                    variant="outline"
                    className="bg-yellow-500/10 text-yellow-600 border-yellow-500/20 dark:bg-yellow-950/50 dark:text-yellow-300 dark:border-yellow-900 text-xs font-medium"
                  >
                    {mediumCount} Medium
                  </Badge>
                )}
                {lowCount > 0 && (
                  <Badge
                    variant="outline"
                    className="bg-blue-500/10 text-blue-600 border-blue-500/20 dark:bg-blue-950/50 dark:text-blue-300 dark:border-blue-900 text-xs font-medium"
                  >
                    {lowCount} Low
                  </Badge>
                )}
              </>
            )}
          </div>
          
          {/* Source Badge */}
          <div className="shrink-0 flex items-center">
            <Badge
              variant="outline"
              className="bg-gray-500/10 text-gray-600 border-gray-500/20 dark:bg-gray-900 dark:text-gray-400 dark:border-gray-700 text-xs h-6"
            >
              {source || 'Unknown'}
            </Badge>
          </div>
          
          {/* Metadata */}
          <div className="flex items-center gap-6 text-xs text-muted-foreground shrink-0">
            <div className="text-right">
              <p className="font-medium text-muted-foreground">{size}</p>
            </div>
          </div>
        </div>

        {/* Expand Icon */}
        <div className="ml-4 shrink-0">
          <ChevronRight
            className={cn(
              "h-5 w-5 text-muted-foreground transition-transform duration-200",
              isExpanded && "rotate-90"
            )}
          />
        </div>
      </button>

      {/* Expanded Content */}
      {isExpanded && (
        <div
          className={cn(
            "border-t border-border dark:bg-black/30 bg-secondary/50 overflow-hidden transition-all duration-300 ease-in-out",
            isExpanded ? "max-h-[1000px] opacity-100" : "max-h-0 opacity-0"
          )}
        >
          <div className="p-4">
            {hasVulnerabilities ? (
              <VulnerabilityTable vulnerabilities={vulnerabilities} />
            ) : (
              <div className="py-8 text-center">
                <div className="inline-flex items-center justify-center h-12 w-12 rounded-full bg-green-500/10 mb-3">
                  <svg
                    className="h-6 w-6 text-green-600 dark:text-green-400"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                  >
                    <path
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      strokeWidth={2}
                      d="M5 13l4 4L19 7"
                    />
                  </svg>
                </div>
                <p className="text-sm font-medium text-foreground">No vulnerabilities found</p>
                <p className="text-xs text-muted-foreground mt-1">
                  This image has passed all security checks
                </p>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
