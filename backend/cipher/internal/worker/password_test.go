package worker

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

func TestOpenTypedPassword(t *testing.T) {
	box, err := utils.NewSecretBox("MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=")
	if err != nil {
		t.Fatal(err)
	}
	other, err := utils.NewSecretBox("ZmVkY2JhOTg3NjU0MzIxMGZlZGNiYTk4NzY1NDMyMTA=")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := box.Seal("hunter2")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	tests := []struct {
		name      string
		passwords StatementPasswords
		in        model.StatementInput
		want      string
	}{
		{"sealed", StatementPasswords{Box: box}, model.StatementInput{SealedPassword: sealed}, "hunter2"},
		{"plain, from an older job", StatementPasswords{Box: box}, model.StatementInput{Password: "old"}, "old"},
		{"none", StatementPasswords{Box: box}, model.StatementInput{}, ""},
		{"no key on cipher", StatementPasswords{}, model.StatementInput{SealedPassword: sealed}, ""},
		{"different key", StatementPasswords{Box: other}, model.StatementInput{SealedPassword: sealed}, ""},
	}
	for _, tt := range tests {
		if got := tt.passwords.typed(ctx, tt.in); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
