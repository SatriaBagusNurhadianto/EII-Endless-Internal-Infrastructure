package engine

import (
	"os/exec"
	"strings"
	"testing"
)

const moduleRoot = "github.com/SatriaBagusNurhadianto/EII-Endless-Internal-Infrastructure"

func TestDependencyBoundaries(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}}|{{join .Imports \" \"}}", moduleRoot+"/...").Output()
	if err != nil {
		t.Fatal(err)
	}
	allowedDomains := map[string]bool{
		moduleRoot + "/core":      true,
		moduleRoot + "/provider":  true,
		moduleRoot + "/tool":      true,
		moduleRoot + "/history":   true,
		moduleRoot + "/memory":    true,
		moduleRoot + "/execution": true,
	}
	builtins := []string{"provider/ollama", "provider/openai", "history/inmemory", "memory/inmemory"}

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		pkg := parts[0]
		imports := strings.Fields(strings.TrimSpace(parts[1]))
		name := strings.TrimPrefix(pkg, moduleRoot+"/")

		isStdlib := func(imp string) bool { return !strings.HasPrefix(imp, moduleRoot+"/") }

		switch name {
		case "core":
			for _, imp := range imports {
				if strings.HasPrefix(imp, moduleRoot+"/") {
					t.Errorf("core must import only stdlib, imports %s", imp)
				}
			}
		case "provider", "tool", "history", "memory", "execution":
			for _, imp := range imports {
				if !isStdlib(imp) && !strings.HasSuffix(imp, "/core") && imp != moduleRoot+"/core" && imp != pkg {
					if strings.HasPrefix(imp, moduleRoot+"/") && !strings.HasPrefix(imp, name+"/") && imp != moduleRoot+"/"+name {
						t.Errorf("%s must import only core + stdlib, imports %s", name, imp)
					}
				}
			}
		case "internal/engine":
			for _, imp := range imports {
				if !isStdlib(imp) {
					if !allowedDomains[imp] {
						t.Errorf("internal/engine imports %s; only core + domain allowed", imp)
					}
				}
			}
		case "eii", "":
			for _, imp := range imports {
				if strings.Contains(imp, "/internal/") {
					t.Errorf("root eii must not expose internal; imports %s", imp)
				}
				for _, b := range builtins {
					if imp == moduleRoot+"/"+b {
						t.Errorf("root eii must not import built-in %s", imp)
					}
				}
			}
		}
	}
}
