package file

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	pb "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	groqTranscriptionURL     = "https://api.groq.com/openai/v1/audio/transcriptions"
	groqVoiceModel           = "whisper-large-v3-turbo"
	groqAPIKey               = "GROQ_API_KEY"
	groqRequestTimeout       = 90 * time.Second
	groqDefaultCooldown      = time.Minute
	transcriptionDBTimeout   = 5 * time.Second
	maxTranscriptionQueue    = 6
	maxTranscriptionResponse = 1 << 20
	maxTranscriptBytes       = 64 << 10
	transcriptionIdle        = "idle"
	transcriptionPending     = "pending"
	transcriptionReady       = "ready"
	transcriptionFailed      = "failed"
	transcriptionBusy        = "busy"
	transcriptionLimited     = "rate_limited"
	transcriptionUnavailable = "unavailable"
)

type transcriptionJob struct {
	id       string
	mimeType string
}

type transcriptionQueue struct {
	mu           sync.Mutex
	pending      map[string]bool
	jobs         []transcriptionJob
	running      bool
	blockedUntil time.Time
}

func (d *FileDeliveryGrpcImpl) VoiceTranscription(ctx context.Context, req *pb.VoiceTranscriptionRequest) (*pb.VoiceTranscriptionResponse, error) {
	if _, err := d.attachmentPath(req.GetId(), false); err != nil {
		return nil, err
	}
	if d.attachmentDB == nil {
		return nil, status.Error(codes.Unavailable, "Attachment storage unavailable")
	}
	queue := &d.transcriptions
	queue.mu.Lock()
	defer queue.mu.Unlock()
	var transcript *string
	var lastError, mimeType string
	err := d.attachmentDB.QueryRow(ctx, `select transcript, transcription_error, mime_type from attachment_file where id=$1 and kind='voice'`, req.GetId()).Scan(&transcript, &lastError, &mimeType)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "Voice attachment unavailable")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "Cannot read transcription")
	}
	if transcript != nil {
		return &pb.VoiceTranscriptionResponse{State: transcriptionReady, Text: *transcript}, nil
	}
	if queue.pending[req.GetId()] {
		return &pb.VoiceTranscriptionResponse{State: transcriptionPending}, nil
	}
	if strings.TrimSpace(os.Getenv(groqAPIKey)) == "" {
		return &pb.VoiceTranscriptionResponse{State: transcriptionUnavailable}, nil
	}
	if time.Now().Before(queue.blockedUntil) {
		return &pb.VoiceTranscriptionResponse{State: transcriptionLimited}, nil
	}
	if !req.GetStart() {
		if lastError == "" {
			lastError = transcriptionIdle
		} else if lastError == transcriptionLimited {
			lastError = transcriptionFailed
		}
		return &pb.VoiceTranscriptionResponse{State: lastError}, nil
	}
	if len(queue.pending) >= maxTranscriptionQueue {
		return &pb.VoiceTranscriptionResponse{State: transcriptionBusy}, nil
	}
	if queue.pending == nil {
		queue.pending = make(map[string]bool)
	}
	queue.pending[req.GetId()] = true
	queue.jobs = append(queue.jobs, transcriptionJob{id: req.GetId(), mimeType: mimeType})
	if !queue.running {
		queue.running = true
		go d.runTranscriptions()
	}
	return &pb.VoiceTranscriptionResponse{State: transcriptionPending}, nil
}

func (d *FileDeliveryGrpcImpl) runTranscriptions() {
	queue := &d.transcriptions
	for {
		queue.mu.Lock()
		if len(queue.jobs) == 0 {
			queue.running = false
			queue.mu.Unlock()
			return
		}
		job := queue.jobs[0]
		queue.jobs = queue.jobs[1:]
		blocked := time.Now().Before(queue.blockedUntil)
		queue.mu.Unlock()

		var transcript *string
		lastError := transcriptionFailed
		if blocked {
			lastError = transcriptionLimited
		} else if path, err := d.attachmentPath(job.id, false); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), groqRequestTimeout)
			text, retryAfter, err := requestGroqTranscription(ctx, groqTranscriptionURL, strings.TrimSpace(os.Getenv(groqAPIKey)), path, job.mimeType)
			cancel()
			if err == nil {
				transcript = &text
				lastError = ""
			} else if retryAfter > 0 {
				queue.mu.Lock()
				queue.blockedUntil = time.Now().Add(retryAfter)
				queue.mu.Unlock()
				lastError = transcriptionLimited
			} else {
				d.log.Warn("Voice transcription failed", "reason", err.Error())
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), transcriptionDBTimeout)
		_, err := d.attachmentDB.Exec(ctx, `update attachment_file set transcript=$1, transcription_error=$2 where id=$3 and kind='voice'`, transcript, lastError, job.id)
		cancel()
		if err != nil {
			d.log.Warn("Cannot save voice transcription")
		}
		queue.mu.Lock()
		delete(queue.pending, job.id)
		queue.mu.Unlock()
	}
}

func requestGroqTranscription(ctx context.Context, endpoint, key, path, mimeType string) (string, time.Duration, error) {
	failed := errors.New("Voice transcription failed")
	if key == "" {
		return "", 0, failed
	}
	filename := "voice.webm"
	switch mimeType {
	case "audio/mp4":
		filename = "voice.m4a"
	case "audio/webm":
	default:
		return "", 0, failed
	}
	file, err := os.Open(path)
	if err != nil {
		return "", 0, failed
	}
	defer file.Close()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err = writer.WriteField("model", groqVoiceModel); err != nil || writer.WriteField("response_format", "json") != nil {
		return "", 0, failed
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", 0, failed
	}
	size, err := io.Copy(part, io.LimitReader(file, maxVoiceSize+1))
	if err != nil || size == 0 || size > maxVoiceSize || writer.Close() != nil {
		return "", 0, failed
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", 0, failed
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	client := &http.Client{Timeout: groqRequestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		var certError *tls.CertificateVerificationError
		if errors.As(err, &certError) {
			return "", 0, errors.New("Groq TLS certificate verification failed")
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return "", 0, errors.New("Groq request timed out")
		}
		return "", 0, errors.New("Groq network request failed")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests {
		return "", groqCooldown(response.Header.Get("Retry-After")), failed
	}
	if response.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("Groq returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxTranscriptionResponse+1))
	if err != nil || len(data) > maxTranscriptionResponse {
		return "", 0, failed
	}
	var result struct {
		Text *string `json:"text"`
	}
	if err := json.Unmarshal(data, &result); err != nil || result.Text == nil || len(*result.Text) > maxTranscriptBytes {
		return "", 0, failed
	}
	return strings.TrimSpace(*result.Text), 0, nil
}

func groqCooldown(value string) time.Duration {
	if delay, err := time.ParseDuration(value + "s"); err == nil && delay > 0 {
		return delay
	}
	if until, err := http.ParseTime(value); err == nil && time.Until(until) > 0 {
		return time.Until(until)
	}
	return groqDefaultCooldown
}
