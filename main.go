// Alvéole keeps one separate Claude Desktop per account. Unofficial, not affiliated with Anthropic.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Valar-D0haeris/alveole/internal/app"
	"github.com/Valar-D0haeris/alveole/internal/i18n"
	"github.com/Valar-D0haeris/alveole/internal/platform"
	"github.com/Valar-D0haeris/alveole/internal/ui"
)

var version = "dev"

func main() {
	root := flag.String("root", platform.DataDir(), "folder of the profiles")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "alveole [--root folder] [launch <id> | link <url> | install | uninstall | version]")
	}
	flag.Parse()
	if err := run(*root, flag.Args()); err != nil {
		e := app.Explain(err)
		platform.Alert(i18n.T(platform.Language(), e.Key, e.Arg))
		os.Exit(1)
	}
}

func run(root string, args []string) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if strings.ContainsAny(root, "\"\r\n") {
		return fmt.Errorf("unusable folder name: %q", root)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	a := app.New(root, exe)
	command, value := "", ""
	if len(args) > 0 {
		command = args[0]
	}
	if len(args) > 1 {
		value = args[1]
	}
	switch command {
	case "":
		installed := filepath.Join(root, "app", filepath.Base(exe))
		if !strings.EqualFold(exe, installed) {
			if !platform.Ask(i18n.T(a.Language, "installAsk", "")) {
				return nil
			}
			if err := a.Install(); err != nil {
				return err
			}
		}
		return ui.New(a, "").Run()
	case "ui": // without installing, for development
		return ui.New(a, "").Run()
	case "launch":
		return a.Launch(value)
	case "link":
		if err := app.CheckLink(value); err != nil {
			return err
		}
		if open, err := a.OpenProfiles(); err != nil {
			return err
		} else if len(open) == 0 {
			return a.SendLink("", value)
		}
		return ui.New(a, value).Run()
	case "install":
		return a.Install()
	case "uninstall":
		if err := a.Uninstall(); err != nil {
			return err
		}
		platform.Alert(i18n.T(a.Language, "uninstalled", filepath.Join(root, "profiles")))
		return nil
	case "version":
		fmt.Println(version)
		return nil
	}
	flag.Usage()
	return fmt.Errorf("unknown command %q", command)
}
