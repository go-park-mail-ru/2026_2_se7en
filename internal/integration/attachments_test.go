package integration_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os/exec"
	"testing"

	filegrpc "github.com/go-park-mail-ru/2026_2_se7en/internal/media/delivery/grpc/file"
	messengerfile "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/client/file"
	mediav1 "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestAttachmentRPCStreamsOriginalRangeAndPreview(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is required for preview generation", tool)
		}
	}
	log := slog.Default()
	store := filegrpc.NewFileDeliveryGrpcImpl(nil, nil, log)
	store.SetAttachmentStorage(t.TempDir(), nil)
	conn := grpcConnection(t, func(server *grpc.Server) { mediav1.RegisterFileServiceServer(server, store) })
	client := messengerfile.NewFileClient(conn, log)
	var original bytes.Buffer
	imageData := image.NewRGBA(image.Rect(0, 0, 20, 20))
	imageData.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&original, imageData); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	item, err := client.UploadAttachment(t.Context(), id, "Фото.png", bytes.NewReader(original.Bytes()))
	if err != nil || item.Kind != "image" || item.PreviewSize <= 0 || item.Width != 20 {
		t.Fatalf("upload: %+v %v", item, err)
	}
	var selected bytes.Buffer
	if err := client.ReadAttachment(t.Context(), id, false, 3, 12, &selected); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(selected.Bytes(), original.Bytes()[3:15]) {
		t.Fatal("range bytes differ")
	}
	var preview bytes.Buffer
	if err := client.ReadAttachment(t.Context(), id, true, 0, item.PreviewSize, &preview); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(preview.Bytes(), []byte{0xff, 0xd8}) {
		t.Fatal("preview is not a JPEG")
	}
	if err := client.RemoveAttachment(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := client.ReadAttachment(t.Context(), id, false, 0, 1, &selected); status.Code(err) != codes.NotFound {
		t.Fatalf("read removed file: %v", err)
	}
}
