package file

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"github.com/mailru/easyjson"
	"io"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	pb "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxVideo = 100 << 20

func (d *FileDeliveryGrpcImpl) SetAttachmentStorage(dir string, db postgres.DBPool) {
	d.attachments = filepath.Join(dir, "attachments")
	d.attachmentDB = db
}

func (d *FileDeliveryGrpcImpl) attachmentPath(rawID string, preview bool) (string, error) {
	id, err := uuid.Parse(rawID)
	if err != nil || id == uuid.Nil || d.attachments == "" {
		return "", status.Error(codes.InvalidArgument, "Invalid attachment ID")
	}
	name := id.String()
	if preview {
		name += ".jpg"
	}
	return filepath.Join(d.attachments, name), nil
}

func (d *FileDeliveryGrpcImpl) UploadAttachment(stream pb.FileService_UploadAttachmentServer) error {
	header, err := stream.Recv()
	if err != nil {
		return err
	}
	dst, err := d.attachmentPath(header.GetId(), false)
	if err != nil {
		return err
	}
	if len(header.GetData()) != 0 {
		return status.Error(codes.InvalidArgument, "Invalid upload header")
	}
	if err := os.MkdirAll(d.attachments, 0700); err != nil {
		return status.Error(codes.Internal, "Storage unavailable")
	}
	file, err := os.CreateTemp(d.attachments, ".pending-*")
	if err != nil {
		return status.Error(codes.Internal, "Storage unavailable")
	}
	defer os.Remove(file.Name())
	defer file.Close()
	var size int64
	maxSize := int64(maxVideo)
	if isVoiceFile(header.GetName()) {
		maxSize = maxVoiceSize
	}
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		size += int64(len(chunk.GetData()))
		if size > maxSize {
			return status.Error(codes.ResourceExhausted, "File too large")
		}
		if _, err = file.Write(chunk.GetData()); err != nil {
			return status.Error(codes.Internal, "Storage unavailable")
		}
	}
	metadata, err := inspectAttachment(stream.Context(), file, header.GetName(), size)
	if err != nil {
		return err
	}
	if metadata.Kind == "image" || metadata.Kind == "video" {
		preview := file.Name() + ".jpg"
		defer os.Remove(preview)
		ctx, cancel := context.WithTimeout(stream.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-nostdin", "-max_alloc", "67108864", "-protocol_whitelist", "file", "-format_whitelist", inputFormats, "-threads", "1", "-i", file.Name(), "-map", "0:v:0", "-frames:v", "1", "-vf", "scale=640:640:force_original_aspect_ratio=decrease", "-threads", "1", preview)
		if err := cmd.Run(); err != nil {
			return status.Error(codes.InvalidArgument, "Cannot generate file preview")
		}
		info, err := os.Stat(preview)
		if err != nil || info.Size() == 0 {
			return status.Error(codes.InvalidArgument, "Cannot generate file preview")
		}
		metadata.PreviewSize = info.Size()
		if err := os.Rename(preview, dst+".jpg"); err != nil {
			return status.Error(codes.Internal, "Storage unavailable")
		}
	}
	if err := os.Rename(file.Name(), dst); err != nil {
		if metadata.PreviewSize > 0 {
			_ = os.Remove(dst + ".jpg")
		}
		return status.Error(codes.Internal, "Storage unavailable")
	}
	if d.attachmentDB != nil {
		_, err = d.attachmentDB.Exec(stream.Context(), `insert into attachment_file(id,original_name,kind,mime_type,size_bytes,preview_size,width,height,duration_ms)
  values($1,$2,$3,$4,$5,$6,$7,$8,$9)`, header.Id, header.Name, metadata.Kind, metadata.MimeType, metadata.SizeBytes, metadata.PreviewSize, metadata.Width, metadata.Height, metadata.DurationMs)
		if err != nil {
			return status.Error(codes.Internal, "Cannot save attachment metadata")
		}
	}
	return stream.SendAndClose(metadata)
}

const inputFormats = "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,jpeg_pipe,png_pipe,webp_pipe"

