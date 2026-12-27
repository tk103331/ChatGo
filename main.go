package main

import (
	"chatgo/internal/authcli"
	"chatgo/internal/backupcli"
	"chatgo/internal/browsercli"
	"chatgo/internal/computerusecli"
	"chatgo/internal/config"
	"chatgo/internal/mcpcli"
	"chatgo/internal/modelscli"
	"chatgo/internal/plugincli"
	"chatgo/internal/quotacli"
	"chatgo/internal/remotehostcli"
	"chatgo/internal/shellenv"
	"chatgo/internal/ui"
	"chatgo/internal/ui/assets"
	"chatgo/internal/voicecli"
	"fmt"
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/plugins/updater/native"
)

func main() {
	shellenv.AugmentPath()
	// The update window draws the same icon as the app: the embedded brand
	// image, so it cannot drift from the dock and window icons.
	mygo.Use(native.New(updater.Options{Icon: assets.LogoPNG()}))

	if len(os.Args) > 1 && os.Args[1] == "plugin" {
		if err := plugincli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "backup" {
		if err := backupcli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "quota" {
		if err := quotacli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "auth" {
		if err := authcli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "models" {
		if err := modelscli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "remote" {
		if err := remotehostcli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "computeruse" {
		if err := computerusecli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "voice" {
		if err := voicecli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "browser" {
		if err := browsercli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := mcpcli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	cfg, err := config.LoadConfig()
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		return
	}

	cw, err := ui.NewChatWindow(cfg)
	if err != nil {
		fmt.Printf("Failed to create chat window: %v\n", err)
		return
	}

	// A second launch (`chatgo .` from a terminal, or `open chatgo://…`)
	// hands its arguments to the instance already running.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnSecondInstance(func(args []string, wd string) {
		cw.HandleLaunchArgs(args, wd)
	})
	mygo.App.OnOpenURL(func(raw string) {
		cw.HandleQuickURL(raw)
	})
	if err := mygo.App.RegisterURLScheme("chatgo"); err != nil {
		log.Printf("chatgo:// scheme: %v", err)
	}

	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Label: "ChatGo", Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				updater.MenuItem(),
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			}},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		cw.StartUpdateChecker()
		cw.Show()
		// A command line directory or prompt, such as `chatgo .`, opens the
		// quick panel over the main window.
		if wd, err := os.Getwd(); err == nil {
			cw.HandleLaunchArgs(os.Args[1:], wd)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
