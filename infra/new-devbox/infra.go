package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/Jenish-1235/dsbox/internal/newdevbox"
	"github.com/Jenish-1235/dsbox/internal/sysexec"
)

// infra runs the justfile's infra recipes for one ops folder, so a devbox
// made here is planned and applied exactly as one made by hand.
type infra struct {
	repo string // the dsbox checkout, where the justfile is
	ops  string // the private ops folder
}

// The paths below are the ones the justfile's recipes build from the ops
// folder, written the same way so they compare equal.

func (i infra) tfvarsPath(name string) string { return i.ops + "/envs/" + name + ".tfvars" }

func (i infra) planPath(name string) string { return i.ops + "/" + name + ".tfplan" }

func (i infra) statePath() string { return i.ops + "/state/terraform.tfstate" }

// initNeeded reports whether this checkout's OpenTofu isn't set up yet, or
// keeps its state in another ops folder: planning there would read (and
// later write) the wrong state.
func (i infra) initNeeded() bool {
	b, err := os.ReadFile(filepath.Join(i.repo, "infra", ".terraform", "terraform.tfstate"))
	if err != nil {
		return true
	}
	var backend struct {
		Backend struct {
			Config struct {
				Path string `json:"path"`
			} `json:"config"`
		} `json:"backend"`
	}
	return json.Unmarshal(b, &backend) != nil || backend.Backend.Config.Path != i.statePath()
}

func (i infra) init(ctx context.Context) error {
	return i.just(ctx, "infra-init")
}

// plan runs just infra-plan and reads the plan it saved.
func (i infra) plan(ctx context.Context, name string) (newdevbox.Plan, error) {
	if err := i.just(ctx, "infra-plan", name); err != nil {
		return newdevbox.Plan{}, err
	}
	show, err := sysexec.Output(ctx, filepath.Join(i.repo, "infra"), "tofu", "show", "-json", i.planPath(name))
	if err != nil {
		return newdevbox.Plan{}, err
	}
	return newdevbox.ReadPlan([]byte(show))
}

// apply runs just infra-apply with its output on the terminal: it takes
// minutes, and the operator should see each resource as it is made.
func (i infra) apply(ctx context.Context, name string) error {
	cmd := i.command(ctx, "infra-apply", name)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("just infra-apply %s: %w", name, err)
	}
	return nil
}

// just runs a recipe and keeps its output, which is shown only when it fails:
// a whole plan is too long to read here, and tofu show prints it again.
func (i infra) just(ctx context.Context, args ...string) error {
	var out bytes.Buffer
	cmd := i.command(ctx, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("just %s failed: %w\n%s", args[0], err, out.Bytes())
	}
	return nil
}

// command runs just with this ops folder whatever .env says (the
// environment wins over .env), and with OpenTofu told never to prompt, as
// its output is captured.
func (i infra) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "just", args...)
	cmd.Dir = i.repo
	cmd.Env = append(os.Environ(), "DEVBOX_OPS="+i.ops, "TF_INPUT=0")
	return cmd
}

// writeFile writes the tfvars file, readable only by the operator as it
// names their account. Without replace it never overwrites, even a file
// that appeared since it was checked.
func writeFile(path string, data []byte, replace bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if replace {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
