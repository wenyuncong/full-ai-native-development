// Independent hash-chain verifier for the WP0-4 live-fire evidence.
//
// It re-derives every chainHash from the exported audit record types and the
// standard library encoding/json, without trusting the running gateway:
//
//	go run ./evidence/p0/shard-wp04/verifier -audit <path-to-audit.jsonl>
//
// Exit code 0 means the sequence is contiguous and every link recomputes.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
)

// persistedRecord mirrors audit.persistedRecord (unexported) by embedding
// audit.Record, so the evidence/result fields are promoted to the top level
// exactly as on disk and encoding/json produces the same byte sequence.
type persistedRecord struct {
	IdempotencyKey string `json:"idempotencyKey"`
	audit.Record
}

func main() {
	auditPath := flag.String("audit", "", "path to audit.jsonl")
	flag.Parse()
	if *auditPath == "" {
		fmt.Fprintln(os.Stderr, "missing required -audit path")
		os.Exit(2)
	}

	file, err := os.Open(*auditPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open audit:", err)
		os.Exit(2)
	}
	defer file.Close()

	var (
		scanner    = bufio.NewScanner(file)
		expected   int64 = 1
		latestHash string
		verified   int
	)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var entry persistedRecord
		if err := json.Unmarshal(line, &entry); err != nil {
			fmt.Fprintf(os.Stderr, "record %d: unmarshal: %v\n", expected, err)
			os.Exit(1)
		}
		evidence := entry.Record.Evidence

		if evidence.ChainSequence != expected {
			fmt.Fprintf(os.Stderr, "sequence broken: expected %d got %d\n",
				expected, evidence.ChainSequence)
			os.Exit(1)
		}
		if evidence.PreviousChainHash != latestHash {
			fmt.Fprintf(os.Stderr, "record %d: previousChainHash mismatch\n", expected)
			os.Exit(1)
		}

		storedHash := evidence.ChainHash
		// Recompute with the link fields blanked, exactly as the store does.
		entry.Record.Evidence.ChainHash = ""
		entry.Record.Evidence.ChainSignature = ""
		encoded, err := json.Marshal(entry)
		if err != nil {
			fmt.Fprintf(os.Stderr, "record %d: marshal: %v\n", expected, err)
			os.Exit(1)
		}
		sum := sha256.Sum256(encoded)
		actualHash := fmt.Sprintf("%x", sum[:])
		if actualHash != storedHash {
			fmt.Fprintf(os.Stderr, "record %d: chainHash mismatch\n", expected)
			os.Exit(1)
		}

		latestHash = storedHash
		verified++
		expected++
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "scan:", err)
		os.Exit(1)
	}
	fmt.Printf("chain valid: %d records, sequences 1-%d, latestHash=%s\n",
		verified, verified, latestHash)
}
