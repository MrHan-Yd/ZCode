// Command bench is the ND01 minimal native scene runner.
//
// Modes: idle (empty window), list (10,000 rows), terminal (10 MB output).
// It records first-frame and terminal timings to JSON and stays open for
// -hold so an external sampler can read its process tree.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

type report struct {
	Mode             string `json:"mode"`
	StartedAt        string `json:"startedAt"`
	FirstFrameMs     int64  `json:"firstFrameMs"`
	RowsBuilt        int    `json:"rowsBuilt"`
	TerminalDoneMs   int64  `json:"terminalDoneMs"`
	TerminalHistory  int    `json:"terminalHistoryBytes"`
	TerminalExitCode int    `json:"terminalExitCode"`
}

type state struct {
	mu         sync.Mutex
	mode       string
	started    time.Time
	firstFrame time.Duration
	rowsBuilt  int
	list       ui.ListState
	term       *terminal.Terminal
	termErr    string
	termDone   time.Duration
	history    int
	exitCode   int
}

func (s *state) view(c *ui.Context) {
	s.mu.Lock()
	if s.firstFrame == 0 {
		s.firstFrame = time.Since(s.started)
	}
	s.mu.Unlock()
	switch s.mode {
	case "list":
		built := 0
		ui.List(c, &s.list, 10000, func(i int) {
			built++
			ui.Text(c, fmt.Sprintf("Row %d · ND01 native bench · %s", i, "synthetic"))
		}).Fill()
		s.mu.Lock()
		s.rowsBuilt = built
		s.mu.Unlock()
	case "terminal":
		if s.term != nil {
			terminal.View(c, s.term).Fill()
			return
		}
		ui.Text(c, s.termErr)
	default:
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "ND01 bench idle").FontSize(20)
		})
	}
}

func terminalCommand() []string {
	if runtime.GOOS == "windows" {
		return []string{
			"powershell.exe", "-NoProfile", "-Command",
			"[Console]::OutputEncoding=[Text.Encoding]::UTF8; [Console]::Out.Write(('x' * 10485760))",
		}
	}
	return []string{"sh", "-c", "yes x | head -c 10485760"}
}

func main() {
	mode := flag.String("mode", "idle", "idle, list, or terminal")
	hold := flag.Duration("hold", 20*time.Second, "keep the window open after the scene")
	out := flag.String("out", "", "write the JSON report here")
	flag.Parse()

	s := &state{mode: *mode, started: time.Now()}
	if *mode == "terminal" {
		if err := terminal.Load(); err != nil {
			s.termErr = err.Error()
		} else if term, err := terminal.New(terminal.Options{
			Command:       terminalCommand(),
			NoExitMessage: true,
		}); err != nil {
			s.termErr = err.Error()
		} else {
			s.term = term
			go func() {
				<-term.Done()
				s.mu.Lock()
				s.termDone = time.Since(s.started)
				s.history = len(term.History())
				s.exitCode = term.ExitCode()
				s.mu.Unlock()
			}()
		}
	}

	write := func() {
		s.mu.Lock()
		r := report{
			Mode:             s.mode,
			StartedAt:        s.started.Format(time.RFC3339Nano),
			FirstFrameMs:     s.firstFrame.Milliseconds(),
			RowsBuilt:        s.rowsBuilt,
			TerminalDoneMs:   s.termDone.Milliseconds(),
			TerminalHistory:  s.history,
			TerminalExitCode: s.exitCode,
		}
		s.mu.Unlock()
		b, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			log.Printf("marshal: %v", err)
			return
		}
		if *out != "" {
			if err := os.WriteFile(*out, b, 0o644); err != nil {
				log.Printf("write %s: %v", *out, err)
			}
			return
		}
		fmt.Println(string(b))
	}

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "ND01 Bench " + *mode,
			Width:   1000,
			Height:  800,
			Content: ui.View(s.view),
		})
		time.AfterFunc(*hold, func() {
			if s.term != nil {
				_ = s.term.Close()
			}
			write()
			mygo.App.Quit()
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
