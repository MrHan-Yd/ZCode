package workbench

import (
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"zcode-native/internal/contracts"
)

// 默认媒体引擎：视频走 MyGo 系统媒体框架，音频走 MyGo audio 包。
// 本地授权路径直接打开；inline 字节走内存；远端 URL 由调用方提前拒绝。

type videoMediaPlayer struct {
	player *ui.VideoPlayer
}

func (p *videoMediaPlayer) Play()                        { p.player.Play() }
func (p *videoMediaPlayer) Pause()                       { p.player.Pause() }
func (p *videoMediaPlayer) Playing() bool                { return p.player.Playing() }
func (p *videoMediaPlayer) Position() time.Duration      { return p.player.Position() }
func (p *videoMediaPlayer) Duration() time.Duration      { return p.player.Duration() }
func (p *videoMediaPlayer) Seek(d time.Duration)         { p.player.Seek(d) }
func (p *videoMediaPlayer) SetVolume(v float64)          { p.player.SetVolume(v) }
func (p *videoMediaPlayer) Volume() float64              { return p.player.Volume() }
func (p *videoMediaPlayer) SetMuted(m bool)              { p.player.SetMuted(m) }
func (p *videoMediaPlayer) Muted() bool                  { return p.player.Muted() }
func (p *videoMediaPlayer) Err() error                   { return p.player.Err() }
func (p *videoMediaPlayer) Size() (int, int)             { return p.player.Size() }
func (p *videoMediaPlayer) Close()                       { p.player.Close() }
func (p *videoMediaPlayer) VideoPlayer() *ui.VideoPlayer { return p.player }

type audioMediaPlayer struct {
	player     *audio.Player
	file       *os.File
	muted      bool
	lastVolume float64
}

func (p *audioMediaPlayer) Play()                   { p.player.Play() }
func (p *audioMediaPlayer) Pause()                  { p.player.Pause() }
func (p *audioMediaPlayer) Playing() bool           { return p.player.Playing() }
func (p *audioMediaPlayer) Position() time.Duration { return p.player.Position() }
func (p *audioMediaPlayer) Duration() time.Duration { return p.player.Duration() }
func (p *audioMediaPlayer) Seek(d time.Duration)    { p.player.Seek(d) }
func (p *audioMediaPlayer) SetVolume(v float64) {
	p.player.SetVolume(v)
	p.lastVolume = v
	if v > 0 {
		p.muted = false
	}
}
func (p *audioMediaPlayer) Volume() float64 { return p.player.Volume() }
func (p *audioMediaPlayer) SetMuted(m bool) {
	if m == p.muted {
		return
	}
	p.muted = m
	if m {
		p.lastVolume = p.player.Volume()
		p.player.SetVolume(0)
		return
	}
	volume := p.lastVolume
	if volume <= 0 {
		volume = 1
	}
	p.player.SetVolume(volume)
}
func (p *audioMediaPlayer) Muted() bool                  { return p.muted }
func (p *audioMediaPlayer) Err() error                   { return nil }
func (p *audioMediaPlayer) Size() (int, int)             { return 0, 0 }
func (p *audioMediaPlayer) VideoPlayer() *ui.VideoPlayer { return nil }
func (p *audioMediaPlayer) Close() {
	p.player.Close()
	if p.file != nil {
		_ = p.file.Close()
	}
}

// newDefaultMediaPlayer 依据准备结果创建播放器。
func newDefaultMediaPlayer(preparation contracts.MediaPreviewPreparation,
	kind contracts.PreviewMediaKind) (MediaPlayer, error) {
	if preparation.Kind == contracts.MediaPreviewHostRangeURL {
		return nil, fmt.Errorf("远端媒体随 ND45")
	}
	if !contracts.IsValidPreviewMediaKind(kind) {
		return nil, fmt.Errorf("未知媒体类别 %q", kind)
	}
	switch kind {
	case contracts.PreviewMediaVideo:
		var player *ui.VideoPlayer
		var err error
		if preparation.Kind == contracts.MediaPreviewLocalURL {
			player, err = video.Open(preparation.Path)
		} else {
			player, err = video.OpenData(preparation.Data)
		}
		if err != nil {
			return nil, err
		}
		return &videoMediaPlayer{player: player}, nil
	case contracts.PreviewMediaAudio:
		if preparation.Kind == contracts.MediaPreviewLocalURL {
			file, err := os.Open(preparation.Path)
			if err != nil {
				return nil, err
			}
			player, err := audio.OpenStream(file)
			if err != nil {
				_ = file.Close()
				return nil, err
			}
			return &audioMediaPlayer{player: player, file: file, lastVolume: 1}, nil
		}
		sound, err := audio.DecodeSound(preparation.Data)
		if err != nil {
			return nil, err
		}
		return &audioMediaPlayer{player: sound.NewPlayer(), lastVolume: 1}, nil
	default:
		return nil, fmt.Errorf("未知媒体类别 %q", kind)
	}
}
