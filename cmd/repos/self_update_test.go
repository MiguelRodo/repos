package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestSelfUpdateCommand(t *testing.T) {
	if os.Getenv("REPOS_TEST_SELF_UPDATE") == "1" {
		os.Args = append([]string{"repos", "self-update"}, os.Args[3:]...)
		main()
		return
	}
	for _, tc := range []struct {
		arg, want string
		ok        bool
	}{
		{"--help", "repos self-update", true},
		{"--version=2.10.0-rc1", "self-update", false},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSelfUpdateCommand$", "--", tc.arg)
		cmd.Env = append(os.Environ(), "REPOS_TEST_SELF_UPDATE=1")
		output, err := cmd.CombinedOutput()
		if (err == nil) != tc.ok || !strings.Contains(string(output), tc.want) {
			t.Errorf("self-update %s: %v, %s", tc.arg, err, output)
		}
	}
}
