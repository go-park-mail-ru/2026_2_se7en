package avatar

import (
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
)

func TestSaveAndRemoveAvatar(t *testing.T) {
	t.Chdir(t.TempDir())
	repo := NewAvatarRepository(slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, _, err := repo.Save(t.Context(), nil); err == nil {
		t.Fatal("nil upload accepted")
	}
	if _, _, err := repo.Save(t.Context(), &models.FileUpload{Reader: strings.NewReader("x"), Size: 1, ContentType: "text/plain"}); err == nil {
		t.Fatal("invalid content type accepted")
	}
	url, filename, err := repo.Save(t.Context(), &models.FileUpload{Reader: strings.NewReader("png"), Filename: "avatar.png", Size: 3, ContentType: "image/png"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, "/uploads/avatars/") || !strings.HasSuffix(filename, ".png") {
		t.Fatalf("unexpected avatar location: %q %q", url, filename)
	}
	if err := repo.Remove(t.Context(), filename); err != nil {
		t.Fatal(err)
	}
	if err := repo.Remove(t.Context(), "../escape"); err == nil {
		t.Fatal("path traversal accepted")
	}
	if err := repo.Remove(t.Context(), ""); err == nil {
		t.Fatal("empty filename accepted")
	}
}
