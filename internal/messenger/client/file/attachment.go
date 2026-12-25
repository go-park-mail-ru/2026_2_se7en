package file

import (
	"context"
	"io"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	pb "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"github.com/google/uuid"
)

func (c *FileClientImpl) UploadAttachment(ctx context.Context, id uuid.UUID, name string, reader io.Reader) (models.Attachment, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := c.client.UploadAttachment(ctx)
	if err != nil {
		return models.Attachment{}, err
	}
	if err = stream.Send(&pb.AttachmentChunk{Id: id.String(), Name: name}); err != nil {
		return models.Attachment{}, err
	}
	buf := make([]byte, 128<<10)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			if err = stream.Send(&pb.AttachmentChunk{Data: buf[:n]}); err != nil {
				if err == io.EOF {
					_, err = stream.CloseAndRecv()
				}
				return models.Attachment{}, err
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return models.Attachment{}, readErr
		}
	}
	meta, err := stream.CloseAndRecv()
	if err != nil {
		return models.Attachment{}, err
	}
	return models.Attachment{ID: id, Name: name, Kind: meta.Kind, MIMEType: meta.MimeType, SizeBytes: meta.SizeBytes, Width: meta.Width, Height: meta.Height, DurationMS: meta.DurationMs, PreviewSize: meta.PreviewSize}, nil
}

func (c *FileClientImpl) ReadAttachment(ctx context.Context, id uuid.UUID, preview bool, offset, length int64, destination io.Writer) error {
	stream, err := c.client.ReadAttachment(ctx, &pb.AttachmentReadRequest{Id: id.String(), Preview: preview, Offset: offset, Length: length})
	if err != nil {
		return err
	}
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err = destination.Write(chunk.Data); err != nil {
			return err
		}
	}
}

func (c *FileClientImpl) RemoveAttachment(ctx context.Context, id uuid.UUID) error {
	_, err := c.client.RemoveAttachment(ctx, &pb.AttachmentReadRequest{Id: id.String()})
	return err
}

func (c *FileClientImpl) VoiceTranscription(ctx context.Context, id uuid.UUID, start bool) (models.VoiceTranscription, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	response, err := c.client.VoiceTranscription(ctx, &pb.VoiceTranscriptionRequest{Id: id.String(), Start: start})
	if err != nil {
		return models.VoiceTranscription{}, err
	}
	return models.VoiceTranscription{State: response.GetState(), Text: response.GetText()}, nil
}
