#!/usr/bin/env bash
# Runs ChatGo's core performance benchmarks. Results are indicative; run on a
# quiet machine and compare commit-to-commit.
set -euo pipefail
cd "$(dirname "$0")/.."
go test ./internal/llm -run '^$' -bench 'Benchmark(ProjectConversation200|EstimateTokens200|SummaryInput200)' -benchmem "$@"
go test ./internal/msgindex -run '^$' -bench 'Benchmark(IndexConversation100|SearchIndex)' -benchmem "$@"
go test ./internal/memory -run '^$' -bench 'BenchmarkMemorySearch2000' -benchmem "$@"
go test ./pkg/models -run '^$' -bench 'BenchmarkSaveConversation|BenchmarkLoadConversation' -benchmem "$@" 2>/dev/null || true
