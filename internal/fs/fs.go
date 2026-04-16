package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func EnsureDir(path string) error {
	return os.MkdirAll(path, 0o755)
}

func FindFlowSpecDir(start string) (string, error) {
	abs, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(abs, "agentflow")
		st, err := os.Stat(candidate)
		if err == nil && st.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			break
		}
		abs = parent
	}
	return "", fmt.Errorf("cannot find agentflow/ from %s", start)
}

func UpdateManagedBlock(path, newContent, startMarker, endMarker string) error {
	block := startMarker + "\n" + strings.TrimSpace(newContent) + "\n" + endMarker + "\n"
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return os.WriteFile(path, []byte(block), 0o644)
		}
		return err
	}
	s := string(b)
	si := strings.Index(s, startMarker)
	ei := strings.Index(s, endMarker)
	if si < 0 || ei < 0 || ei < si {
		if !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		s += "\n" + block
		return os.WriteFile(path, []byte(s), 0o644)
	}
	repl := s[:si] + block + s[ei+len(endMarker):]
	return os.WriteFile(path, []byte(repl), 0o644)
}
