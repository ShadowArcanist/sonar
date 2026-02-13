interface StatsSummaryProps {
  totalImages: number
  totalVulnerabilities: number
  criticalCount: number
  lastScanned: string
}

export function StatsSummary({
  totalImages,
  totalVulnerabilities,
  criticalCount,
  lastScanned,
}: StatsSummaryProps) {
  return (
    <div className="grid grid-cols-4 gap-6 mb-8">
      <div className="border-l border-muted pl-4">
        <p className="text-xs text-muted-foreground">Images</p>
        <p className="text-2xl font-semibold mt-1">{totalImages}</p>
      </div>

      <div className="border-l border-muted pl-4">
        <p className="text-xs text-muted-foreground">Vulnerabilities</p>
        <p className="text-2xl font-semibold mt-1">{totalVulnerabilities}</p>
      </div>

      <div className="border-l border-muted pl-4">
        <p className="text-xs text-muted-foreground">Critical</p>
        <p className="text-2xl font-semibold mt-1 text-red-400">{criticalCount}</p>
      </div>

      <div className="border-l border-muted pl-4">
        <p className="text-xs text-muted-foreground">Last Scanned</p>
        <p className="text-2xl font-semibold mt-1">{lastScanned}</p>
      </div>
    </div>
  )
}