func inspectAttachment(ctx context.Context, file *os.File, name string, size int64) (*pb.AttachmentMetadata, error) {
	invalid := status.Error(codes.InvalidArgument, "Unsupported or invalid file")
	if size == 0 {
		return nil, invalid
	}
	sample := make([]byte, min(size, 512))
	if _, err := file.ReadAt(sample, 0); err != nil {
		return nil, invalid
	}
	ext := strings.ToLower(filepath.Ext(name))
	detected, _, _ := mime.ParseMediaType(http.DetectContentType(sample))
	metadata := &pb.AttachmentMetadata{SizeBytes: size}
	images := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}
	videos := map[string]string{".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm"}
	switch {
	case isVoiceFile(name):
		return inspectVoice(ctx, file, ext, sample, size)
	case images[ext] != "":
		if detected != images[ext] {
			return nil, invalid
		}
		if size > 10<<20 {
			return nil, status.Error(codes.ResourceExhausted, "Image too large")
		}
		metadata.Kind, metadata.MimeType = "image", images[ext]
	case videos[ext] != "":
		validContainer := len(sample) >= 12 && bytes.Equal(sample[4:8], []byte("ftyp"))
		if ext == ".webm" {
			validContainer = bytes.HasPrefix(sample, []byte{0x1a, 0x45, 0xdf, 0xa3}) && bytes.Contains(sample, []byte("webm"))
		}
		if !validContainer {
			return nil, invalid
		}
		metadata.Kind, metadata.MimeType = "video", videos[ext]
	default:
		if size > 25<<20 {
			return nil, status.Error(codes.ResourceExhausted, "Document too large")
		}
		metadata.Kind = "document"
		switch ext {
		case ".pdf":
			if !bytes.HasPrefix(sample, []byte("%PDF-")) {
				return nil, invalid
			}
			metadata.MimeType = "application/pdf"
		case ".txt":
			data, err := io.ReadAll(io.NewSectionReader(file, 0, size))
			if err != nil || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
				return nil, invalid
			}
			metadata.MimeType = "text/plain"
		case ".zip", ".docx":
			archive, err := zip.NewReader(file, size)
			if err != nil {
				return nil, invalid
			}
			metadata.MimeType = "application/zip"
			if ext == ".docx" {
				if _, err := archive.Open("[Content_Types].xml"); err != nil {
					return nil, invalid
				}
				doc, err := archive.Open("word/document.xml")
				if err != nil {
					return nil, invalid
				}
				_ = doc.Close()
				metadata.MimeType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
			}
		default:
			return nil, invalid
		}
		return metadata, nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-max_alloc", "67108864", "-protocol_whitelist", "file", "-format_whitelist", inputFormats, "-select_streams", "v:0", "-show_entries", "stream=width,height:format=duration", "-of", "json", file.Name()).Output()
	var result probeResult
	if err != nil || easyjson.Unmarshal(out, &result) != nil || len(result.Streams) != 1 {
		return nil, invalid
	}
	metadata.Width, metadata.Height = result.Streams[0].Width, result.Streams[0].Height
	if metadata.Width <= 0 || metadata.Height <= 0 || int64(metadata.Width)*int64(metadata.Height) > 40_000_000 {
		return nil, invalid
	}
	if metadata.Kind == "video" {
		seconds, err := strconv.ParseFloat(result.Format.Duration, 64)
		if err != nil || !(seconds > 0 && seconds < 1e8) {
			return nil, invalid
		}
		metadata.DurationMs = int64(seconds * 1000)
	}
	return metadata, nil
}

func (d *FileDeliveryGrpcImpl) ReadAttachment(req *pb.AttachmentReadRequest, stream pb.FileService_ReadAttachmentServer) error {
	path, err := d.attachmentPath(req.GetId(), req.GetPreview())
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return status.Error(codes.NotFound, "Attachment unavailable")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || req.Offset < 0 || req.Length < 0 || req.Offset > info.Size() || req.Length > info.Size()-req.Offset {
		return status.Error(codes.OutOfRange, "Invalid file range")
	}
	reader := io.NewSectionReader(file, req.Offset, req.Length)
	buf := make([]byte, 128<<10)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			if sendErr := stream.Send(&pb.AttachmentChunk{Data: buf[:n]}); sendErr != nil {
				return sendErr
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return status.Error(codes.Internal, "Cannot read attachment")
		}
	}
}

func (d *FileDeliveryGrpcImpl) RemoveAttachment(ctx context.Context, req *pb.AttachmentReadRequest) (*pb.DeleteFileResponse, error) {
	path, err := d.attachmentPath(req.GetId(), false)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{path, path + ".jpg"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, status.Error(codes.Internal, "Cannot remove attachment")
		}
	}
	if d.attachmentDB != nil {
		if _, err := d.attachmentDB.Exec(ctx, "delete from attachment_file where id=$1", req.Id); err != nil {
			return nil, status.Error(codes.Internal, "Cannot remove attachment metadata")
		}
	}
	return &pb.DeleteFileResponse{Deleted: true}, nil
}

//easyjson:json
type probeStream struct {
	Width  int32 `json:"width"`
	Height int32 `json:"height"`
}

//easyjson:json
type probeResult struct {
	Streams []probeStream `json:"streams"`
	Format  probeFormat   `json:"format"`
}

//easyjson:json
type probeFormat struct {
	Duration string `json:"duration"`
}
