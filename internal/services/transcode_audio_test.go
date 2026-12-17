package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestTranscodeProcessSelectsRecognizedAudio(t *testing.T) {
	for _, tc := range []struct {
		name       string
		audio      string
		wantMap    string
		wantDrop   string
		wantError  bool
		probeFails bool
	}{
		{name: "未知首轨后有AAC", audio: `,{"codec_type":"audio","channels":4},{"codec_type":"audio","codec_name":"aac","channels":2}`, wantMap: "0:a:1", wantDrop: "-drop_changed:a:1"},
		{name: "普通首轨", audio: `,{"codec_type":"audio","codec_name":"aac","channels":2}`, wantMap: "0:a:0", wantDrop: "-drop_changed:a:0"},
		{name: "无音轨", wantMap: "0:a:0?", wantDrop: "-drop_changed:a:0"},
		{name: "音轨全部未知时不静默丢弃声音", audio: `,{"codec_type":"audio","channels":4}`, wantError: true},
		{name: "探测失败不覆盖输入", probeFails: true, wantMap: "0:a:0?", wantDrop: "-drop_changed:a:0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			capture := filepath.Join(dir, "args")
			t.Setenv("TRANSCODE_AUDIO_ARGS", capture)
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			probeJSON := `{"streams":[{"codec_type":"video","codec_name":"h264","pix_fmt":"yuv420p","width":160,"height":96,"bit_rate":"200000"}` + tc.audio + `],"format":{"duration":"1"}}`
			if tc.probeFails {
				probeJSON = `{`
			}
			input := filepath.Join(dir, "input.mov")
			if err := os.WriteFile(input, []byte("input"), 0600); err != nil {
				t.Fatal(err)
			}
			outProbe := strings.Replace(probeJSON, `{"codec_type":"audio","channels":4},`, "", 1)
			probeScript := "#!/bin/sh\nfor last do :; done\ncase $last in *.mov) echo '" + probeJSON + "' ;; *) echo '" + outProbe + "' ;; esac\n"
			if err := os.WriteFile(filepath.Join(dir, "ffprobe"), []byte(probeScript), 0755); err != nil {
				t.Fatal(err)
			}
			script := `#!/bin/sh
printf '%s\n' "$@" >> "$TRANSCODE_AUDIO_ARGS"
for last do :; done
case "$last" in
-) printf '\n0,video\n1,audio\n' ;;
*) echo output > "$last" ;;
esac
`
			if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte(script), 0755); err != nil {
				t.Fatal(err)
			}
			_, err := NewTranscodeService(dir).Process(context.Background(), uuid.New(), input, "short", nil)
			if tc.probeFails {
				if err == nil {
					t.Fatal("缺失探测结果时不得发布")
				}
				return
			}
			if tc.wantError {
				if err == nil || !strings.Contains(err.Error(), "没有可识别编码的音轨") {
					t.Fatalf("expected explicit audio error, got %v", err)
				}
				if _, statErr := os.Stat(capture); !os.IsNotExist(statErr) {
					t.Fatalf("must reject before invoking ffmpeg: %v", statErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(capture)
			if err != nil {
				t.Fatal(err)
			}
			args := string(raw)
			if !strings.Contains(args, "-map\n"+tc.wantMap+"\n") || !strings.Contains(args, tc.wantDrop+"\n1\n-i\n") {
				t.Fatalf("unexpected args: %s", args)
			}
		})
	}
}
