'use client'

import { useState, useRef, useEffect } from 'react'
import { RefreshCw, Search, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ThemeToggle } from "./theme-toggle"

interface HeaderProps {
  searchQuery: string
  setSearchQuery: (query: string) => void
  onRefresh?: () => void
  isScanning?: boolean
}

export function Header({ searchQuery, setSearchQuery, onRefresh, isScanning }: HeaderProps) {
  const [isSearchExpanded, setIsSearchExpanded] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)
  const searchButtonRef = useRef<HTMLButtonElement>(null)

  const handleRefresh = () => {
    if (onRefresh) {
      onRefresh()
    }
  }

  const toggleSearch = () => {
    if (isSearchExpanded) {
      setIsSearchExpanded(false)
      setSearchQuery('')
    } else {
      setIsSearchExpanded(true)
      setTimeout(() => {
        inputRef.current?.focus()
      }, 100)
    }
  }

  // Close search when clicking outside
  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      const target = event.target as Node
      // Don't close if clicking on the input or search button
      if (inputRef.current?.contains(target) || searchButtonRef.current?.contains(target)) {
        return
      }
      if (searchQuery === '') {
        setIsSearchExpanded(false)
      }
    }

    document.addEventListener('mousedown', handleClickOutside)
    return () => {
      document.removeEventListener('mousedown', handleClickOutside)
    }
  }, [searchQuery])

  return (
    <header className="border-b border-border bg-background sticky top-0 z-10">
      <div className="max-w-6xl mx-auto px-4 py-6 flex items-center justify-between">
        <div className="flex items-center gap-3">
          <h1 className="text-lg font-bold text-foreground">Sonar</h1>
        </div>
        <div className="flex items-center gap-4">
          {/* Expandable Search */}
          <div className="relative flex items-center">
            <div
              className={`flex items-center transition-all duration-300 ease-in-out overflow-hidden ${
                isSearchExpanded ? 'w-56 opacity-100' : 'w-0 opacity-0'
              }`}
            >
              <Input
                ref={inputRef}
                type="text"
                placeholder="Search images..."
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="h-9 w-full pr-8"
              />
              {searchQuery && (
                <Button
                  variant="ghost"
                  size="icon"
                  className="absolute right-0 h-9 w-9"
                  onClick={() => setSearchQuery('')}
                >
                  <X className="h-4 w-4" />
                  <span className="sr-only">Clear search</span>
                </Button>
              )}
            </div>
            <Button
              ref={searchButtonRef}
              variant="outline"
              size="icon"
              onClick={toggleSearch}
              className={`h-9 w-9 transition-all duration-300 ${
                isSearchExpanded ? 'ml-2' : 'ml-0'
              }`}
            >
              <Search className="h-4 w-4" />
              <span className="sr-only">Search</span>
            </Button>
          </div>

          <Button
            variant="outline"
            size="icon"
            onClick={handleRefresh}
            disabled={isScanning}
            className="h-9 w-9"
          >
            <RefreshCw 
              className={`h-4 w-4 ${isScanning ? 'animate-spin' : ''}`} 
            />
            <span className="sr-only">Refresh</span>
          </Button>
          <ThemeToggle />
        </div>
      </div>
    </header>
  )
}
