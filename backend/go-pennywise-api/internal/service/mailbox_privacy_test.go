package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestEditorMailboxPrivacy(t *testing.T) {
	owner, editor := uuid.New(), uuid.New()
	const mailbox = "editor@example.com"
	a := documentAccess{user: owner, owner: owner, mailOwners: map[string]uuid.UUID{mailbox: editor}, grants: map[uuid.UUID]map[string]bool{editor: {}}}
	if a.email(mailbox) || a.statement(&editor) {
		t.Fatal("owner could read private originals")
	}
	a.grants[editor][mailbox] = true
	if !a.email(mailbox) || a.statement(&editor) {
		t.Fatal("mailbox sharing must be independent of statement sharing")
	}
	delete(a.grants[editor], mailbox)
	a.user = editor
	if !a.email(mailbox) || !a.statement(&editor) {
		t.Fatal("editor cannot read their own originals")
	}
}
