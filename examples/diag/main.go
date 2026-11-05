package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
)

func main() {
	path := os.Getenv("AI_KERNEL_ASSET_REGISTRY")
	fmt.Println("registry path:", path)
	catalog, err := assets.Inspect(path)
	if err != nil {
		fmt.Println("inspect error:", err)
		os.Exit(1)
	}
	for _, s := range catalog.Sources {
		b, _ := json.Marshal(s)
		fmt.Println(string(b))
	}
}
