package tests

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type domainMeta struct {
	Name         string `json:"name"`
	Dependencies []struct {
		Domain string `json:"domain"`
	} `json:"dependencies"`
}

func TestDomainBoundariesAndMetadata(t *testing.T) {
	domainsRoot := filepath.Join("..", "domains")
	entries, err := os.ReadDir(domainsRoot)
	if err != nil {
		t.Fatalf("failed to read domains dir: %v", err)
	}

	knownDomains := map[string]domainMeta{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		metaBytes, err := os.ReadFile(filepath.Join(domainsRoot, entry.Name(), "metadata.json"))
		if err != nil {
			t.Fatalf("domain %s missing metadata.json: %v", entry.Name(), err)
		}
		var meta domainMeta
		if err := json.Unmarshal(metaBytes, &meta); err != nil {
			t.Fatalf("domain %s invalid metadata.json: %v", entry.Name(), err)
		}
		knownDomains[entry.Name()] = meta
	}

	for domainName, meta := range knownDomains {
		allowedDeps := map[string]bool{domainName: true}
		for _, dep := range meta.Dependencies {
			if _, exists := knownDomains[dep.Domain]; !exists {
				t.Errorf("domain %s declares unknown dependency %q", domainName, dep.Domain)
			}
			allowedDeps[dep.Domain] = true
		}

		domainDir := filepath.Join(domainsRoot, domainName)
		_ = filepath.Walk(domainDir, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			fset := token.NewFileSet()
			fileAST, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if parseErr != nil {
				t.Errorf("parse error in %s: %v", path, parseErr)
				return nil
			}
			for _, imp := range fileAST.Imports {
				importPath := strings.Trim(imp.Path.Value, `"`)
				const prefix = "github.com/humphrey-de-conqueror/bitforge-backend/domains/"
				if !strings.HasPrefix(importPath, prefix) {
					continue
				}
				rest := strings.TrimPrefix(importPath, prefix)
				parts := strings.Split(rest, "/")
				targetDomain := parts[0]

				if !allowedDeps[targetDomain] {
					t.Errorf("BOUNDARY VIOLATION in %s: imports undeclared domain %q", path, targetDomain)
				}
				if targetDomain != domainName && (len(parts) < 2 || parts[1] != "api") {
					t.Errorf("BOUNDARY VIOLATION in %s: cross-domain import %q must only target /api/", path, importPath)
				}
			}
			return nil
		})
	}
}