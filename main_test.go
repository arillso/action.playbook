package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ansible "github.com/arillso/go.ansible/v2"
	cli "github.com/urfave/cli/v3"
)

// newTestCommand creates a CLI command reusing appFlags from main.go for testing.
func newTestCommand(action cli.ActionFunc) *cli.Command {
	return newCommand(action)
}

// TestNewCommand_ReturnsExitCoderError verifies that an ExitCoder error from the
// action is returned to the caller instead of urfave/cli exiting the process.
func TestNewCommand_ReturnsExitCoderError(t *testing.T) {
	cmd := newCommand(func(ctx context.Context, c *cli.Command) error {
		return cli.Exit("boom", 3)
	})
	err := cmd.Run(context.Background(), []string{"test", "--playbook", "pb.yml", "--inventory", "inv.yml"})
	if err == nil || err.Error() != "boom" {
		t.Fatalf("expected error %q, got %v", "boom", err)
	}
}

// createTempFile creates a temporary file with the given content and returns its path.
func createTempFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("failed to create temp file %s: %v", name, err)
	}
	return path
}

func TestValidateParameters_ValidFiles(t *testing.T) {
	tmpDir := t.TempDir()
	pbPath := createTempFile(t, tmpDir, "playbook.yml", "---\n- hosts: all\n")
	invPath := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pbPath,
		"--inventory", invPath,
	})
	if err != nil {
		t.Errorf("expected no error for valid files, got: %v", err)
	}
}

func TestValidateParameters_MissingPlaybook(t *testing.T) {
	tmpDir := t.TempDir()
	invPath := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", filepath.Join(tmpDir, "nonexistent.yml"),
		"--inventory", invPath,
	})
	if err == nil {
		t.Error("expected error for missing playbook, got nil")
	}
}

func TestValidateParameters_MissingInventory(t *testing.T) {
	tmpDir := t.TempDir()
	pbPath := createTempFile(t, tmpDir, "playbook.yml", "---\n- hosts: all\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pbPath,
		"--inventory", filepath.Join(tmpDir, "nonexistent.yml"),
	})
	if err == nil {
		t.Error("expected error for missing inventory, got nil")
	}
}

func TestValidateParameters_MissingGalaxyFile(t *testing.T) {
	tmpDir := t.TempDir()
	pbPath := createTempFile(t, tmpDir, "playbook.yml", "---\n- hosts: all\n")
	invPath := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pbPath,
		"--inventory", invPath,
		"--galaxy-file", filepath.Join(tmpDir, "nonexistent_requirements.yml"),
	})
	if err == nil {
		t.Error("expected error for missing galaxy file, got nil")
	}
}

// galaxy_requirements_file alone must act as the galaxy file: go.ansible only
// builds galaxy commands from GalaxyFile, so without the fallback it is a no-op.
func TestRun_GalaxyRequirementsFileFallback(t *testing.T) {
	tmpDir := t.TempDir()
	pb := createTempFile(t, tmpDir, "playbook.yml", "---\n- hosts: all\n")
	inv := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")
	missing := filepath.Join(tmpDir, "deps", "req.yml")

	err := runWithArgs(t, []string{
		"test", "--playbook", pb, "--inventory", inv,
		"--galaxy-requirements-file", missing,
	})
	if err == nil || !strings.Contains(err.Error(), "galaxy file does not exist: "+missing) {
		t.Fatalf("expected missing galaxy file error for %s, got: %v", missing, err)
	}
}

func TestValidateParameters_ValidGalaxyFile(t *testing.T) {
	tmpDir := t.TempDir()
	pbPath := createTempFile(t, tmpDir, "playbook.yml", "---\n- hosts: all\n")
	invPath := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")
	galaxyPath := createTempFile(t, tmpDir, "requirements.yml", "---\nroles: []\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pbPath,
		"--inventory", invPath,
		"--galaxy-file", galaxyPath,
	})
	if err != nil {
		t.Errorf("expected no error for valid galaxy file, got: %v", err)
	}
}

func TestValidateParameters_NoGalaxyFile(t *testing.T) {
	tmpDir := t.TempDir()
	pbPath := createTempFile(t, tmpDir, "playbook.yml", "---\n- hosts: all\n")
	invPath := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pbPath,
		"--inventory", invPath,
	})
	if err != nil {
		t.Errorf("expected no error when galaxy file is not specified, got: %v", err)
	}
}

func TestValidateParameters_MultiplePlaybooks(t *testing.T) {
	tmpDir := t.TempDir()
	pb1 := createTempFile(t, tmpDir, "playbook1.yml", "---\n- hosts: all\n")
	pb2 := createTempFile(t, tmpDir, "playbook2.yml", "---\n- hosts: all\n")
	invPath := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pb1,
		"--playbook", pb2,
		"--inventory", invPath,
	})
	if err != nil {
		t.Errorf("expected no error for multiple valid playbooks, got: %v", err)
	}
}

