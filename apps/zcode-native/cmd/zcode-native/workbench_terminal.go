package main

import (
	"log"

	"zcode-native/internal/app"
	"zcode-native/internal/ports"
	"zcode-native/internal/transport"
)

func newTerminalControllers(hostManager *app.HostManager, notify func()) (*app.TerminalController, *app.BackgroundBashController) {
	var terminalService ports.TerminalService
	var backgroundReader ports.BackgroundBashReader
	if hostManager != nil {
		if client, err := transport.NewTerminalClientFrom(hostManager); err != nil {
			log.Printf("终端服务不可用（降级运行）: %v", err)
		} else {
			terminalService = client
		}
		if client, err := transport.NewCommandClientFrom(hostManager); err != nil {
			log.Printf("后台 Bash 查询不可用（降级运行）: %v", err)
		} else {
			backgroundReader = client
		}
	}
	return app.NewTerminalController(terminalService, notify), app.NewBackgroundBashController(backgroundReader, notify)
}
