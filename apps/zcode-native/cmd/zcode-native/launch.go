package main

import (
	"log"
	"os"
	"strings"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/platform"
)

func submitLaunchArgs(startup *app.Startup, product contracts.ProductIdentity, args []string, workingDir string, source contracts.LaunchSource) {
	result := platform.ParseLaunchArgs(product, args, workingDir)
	for _, rejection := range result.Rejected {
		log.Printf("忽略启动参数: %s", rejection.Reason)
	}
	for _, request := range result.Requests {
		if source != "" && request.Source == contracts.LaunchFromArgs {
			request.Source = source
		}
		if err := startup.SubmitLaunch(request); err != nil {
			log.Printf("提交启动请求失败: %v", err)
		}
	}
}

func forwardToRunningInstance(product contracts.ProductIdentity, layout contracts.RootPaths, relay *platform.InstanceRelay) {
	if relay != nil {
		_ = relay.Close()
	}
	forwarded, err := platform.ForwardLaunch(layout, forwardArgs(os.Args[1:]), currentDir())
	if forwarded {
		log.Printf("已把启动参数交给运行中的 %s", product.ProductName)
		return
	}
	if err != nil {
		log.Printf("转发启动参数失败: %v", err)
	}
	log.Fatal("已有实例在运行，且无法转发启动参数")
}

// forwardArgs 去掉入口自有标志，只转发工作区或分享导入意图。
func forwardArgs(args []string) []string {
	filtered := make([]string, 0, len(args))
	skipNext := false
	for _, arg := range args {
		if skipNext {
			skipNext = false
			continue
		}
		switch arg {
		case "--identity-check", "--register-deep-link":
			continue
		case "--tray-icon":
			skipNext = true
			continue
		}
		if strings.HasPrefix(arg, "--tray-icon=") {
			continue
		}
		filtered = append(filtered, arg)
	}
	return filtered
}