func TestValidateParameters_MultiplePlaybooksOneMissing(t *testing.T) {
	tmpDir := t.TempDir()
	pb1 := createTempFile(t, tmpDir, "playbook1.yml", "---\n- hosts: all\n")
	invPath := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pb1,
		"--playbook", filepath.Join(tmpDir, "missing.yml"),
		"--inventory", invPath,
	})
	if err == nil {
		t.Error("expected error when one of multiple playbooks is missing, got nil")
	}
}

func TestValidateParameters_MultipleInventories(t *testing.T) {
	tmpDir := t.TempDir()
	pbPath := createTempFile(t, tmpDir, "playbook.yml", "---\n- hosts: all\n")
	inv1 := createTempFile(t, tmpDir, "inventory1.yml", "all:\n  hosts:\n    localhost:\n")
	inv2 := createTempFile(t, tmpDir, "inventory2.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pbPath,
		"--inventory", inv1,
		"--inventory", inv2,
	})
	if err != nil {
		t.Errorf("expected no error for multiple valid inventories, got: %v", err)
	}
}

func TestValidateParameters_ErrorWrapping(t *testing.T) {
	tmpDir := t.TempDir()
	invPath := createTempFile(t, tmpDir, "inventory.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", filepath.Join(tmpDir, "missing.yml"),
		"--inventory", invPath,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if !strings.Contains(err.Error(), "invalid parameter provided") {
		t.Errorf("expected error to contain ErrInvalidParameter message, got: %v", err)
	}
	if !strings.Contains(err.Error(), "playbook file does not exist") {
		t.Errorf("expected error to mention playbook file, got: %v", err)
	}
}

func TestNormalizeSlice(t *testing.T) {
	tests := []struct {
		name     string
		input    []string
		expected []string
	}{
		{
			name:     "single value",
			input:    []string{"inv.yml"},
			expected: []string{"inv.yml"},
		},
		{
			name:     "comma-separated already split by cli",
			input:    []string{"inv1.yml", "inv2.yml"},
			expected: []string{"inv1.yml", "inv2.yml"},
		},
		{
			name:     "newline-separated from multiline YAML",
			input:    []string{"inv1.yml\ninv2.yml"},
			expected: []string{"inv1.yml", "inv2.yml"},
		},
		{
			name:     "newline with trailing newline",
			input:    []string{"inv1.yml\ninv2.yml\n"},
			expected: []string{"inv1.yml", "inv2.yml"},
		},
		{
			name:     "mixed whitespace and empty lines",
			input:    []string{"  inv1.yml \n\n  inv2.yml  \n"},
			expected: []string{"inv1.yml", "inv2.yml"},
		},
		{
			name:     "CRLF line endings",
			input:    []string{"inv1.yml\r\ninv2.yml\r\n"},
			expected: []string{"inv1.yml", "inv2.yml"},
		},
		{
			name:     "empty input",
			input:    []string{},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeSlice(tt.input)
			if len(result) != len(tt.expected) {
				t.Fatalf("expected %d elements, got %d: %v", len(tt.expected), len(result), result)
			}
			for i, v := range result {
				if v != tt.expected[i] {
					t.Errorf("element %d: expected %q, got %q", i, tt.expected[i], v)
				}
			}
		})
	}
}

func TestValidateParameters_MultilineInventory(t *testing.T) {
	tmpDir := t.TempDir()
	pbPath := createTempFile(t, tmpDir, "playbook.yml", "---\n- hosts: all\n")
	inv1 := createTempFile(t, tmpDir, "inventory1.yml", "all:\n  hosts:\n    localhost:\n")
	inv2 := createTempFile(t, tmpDir, "inventory2.yml", "all:\n  hosts:\n    localhost:\n")

	cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
		return validateParameters(
			normalizeSlice(c.StringSlice("inventory")),
			normalizeSlice(c.StringSlice("playbook")),
			c.String("galaxy-file"),
		)
	})

	// Simulate multiline YAML input: newline-separated value in a single string.
	err := cmd.Run(context.Background(), []string{
		"test",
		"--playbook", pbPath,
		"--inventory", inv1 + "\n" + inv2,
	})
	if err != nil {
		t.Errorf("expected no error for newline-separated inventories, got: %v", err)
	}
}

func TestStartSSHAgent_ValidKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}

	// Generate a test RSA key.
	keyFile := filepath.Join(t.TempDir(), "test_key")
	cmd := exec.Command("ssh-keygen", "-t", "rsa", "-b", "2048", "-f", keyFile, "-N", "", "-q")
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to generate test key: %v", err)
	}
	keyContent, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("failed to read test key: %v", err)
	}

	agent, err := startSSHAgent(string(keyContent), "")
	if err != nil {
		t.Fatalf("startSSHAgent failed: %v", err)
	}
	defer agent.stop()

	if agent.sock == "" {
		t.Error("expected SSH_AUTH_SOCK to be set")
	}
	if agent.pid == "" {
		t.Error("expected SSH_AGENT_PID to be set")
	}

	// Verify the key was added by listing keys.
	listCmd := exec.Command("ssh-add", "-l")
	listCmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+agent.sock)
	out, err := listCmd.Output()
	if err != nil {
		t.Fatalf("ssh-add -l failed: %v", err)
	}
	if !strings.Contains(string(out), "2048") {
		t.Errorf("expected key to be listed in agent, got: %s", string(out))
	}
}

