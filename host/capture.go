package main

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"strconv"
	"time"
)

// CaptureConfig describes how ffmpeg captures and encodes the screen.
type CaptureConfig struct {
	FFmpeg      string // path to the ffmpeg binary
	Source      string // "screen" (Windows Desktop Duplication) or "test" (synthetic pattern)
	Encoder     string // "auto", "nvenc", "qsv", "amf" or "x264"
	FPS         int
	BitrateKbps int
	Monitor     int // index of the monitor to capture (ddagrab output_idx)
}

// Order in which "auto" tries encoders: hardware first, software last.
var encoderCandidates = []string{"nvenc", "qsv", "amf", "x264"}

// inputArgs returns the ffmpeg arguments for the capture source,
// including the filter chain the given encoder needs.
func inputArgs(cfg CaptureConfig, encoder string) []string {
	if cfg.Source == "test" {
		return []string{
			"-re", "-f", "lavfi",
			"-i", fmt.Sprintf("testsrc2=size=1280x720:rate=%d", cfg.FPS),
		}
	}

	// ddagrab uses the Windows Desktop Duplication API and outputs frames that
	// stay on the GPU (D3D11), so hardware encoders can take them without a copy.
	args := []string{
		"-f", "lavfi",
		"-i", fmt.Sprintf("ddagrab=output_idx=%d:framerate=%d:draw_mouse=1", cfg.Monitor, cfg.FPS),
	}
	switch encoder {
	case "x264":
		args = append(args, "-vf", "hwdownload,format=bgra")
	case "qsv":
		args = append(args, "-vf", "hwmap=derive_device=qsv,format=qsv")
	}
	return args
}

// encoderArgs returns low-latency H.264 settings for each encoder:
// no B-frames, constant bitrate, small rate-control buffer, one keyframe per second.
func encoderArgs(cfg CaptureConfig, encoder string) []string {
	kbps := cfg.BitrateKbps
	rate := []string{
		"-b:v", fmt.Sprintf("%dk", kbps),
		"-maxrate", fmt.Sprintf("%dk", kbps),
		"-bufsize", fmt.Sprintf("%dk", kbps/2),
		"-g", strconv.Itoa(cfg.FPS),
		"-bf", "0",
	}
	var enc []string
	switch encoder {
	case "nvenc":
		enc = []string{"-c:v", "h264_nvenc", "-preset", "p1", "-tune", "ull",
			"-zerolatency", "1", "-delay", "0", "-rc", "cbr", "-profile:v", "baseline"}
	case "qsv":
		enc = []string{"-c:v", "h264_qsv", "-preset", "veryfast", "-look_ahead", "0",
			"-async_depth", "1", "-profile:v", "baseline"}
	case "amf":
		enc = []string{"-c:v", "h264_amf", "-usage", "ultralowlatency", "-quality", "speed",
			"-rc", "cbr", "-profile:v", "constrained_baseline"}
	default: // x264 (software)
		enc = []string{"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency",
			"-profile:v", "baseline", "-pix_fmt", "yuv420p"}
	}
	return append(enc, rate...)
}

// buildArgs returns the full ffmpeg command line that sends H.264 as RTP to rtpURL.
// ffmpeg does the RTP packetization itself, which keeps frame timestamps and
// marker bits correct and adds no buffering on our side.
func buildArgs(cfg CaptureConfig, encoder, rtpURL string) []string {
	args := []string{"-hide_banner", "-loglevel", "warning", "-nostats"}
	args = append(args, inputArgs(cfg, encoder)...)
	args = append(args, encoderArgs(cfg, encoder)...)
	args = append(args, "-an", "-f", "rtp", "-payload_type", "96", rtpURL)
	return args
}

// resolveEncoder picks the encoder to use. With "auto" it tries each candidate
// with a short test encode and returns the first one that works on this machine.
func resolveEncoder(cfg CaptureConfig) (string, error) {
	if cfg.Source == "test" {
		return "x264", nil // synthetic frames live in system memory
	}
	if cfg.Encoder != "auto" {
		return cfg.Encoder, nil
	}
	for _, enc := range encoderCandidates {
		if probeEncoder(cfg, enc) {
			return enc, nil
		}
		log.Printf("encoder %s not available on this machine", enc)
	}
	return "", fmt.Errorf("no working H.264 encoder found; check that ffmpeg is a full build with ddagrab (ffmpeg 6.0 or newer)")
}

func probeEncoder(cfg CaptureConfig, encoder string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	args := []string{"-hide_banner", "-loglevel", "error"}
	args = append(args, inputArgs(cfg, encoder)...)
	args = append(args, encoderArgs(cfg, encoder)...)
	args = append(args, "-frames:v", "10", "-f", "null", "-")
	return exec.CommandContext(ctx, cfg.FFmpeg, args...).Run() == nil
}
