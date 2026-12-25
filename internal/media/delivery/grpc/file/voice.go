package file

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	maxVoiceSize           = 5 << 20
	maxVoiceSeconds        = 300
	minVoiceSeconds        = 0.001
	voiceDurationTolerance = 0.05
	voiceProbeTimeout      = 10 * time.Second
	maxVoiceProbeOutput    = 8 << 20
	maxVoiceProbeAlloc     = 64 << 20
	voiceWebMExt           = ".weba"
	voiceMP4Ext            = ".m4a"
	voiceWebMFormats       = "matroska,webm"
	voiceMP4Formats        = "mov,mp4,m4a,3gp,3g2,mj2"
)

func isVoiceFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == voiceWebMExt || ext == voiceMP4Ext
}

type voiceProbe struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
	} `json:"streams"`
	Packets []struct {
		PTS      string `json:"pts_time"`
		Duration string `json:"duration_time"`
	} `json:"packets"`
}

func inspectVoice(ctx context.Context, file *os.File, ext string, sample []byte, size int64) (*pb.AttachmentMetadata, error) {
	invalid := status.Error(codes.InvalidArgument, "Unsupported or invalid voice message")
	if size <= 0 {
		return nil, invalid
	}
	if size > maxVoiceSize {
		return nil, status.Error(codes.ResourceExhausted, "Voice message too large")
	}
	mimeType, codec, formats := "audio/mp4", "aac", voiceMP4Formats
	if ext == voiceWebMExt {
		if !bytes.HasPrefix(sample, []byte{0x1a, 0x45, 0xdf, 0xa3}) || !bytes.Contains(sample, []byte("webm")) {
			return nil, invalid
		}
		mimeType, codec, formats = "audio/webm", "opus", voiceWebMFormats
	} else if len(sample) < 12 || !bytes.Equal(sample[4:8], []byte("ftyp")) {
		return nil, invalid
	}

	probeCtx, cancel := context.WithTimeout(ctx, voiceProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-max_alloc", strconv.Itoa(maxVoiceProbeAlloc),
		"-protocol_whitelist", "file", "-format_whitelist", formats,
		"-show_streams", "-show_packets", "-show_entries", "stream=codec_type,codec_name:packet=pts_time,duration_time",
		"-of", "json", file.Name())
	var probeErrors bytes.Buffer
	cmd.Stderr = &probeErrors
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, invalid
	}
	if err = cmd.Start(); err != nil {
		return nil, invalid
	}
	out, readErr := io.ReadAll(io.LimitReader(stdout, maxVoiceProbeOutput+1))
	if readErr != nil || len(out) > maxVoiceProbeOutput {
		cancel()
		_ = cmd.Wait()
		return nil, invalid
	}
	if cmd.Wait() != nil || probeErrors.Len() != 0 {
		return nil, invalid
	}

	var probe voiceProbe
	if json.Unmarshal(out, &probe) != nil || len(probe.Streams) != 1 ||
		probe.Streams[0].CodecType != "audio" || probe.Streams[0].CodecName != codec || len(probe.Packets) == 0 {
		return nil, invalid
	}
	start, end := math.Inf(1), math.Inf(-1)
	for _, packet := range probe.Packets {
		pts, ptsErr := strconv.ParseFloat(packet.PTS, 64)
		duration, durationErr := strconv.ParseFloat(packet.Duration, 64)
		if ptsErr != nil || durationErr != nil || math.IsNaN(pts) || math.IsInf(pts, 0) || !(duration > 0) || math.IsInf(duration, 0) {
			return nil, invalid
		}
		start = min(start, pts)
		end = max(end, pts+duration)
	}
	seconds := end - start
	if !(seconds >= minVoiceSeconds && seconds <= maxVoiceSeconds+voiceDurationTolerance) {
		return nil, invalid
	}
	return &pb.AttachmentMetadata{Kind: "voice", MimeType: mimeType, SizeBytes: size,
		DurationMs: int64(math.Round(min(seconds, maxVoiceSeconds) * float64(time.Second/time.Millisecond)))}, nil
}