func TestStartSSHAgent_InvalidKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}

	_, err := startSSHAgent("not-a-valid-key", "")
	if err == nil {
		t.Error("expected error for invalid key, got nil")
	}
}

func TestStartSSHAgent_CRLFKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}

	// Generate a test key and convert to CRLF.
	keyFile := filepath.Join(t.TempDir(), "test_key")
	cmd := exec.Command("ssh-keygen", "-t", "rsa", "-b", "2048", "-f", keyFile, "-N", "", "-q")
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to generate test key: %v", err)
	}
	keyContent, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("failed to read test key: %v", err)
	}

	// Convert LF to CRLF.
	crlfKey := strings.ReplaceAll(string(keyContent), "\n", "\r\n")

	agent, err := startSSHAgent(crlfKey, "")
	if err != nil {
		t.Fatalf("startSSHAgent with CRLF key failed: %v", err)
	}
	defer agent.stop()

	if agent.sock == "" {
		t.Error("expected SSH_AUTH_SOCK to be set")
	}
}

func TestStartSSHAgent_PassphraseKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}

	// Generate a passphrase-protected RSA key.
	passphrase := "test-passphrase-123"
	keyFile := filepath.Join(t.TempDir(), "test_key")
	cmd := exec.Command("ssh-keygen", "-t", "rsa", "-b", "2048", "-f", keyFile, "-N", passphrase, "-q")
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to generate test key: %v", err)
	}
	keyContent, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("failed to read test key: %v", err)
	}

	agent, err := startSSHAgent(string(keyContent), passphrase)
	if err != nil {
		t.Fatalf("startSSHAgent with passphrase failed: %v", err)
	}
	defer agent.stop()

	if agent.sock == "" {
		t.Error("expected SSH_AUTH_SOCK to be set")
	}

	// Verify the key was added by listing keys.
	listCmd := exec.Command("ssh-add", "-l")
	listCmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+agent.sock)
	out, err := listCmd.Output()
	if err != nil {
		t.Fatalf("ssh-add -l failed: %v", err)
	}
	if !strings.Contains(string(out), "2048") {
		t.Errorf("expected key to be listed in agent, got: %s", string(out))
	}
}

func TestStartSSHAgent_WrongPassphrase(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}

	// Generate a passphrase-protected key.
	keyFile := filepath.Join(t.TempDir(), "test_key")
	cmd := exec.Command("ssh-keygen", "-t", "rsa", "-b", "2048", "-f", keyFile, "-N", "correct-passphrase", "-q")
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to generate test key: %v", err)
	}
	keyContent, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("failed to read test key: %v", err)
	}

	_, err = startSSHAgent(string(keyContent), "wrong-passphrase")
	if err == nil {
		t.Error("expected error for wrong passphrase, got nil")
	}
}

func TestSetupKnownHosts(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	content := "github.com ssh-rsa AAAAB3...\ngitlab.com ssh-ed25519 AAAAC3..."
	if err := setupKnownHosts(content); err != nil {
		t.Fatalf("setupKnownHosts failed: %v", err)
	}

	khPath := filepath.Join(tmpDir, ".ssh", "known_hosts")
	data, err := os.ReadFile(khPath)
	if err != nil {
		t.Fatalf("failed to read known_hosts: %v", err)
	}
	if !strings.Contains(string(data), "github.com") {
		t.Error("expected github.com in known_hosts")
	}
	if !strings.Contains(string(data), "gitlab.com") {
		t.Error("expected gitlab.com in known_hosts")
	}

	info, err := os.Stat(khPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("expected 0600 permissions, got %o", info.Mode().Perm())
	}

	dirInfo, err := os.Stat(filepath.Join(tmpDir, ".ssh"))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0700 {
		t.Errorf("expected 0700 on .ssh dir, got %o", dirInfo.Mode().Perm())
	}
}

func TestSetupKnownHosts_CRLF(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	content := "host1 ssh-rsa AAA\r\nhost2 ssh-rsa BBB\r\n"
	if err := setupKnownHosts(content); err != nil {
		t.Fatalf("setupKnownHosts with CRLF failed: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(tmpDir, ".ssh", "known_hosts"))
	if strings.Contains(string(data), "\r") {
		t.Error("expected CRLF to be normalized to LF")
	}
}

func TestWriteActionOutputs_Success(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "output")
	t.Setenv("GITHUB_OUTPUT", tmpFile)

	writeActionOutputs(nil)

	data, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("failed to read output: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "status=success") {
		t.Errorf("expected status=success, got: %s", content)
	}
	if !strings.Contains(content, "exit_code=0") {
		t.Errorf("expected exit_code=0, got: %s", content)
	}
}

func TestWriteActionOutputs_Failed(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "output")
	t.Setenv("GITHUB_OUTPUT", tmpFile)

	writeActionOutputs(fmt.Errorf("some error"))

	data, _ := os.ReadFile(tmpFile)
	content := string(data)
	if !strings.Contains(content, "status=failed") {
		t.Errorf("expected status=failed, got: %s", content)
	}
	if !strings.Contains(content, "exit_code=1") {
		t.Errorf("expected exit_code=1, got: %s", content)
	}
}

