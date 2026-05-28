package mac

import (
	"os/exec"
	"strings"
	"time"
)

type Clipboard struct {
	original string
}

func SaveClipboard() (*Clipboard, error) {
	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return nil, err
	}
	return &Clipboard{original: string(out)}, nil
}

func (c *Clipboard) Restore() error {
	if c == nil {
		return nil
	}
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(c.original)
	return cmd.Run()
}

func (c *Clipboard) RestoreIfCurrent(expected string) error {
	if c == nil {
		return nil
	}
	current, err := ReadClipboard()
	if err != nil {
		return err
	}
	if current != expected {
		return nil
	}
	return c.Restore()
}

func ReadClipboard() (string, error) {
	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func WriteClipboard(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

func ClearClipboard() error {
	return WriteClipboard("")
}

func RestoreWithTimeoutIfCurrent(c *Clipboard, expected string, timeout time.Duration) error {
	done := make(chan error, 1)
	go func() {
		done <- c.RestoreIfCurrent(expected)
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return nil
	}
}
