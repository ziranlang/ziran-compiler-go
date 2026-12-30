package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", `read value; printf '%s:%s' "$NAME" "$value"; printf warning >&2`)
	cmd.Env = []string{"NAME=old", "NAME=current"}
	fmt.Println(cmd.String(), cmd.Environ())
	in, err := cmd.StdinPipe()
	must(err)
	out, err := cmd.StdoutPipe()
	must(err)
	diag, err := cmd.StderrPipe()
	must(err)
	must(cmd.Start())
	_, err = io.WriteString(in, "message\n")
	must(err)
	must(in.Close())
	body, err := io.ReadAll(out)
	must(err)
	warning, err := io.ReadAll(diag)
	must(err)
	fmt.Println(string(body), string(warning), cmd.Wait())
	cmd = exec.Command("/bin/sh", "-c", "printf hello; printf error >&2; exit 17")
	data, err := cmd.Output()
	exit := err.(*exec.ExitError)
	fmt.Println(string(data), string(exit.Stderr), exit.Error(), exit.ExitCode())
	data, err = exec.Command("/bin/sh", "-c", "printf a; printf b >&2").CombinedOutput()
	fmt.Println(string(data), err)
	fmt.Println(exec.Command("/bin/true").Run())
	cancel()
	fmt.Println(errors.Is(exec.CommandContext(ctx, "/bin/true").Run(), context.Canceled))
	_, err = exec.LookPath("/missing-ziran-command")
	failure := err.(*exec.Error)
	fmt.Println(failure.Error(), errors.Is(failure.Unwrap(), os.ErrNotExist))
}