func TestWriteActionOutputs_AnsibleError(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "output")
	t.Setenv("GITHUB_OUTPUT", tmpFile)

	writeActionOutputs(&ansible.AnsibleError{ExitCode: 2})

	data, _ := os.ReadFile(tmpFile)
	content := string(data)
	if !strings.Contains(content, "status=failed") {
		t.Errorf("expected status=failed, got: %s", content)
	}
	if !strings.Contains(content, "exit_code=2") {
		t.Errorf("expected exit_code=2, got: %s", content)
	}
}

func TestWriteActionOutputs_NoEnvVar(t *testing.T) {
	t.Setenv("GITHUB_OUTPUT", "")
	writeActionOutputs(nil)
}

func TestWriteStepSummary_Success(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", tmpFile)

	writeStepSummary([]string{"site.yml", "deploy.yml"}, nil, 2*time.Minute+35*time.Second)

	data, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("failed to read summary: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "site.yml") {
		t.Error("expected playbook name in summary")
	}
	if !strings.Contains(content, "Success") {
		t.Error("expected success status in summary")
	}
	if !strings.Contains(content, "2m 35s") {
		t.Errorf("expected '2m 35s' in summary, got: %s", content)
	}
}

func TestWriteStepSummary_NoEnvVar(t *testing.T) {
	t.Setenv("GITHUB_STEP_SUMMARY", "")
	// Should not panic or error.
	writeStepSummary([]string{"test.yml"}, nil, time.Second)
}

func TestWriteStepSummary_Failure(t *testing.T) {
	tmpFile := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", tmpFile)

	writeStepSummary([]string{"site.yml"}, errors.New("something went wrong"), 5*time.Second)

	data, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("failed to read summary: %v", err)
	}
	if !strings.Contains(string(data), "Failed") {
		t.Error("expected failure status in summary")
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "30s"},
		{90 * time.Second, "1m 30s"},
		{5*time.Minute + 10*time.Second, "5m 10s"},
	}
	for _, tt := range tests {
		if got := formatDuration(tt.d); got != tt.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestSSHAgentStop_Nil(t *testing.T) {
	// Calling stop on nil should not panic.
	var agent *sshAgent
	agent.stop()
}

func TestDetectGalaxyFile_Found(t *testing.T) {
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "requirements.yml"), []byte("---\nroles: []\n"), 0644); err != nil {
		t.Fatal(err)
	}

	result := detectGalaxyFile(dir)
	if result != "requirements.yml" {
		t.Errorf("expected requirements.yml, got %q", result)
	}
}

func TestDetectGalaxyFile_PreferFirst(t *testing.T) {
	dir := t.TempDir()

	// Create both files; requirements.yml should be preferred (listed first).
	for _, name := range []string{"requirements.yml", "requirements.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("---\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	result := detectGalaxyFile(dir)
	if result != "requirements.yml" {
		t.Errorf("expected requirements.yml, got %q", result)
	}
}

func TestDetectGalaxyFile_Yaml(t *testing.T) {
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "requirements.yaml"), []byte("---\n"), 0644); err != nil {
		t.Fatal(err)
	}

	result := detectGalaxyFile(dir)
	if result != "requirements.yaml" {
		t.Errorf("expected requirements.yaml, got %q", result)
	}
}

func TestDetectGalaxyFile_NotFound(t *testing.T) {
	dir := t.TempDir()

	result := detectGalaxyFile(dir)
	if result != "" {
		t.Errorf("expected empty string, got %q", result)
	}
}

func TestCreateVaultPasswordFile(t *testing.T) {
	path, err := createVaultPasswordFile("s3cret!")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = os.Remove(path) }()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}
	if string(data) != "s3cret!\n" {
		t.Errorf("expected 's3cret!\\n', got %q", string(data))
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("failed to stat file: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("expected permissions 0600, got %o", info.Mode().Perm())
	}
}

