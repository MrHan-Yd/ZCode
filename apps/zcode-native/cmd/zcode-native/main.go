// zcode-native 是原生重构版的正式入口，仅验证构建、启动与退出；产品 UI 属后续任务。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"zcode-native/internal/app"
	"zcode-native/internal/contracts"
	"zcode-native/internal/platform"
	"zcode-native/internal/ports"
)

func main() {
	identityCheck := flag.Bool("identity-check", false, "打印身份与根布局后退出")
	flag.Parse()

	identity, err := app.Start(
		platform.NewRootResolver(contracts.NativeIdentity()),
		func(layout contracts.RootPaths) ports.InstanceGuard {
			return platform.NewInstanceGuard(layout)
		},
	)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := identity.Close(); err != nil {
			log.Printf("释放实例锁失败: %v", err)
		}
	}()

	if *identityCheck {
		payload, err := json.MarshalIndent(app.Describe(identity.Layout), "", "  ")
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(string(payload))
		return
	}

	title := app.Title()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: title,
			Content: ui.View(func(c *ui.Context) {
				ui.Column(c).Fill().Center().Gap(12).Children(func() {
					ui.Text(c, title).FontSize(20).Bold()
				})
			}),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