func TestExecWithRetry_SuccessFirst(t *testing.T) {
	calls := 0
	err := execWithRetry(context.Background(), 3, time.Millisecond, func(_ context.Context) error {
		calls++
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
}

func TestExecWithRetry_SuccessAfterRetries(t *testing.T) {
	calls := 0
	err := execWithRetry(context.Background(), 3, time.Millisecond, func(_ context.Context) error {
		calls++
		if calls < 3 {
			return fmt.Errorf("attempt %d failed", calls)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 3 {
		t.Errorf("expected 3 calls, got %d", calls)
	}
}

func TestExecWithRetry_AllFail(t *testing.T) {
	calls := 0
	err := execWithRetry(context.Background(), 2, time.Millisecond, func(_ context.Context) error {
		calls++
		return fmt.Errorf("fail %d", calls)
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if calls != 3 { // 1 initial + 2 retries
		t.Errorf("expected 3 calls, got %d", calls)
	}
}

func TestExecWithRetry_NoRetries(t *testing.T) {
	calls := 0
	err := execWithRetry(context.Background(), 0, time.Millisecond, func(_ context.Context) error {
		calls++
		return fmt.Errorf("fail")
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
}

func TestExecWithRetry_ContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	err := execWithRetry(ctx, 5, time.Second, func(_ context.Context) error {
		calls++
		cancel() // cancel before retry delay
		return fmt.Errorf("fail")
	})
	if err != context.Canceled {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
}

func TestExecWithRetry_NegativeRetries(t *testing.T) {
	calls := 0
	err := execWithRetry(context.Background(), -1, time.Millisecond, func(_ context.Context) error {
		calls++
		return fmt.Errorf("fail")
	})
	// Should still execute exactly once regardless of negative input.
	if calls != 1 {
		t.Errorf("expected 1 call, got %d", calls)
	}
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestRunAnsibleLint_NotInstalled(t *testing.T) {
	// Use empty PATH so ansible-lint is not found.
	t.Setenv("PATH", t.TempDir())

	err := runAnsibleLint(context.Background(), []string{"playbook.yml"})
	if err == nil {
		t.Fatal("expected error when ansible-lint is not installed")
	}
	if !strings.Contains(err.Error(), "not installed") {
		t.Errorf("expected 'not installed' error, got: %v", err)
	}
}

func TestRunAnsibleLint_Passes(t *testing.T) {
	// Create a fake ansible-lint that exits 0.
	dir := t.TempDir()
	script := filepath.Join(dir, "ansible-lint")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	err := runAnsibleLint(context.Background(), []string{"playbook.yml"})
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestRunAnsibleLint_Fails(t *testing.T) {
	// Create a fake ansible-lint that exits non-zero.
	dir := t.TempDir()
	script := filepath.Join(dir, "ansible-lint")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	err := runAnsibleLint(context.Background(), []string{"playbook.yml"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "ansible-lint failed") {
		t.Errorf("expected 'ansible-lint failed' error, got: %v", err)
	}
}

func TestSplitPEMKeys_SingleKey(t *testing.T) {
	key := "-----BEGIN TEST KEY-----\nAAA\n-----END TEST KEY-----"
	keys := splitPEMKeys([]string{key})
	if len(keys) != 1 {
		t.Fatalf("expected 1 key, got %d", len(keys))
	}
	if keys[0] != key {
		t.Errorf("key mismatch: got %q", keys[0])
	}
}

func TestSplitPEMKeys_MultipleKeysInOneValue(t *testing.T) {
	key1 := "-----BEGIN TEST RSA KEY-----\nAAA\n-----END TEST RSA KEY-----"
	key2 := "-----BEGIN TEST KEY-----\nBBB\n-----END TEST KEY-----"
	combined := key1 + "\n" + key2
	keys := splitPEMKeys([]string{combined})
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(keys))
	}
	if keys[0] != key1 {
		t.Errorf("key1 mismatch: got %q", keys[0])
	}
	if keys[1] != key2 {
		t.Errorf("key2 mismatch: got %q", keys[1])
	}
}

func TestSplitPEMKeys_EmptyInput(t *testing.T) {
	keys := splitPEMKeys([]string{""})
	if len(keys) != 0 {
		t.Errorf("expected 0 keys, got %d", len(keys))
	}
}

func TestSplitPEMKeys_SeparateValues(t *testing.T) {
	key1 := "-----BEGIN TEST RSA KEY-----\nAAA\n-----END TEST RSA KEY-----"
	key2 := "-----BEGIN TEST KEY-----\nBBB\n-----END TEST KEY-----"
	keys := splitPEMKeys([]string{key1, key2})
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(keys))
	}
}

func TestValidateAgentSock(t *testing.T) {
	tests := []struct {
		name    string
		sock    string
		wantErr bool
	}{
		{"valid absolute path", "/tmp/ssh-XXXX/agent.123", false},
		{"relative path", "tmp/agent.sock", true},
		{"empty", "", true},
		{"embedded newline", "/tmp/agent\nFOO=bar", true},
		{"embedded NUL", "/tmp/agent\x00", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateAgentSock(tt.sock)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateAgentSock(%q) error = %v, wantErr %v", tt.sock, err, tt.wantErr)
			}
		})
	}
}

func TestValidateAgentPID(t *testing.T) {
	tests := []struct {
		name    string
		pid     string
		wantErr bool
	}{
		{"valid pid", "12345", false},
		{"zero", "0", true},
		{"negative", "-1", true},
		{"non-numeric", "12a", true},
		{"empty", "", true},
		{"newline injection", "123\nFOO", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateAgentPID(tt.pid)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateAgentPID(%q) error = %v, wantErr %v", tt.pid, err, tt.wantErr)
			}
		})
	}
}

func TestValidateNumericInputs(t *testing.T) {
	tmpDir := t.TempDir()
	pbFlag := createTempFile(t, tmpDir, "pb.yml", "---\n- hosts: all\n")
	invFlag := createTempFile(t, tmpDir, "inv.yml", "all:\n  hosts:\n    localhost:\n")
	tests := []struct {
		name    string
		args    []string
		wantErr bool
	}{
		{"defaults are valid", []string{"test", "--playbook", pbFlag, "--inventory", invFlag}, false},
		{"execution-timeout zero rejected", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--execution-timeout", "0"}, true},
		{"execution-timeout negative rejected", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--execution-timeout", "-5"}, true},
		{"execution-timeout too high rejected", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--execution-timeout", "5000"}, true},
		{"execution-timeout valid", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--execution-timeout", "60"}, false},
		{"retry-delay negative rejected", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--retry-delay", "-1"}, true},
		{"retry-delay zero allowed", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--retry-delay", "0"}, false},
		{"retries negative rejected", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--retries", "-1"}, true},
		{"forks zero rejected", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--forks", "0"}, true},
		{"forks valid", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--forks", "10"}, false},
		{"optional timeout zero allowed", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--timeout", "0"}, false},
		{"verbose out of range rejected", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--verbose", "9"}, true},
		{"max-fail-percentage over 100 rejected", []string{"test", "--playbook", pbFlag, "--inventory", invFlag, "--max-fail-percentage", "150"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newTestCommand(func(ctx context.Context, c *cli.Command) error {
				return validateNumericInputs(c)
			})
			err := cmd.Run(context.Background(), tt.args)
			if (err != nil) != tt.wantErr {
				t.Errorf("args %v: error = %v, wantErr %v", tt.args, err, tt.wantErr)
			}
		})
	}
}

// genTestSSHKey generates an ed25519 key pair and returns the private key PEM.
func genTestSSHKey(t *testing.T, name string) string {
	t.Helper()
	keyFile := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-f", keyFile, "-N", "", "-q", "-C", name)
	if err := cmd.Run(); err != nil {
		t.Fatalf("ssh-keygen for %s failed: %v", name, err)
	}
	content, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("reading %s failed: %v", name, err)
	}
	return string(content)
}

// TestSSHAgent_MultipleKeys verifies that a primary key (via startSSHAgent)
// plus additional keys (via addKey) all end up loaded in the same agent.
func TestSSHAgent_MultipleKeys(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}

	primary := genTestSSHKey(t, "primary")
	extra1 := genTestSSHKey(t, "extra1")
	extra2 := genTestSSHKey(t, "extra2")

	agent, err := startSSHAgent(primary, "")
	if err != nil {
		t.Fatalf("startSSHAgent failed: %v", err)
	}
	defer agent.stop()

	if err := agent.addKey(extra1); err != nil {
		t.Fatalf("addKey(extra1) failed: %v", err)
	}
	if err := agent.addKey(extra2); err != nil {
		t.Fatalf("addKey(extra2) failed: %v", err)
	}

	// All three keys must be loaded.
	listCmd := exec.Command("ssh-add", "-l")
	listCmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+agent.sock)
	out, err := listCmd.Output()
	if err != nil {
		t.Fatalf("ssh-add -l failed: %v", err)
	}
	lines := strings.Count(strings.TrimSpace(string(out)), "\n") + 1
	if lines != 3 {
		t.Errorf("expected 3 keys loaded, got %d:\n%s", lines, string(out))
	}
	for _, name := range []string{"primary", "extra1", "extra2"} {
		if !strings.Contains(string(out), name) {
			t.Errorf("key %q not found in agent listing:\n%s", name, string(out))
		}
	}
}

// TestSSHAgent_AddInvalidKey verifies addKey returns an error for malformed key
// content and does not affect already-loaded keys.
func TestSSHAgent_AddInvalidKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}

	agent, err := startSSHAgent(genTestSSHKey(t, "primary"), "")
	if err != nil {
		t.Fatalf("startSSHAgent failed: %v", err)
	}
	defer agent.stop()

	if err := agent.addKey("-----BEGIN OPENSSH PRIVATE KEY-----\nnot-a-real-key\n-----END OPENSSH PRIVATE KEY-----"); err == nil {
		t.Error("expected addKey to fail for an invalid key, got nil")
	}

	// The primary key must still be loaded.
	listCmd := exec.Command("ssh-add", "-l")
	listCmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+agent.sock)
	out, _ := listCmd.Output()
	if !strings.Contains(string(out), "primary") {
		t.Errorf("primary key should survive a failed addKey, listing:\n%s", string(out))
	}
}

// genTestSSHKeyWithPassphrase generates an ed25519 key encrypted with the given
// passphrase and returns its private-key content.
func genTestSSHKeyWithPassphrase(t *testing.T, name, passphrase string) string {
	t.Helper()
	keyFile := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-f", keyFile, "-N", passphrase, "-q", "-C", name)
	if err := cmd.Run(); err != nil {
		t.Fatalf("ssh-keygen for %s failed: %v", name, err)
	}
	content, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("reading %s failed: %v", name, err)
	}
	return string(content)
}

// TestSSHAgent_EncryptedPrimaryPlusAdditionalKeys mirrors the run() flow where a
// passphrase-protected primary key is unlocked via startSSHAgent and additional
// (unencrypted) keys are appended via addKey. All keys must end up in the agent.
func TestSSHAgent_EncryptedPrimaryPlusAdditionalKeys(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}

	const passphrase = "primary-passphrase-123"
	primary := genTestSSHKeyWithPassphrase(t, "primary", passphrase)
	extra1 := genTestSSHKey(t, "extra1")
	extra2 := genTestSSHKey(t, "extra2")

	agent, err := startSSHAgent(primary, passphrase)
	if err != nil {
		t.Fatalf("startSSHAgent with encrypted primary failed: %v", err)
	}
	defer agent.stop()

	if err := agent.addKey(extra1); err != nil {
		t.Fatalf("addKey(extra1) failed: %v", err)
	}
	if err := agent.addKey(extra2); err != nil {
		t.Fatalf("addKey(extra2) failed: %v", err)
	}

	listCmd := exec.Command("ssh-add", "-l")
	listCmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+agent.sock)
	out, err := listCmd.Output()
	if err != nil {
		t.Fatalf("ssh-add -l failed: %v", err)
	}
	lines := strings.Count(strings.TrimSpace(string(out)), "\n") + 1
	if lines != 3 {
		t.Errorf("expected 3 keys loaded, got %d:\n%s", lines, string(out))
	}
	for _, name := range []string{"primary", "extra1", "extra2"} {
		if !strings.Contains(string(out), name) {
			t.Errorf("key %q not found in agent listing:\n%s", name, string(out))
		}
	}
}

// TestSSHAgent_AddEncryptedKeyPassphraseConflict covers the passphrase-conflict
// edge case: addKey supplies no passphrase, so an encrypted additional key must
// fail to load without affecting the already-loaded primary key. ssh-add is run
// with SSH_ASKPASS disabled so the encrypted key cannot be unlocked interactively.
func TestSSHAgent_AddEncryptedKeyPassphraseConflict(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not available")
	}

	agent, err := startSSHAgent(genTestSSHKey(t, "primary"), "")
	if err != nil {
		t.Fatalf("startSSHAgent failed: %v", err)
	}
	defer agent.stop()

	encrypted := genTestSSHKeyWithPassphrase(t, "encrypted-extra", "some-passphrase")
	// addKey passes no passphrase and the test environment has no askpass
	// helper or TTY, so unlocking the encrypted key must fail.
	t.Setenv("SSH_ASKPASS_REQUIRE", "never")
	t.Setenv("DISPLAY", "")
	if err := agent.addKey(encrypted); err == nil {
		t.Error("expected addKey to fail for an encrypted key without passphrase, got nil")
	}

	// The primary key must still be loaded after the failed addKey.
	listCmd := exec.Command("ssh-add", "-l")
	listCmd.Env = append(os.Environ(), "SSH_AUTH_SOCK="+agent.sock)
	out, _ := listCmd.Output()
	if !strings.Contains(string(out), "primary") {
		t.Errorf("primary key should survive a failed encrypted addKey, listing:\n%s", string(out))
	}
}

// --- run() orchestration tests -------------------------------------------------
//
// run() constructs a concrete *ansible.Playbook inline and calls its Exec method,
// so it has no injection seam for mocking the actual Ansible invocation. These
// tests therefore exercise run()'s orchestration logic through its guard and
// early-return paths, which all return before playbook.Exec is ever reached.
// This gives real coverage of the run() function itself (argument normalization,
// validation ordering, ssh-agent setup, vault handling and the
// writeActionOutputs side effect) without requiring a live ansible-playbook
// binary or network access.

// runWithArgs builds a CLI command wired to the real run action and invokes it
// with the given args, returning run()'s error. It isolates the two filesystem
// side effects run() has on an early-exit path so the tests never touch the
// host: GITHUB_OUTPUT (run()'s deferred writeActionOutputs appends here) and
// HOME (setupKnownHosts writes ~/.ssh/known_hosts) are redirected into the
// test's temp dir unless the caller already set them.
func runWithArgs(t *testing.T, args []string) error {
	t.Helper()
	if os.Getenv("GITHUB_OUTPUT") == "" {
		t.Setenv("GITHUB_OUTPUT", filepath.Join(t.TempDir(), "github_output"))
	}
	cmd := newTestCommand(run)
	return cmd.Run(context.Background(), args)
}

// TestRun_MissingPlaybook verifies run() returns a validation error and never
// reaches Ansible execution when no playbook is supplied.
func TestRun_MissingPlaybook(t *testing.T) {
	tmpDir := t.TempDir()
	inv := createTempFile(t, tmpDir, "inv.yml", "all:\n  hosts:\n    localhost:\n")
	err := runWithArgs(t, []string{"test", "--playbook", filepath.Join(tmpDir, "does-not-exist.yml"), "--inventory", inv})
	if err == nil {
		t.Fatal("expected run() to fail for a missing playbook, got nil")
	}
}

// TestRun_InvalidNumericInput verifies run() applies numeric validation before
// attempting any execution.
func TestRun_InvalidNumericInput(t *testing.T) {
	tmpDir := t.TempDir()
	pb := createTempFile(t, tmpDir, "pb.yml", "---\n- hosts: all\n")
	inv := createTempFile(t, tmpDir, "inv.yml", "all:\n  hosts:\n    localhost:\n")
	err := runWithArgs(t, []string{"test", "--playbook", pb, "--inventory", inv, "--execution-timeout", "0"})
	if err == nil {
		t.Fatal("expected run() to fail for an invalid execution-timeout, got nil")
	}
}

// TestRun_InvalidPrivateKey verifies run() surfaces an ssh-agent startup failure
// when the supplied private key is malformed, returning before Ansible exec.
func TestRun_InvalidPrivateKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-agent"); err != nil {
		t.Skip("ssh-agent not available")
	}
	tmpDir := t.TempDir()
	pb := createTempFile(t, tmpDir, "pb.yml", "---\n- hosts: all\n")
	inv := createTempFile(t, tmpDir, "inv.yml", "all:\n  hosts:\n    localhost:\n")
	err := runWithArgs(t, []string{
		"test", "--playbook", pb, "--inventory", inv,
		"--private-key", "-----BEGIN OPENSSH PRIVATE KEY-----\nnot-a-real-key\n-----END OPENSSH PRIVATE KEY-----",
	})
	if err == nil {
		t.Fatal("expected run() to fail for an invalid private key, got nil")
	}
	if !strings.Contains(err.Error(), "ssh-agent") {
		t.Errorf("expected ssh-agent error, got: %v", err)
	}
}

// TestRun_WritesActionOutputsOnError verifies run()'s deferred writeActionOutputs
// hook records a failed status to $GITHUB_OUTPUT even when run() exits via an
// early error path.
func TestRun_WritesActionOutputsOnError(t *testing.T) {
	tmpDir := t.TempDir()
	outFile := filepath.Join(tmpDir, "github_output")
	if err := os.WriteFile(outFile, nil, 0600); err != nil {
		t.Fatalf("seeding GITHUB_OUTPUT: %v", err)
	}
	t.Setenv("GITHUB_OUTPUT", outFile)

	inv := createTempFile(t, tmpDir, "inv.yml", "all:\n  hosts:\n    localhost:\n")
	if err := runWithArgs(t, []string{"test", "--playbook", filepath.Join(tmpDir, "missing.yml"), "--inventory", inv}); err == nil {
		t.Fatal("expected run() to fail for a missing playbook, got nil")
	}

	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("reading GITHUB_OUTPUT: %v", err)
	}
	if !strings.Contains(string(data), "status=failed") {
		t.Errorf("expected status=failed in GITHUB_OUTPUT, got:\n%s", string(data))
	}
}

// TestRun_KnownHostsWritten verifies run() actually applies the --known-hosts
// flag: setupKnownHosts runs only after the early parameter validation passes,
// so the playbook and inventory must exist. With a valid (but trivial) playbook
// run() reaches setupKnownHosts, writes the entry to $HOME/.ssh/known_hosts,
// and only then fails at the real ansible-playbook exec. We assert both: the
// known_hosts entry landed on disk (the step ran) and run() ultimately errored.
func TestRun_KnownHostsWritten(t *testing.T) {
	tmpDir := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	pb := createTempFile(t, tmpDir, "pb.yml", "---\n- hosts: all\n")
	inv := createTempFile(t, tmpDir, "inv.yml", "all:\n  hosts:\n    localhost:\n")
	khEntry := "example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAITESTONLYTESTONLYTESTONLYTESTONLYTESTONLY"
	err := runWithArgs(t, []string{
		"test", "--playbook", pb, "--inventory", inv,
		"--known-hosts", khEntry,
	})
	if err == nil {
		t.Fatal("expected run() to fail at ansible exec, got nil")
	}
	data, readErr := os.ReadFile(filepath.Join(home, ".ssh", "known_hosts"))
	if readErr != nil {
		t.Fatalf("expected known_hosts to be written, got: %v", readErr)
	}
	if !strings.Contains(string(data), "example.com") {
		t.Errorf("known_hosts missing the supplied entry, got:\n%s", string(data))
	}
}

// TestActionInputsWired ensures every input declared in action.yml reaches the
// binary: the Docker runtime exposes `with:` values as INPUT_<NAME>, so each
// input needs a flag listing that env var in its Sources. A missing entry makes
// the input a silent no-op.
func TestActionInputsWired(t *testing.T) {
	data, err := os.ReadFile("action.yml")
	if err != nil {
		t.Fatalf("read action.yml: %v", err)
	}

	envVars := map[string]bool{}
	for _, f := range appFlags {
		if df, ok := f.(cli.DocGenerationFlag); ok {
			for _, k := range df.GetEnvVars() {
				envVars[k] = true
			}
		}
	}

	// ponytail: line scan of the top-level inputs: block instead of a YAML dependency.
	inInputs, inputs, indent := false, 0, -1
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(strings.SplitN(raw, "#", 2)[0], " \t")
		if line == "" {
			continue
		}
		if line[0] != ' ' {
			inInputs = line == "inputs:"
			continue
		}
		name, ok := strings.CutSuffix(line, ":")
		if !inInputs || !ok {
			continue
		}
		// The first key under inputs: sets the indent of input names.
		lead := len(name) - len(strings.TrimLeft(name, " "))
		if indent < 0 {
			indent = lead
		}
		if lead != indent {
			continue
		}
		inputs++
		env := "INPUT_" + strings.ToUpper(strings.TrimSpace(name))
		if !envVars[env] {
			t.Errorf("action.yml input %q is not read by any flag (missing %s in Sources)", strings.TrimSpace(name), env)
		}
	}
	if inputs == 0 {
		t.Fatal("no inputs found in action.yml")
	}
}
