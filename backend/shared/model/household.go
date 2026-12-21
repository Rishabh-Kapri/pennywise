package model

import "github.com/google/uuid"

type Person struct {
	UserID    *uuid.UUID `json:"userId,omitempty"`
	Automatic bool       `json:"automatic,omitempty"`
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Owner     bool       `json:"owner"`
}

type Ownership struct {
	AccountID uuid.UUID   `json:"accountId"`
	Version   int64       `json:"version"`
	Owners    []uuid.UUID `json:"owners"`
}

type HouseholdAccount struct {
	Ownership
	Name     string `json:"name"`
	Eligible int    `json:"eligible"`
}

type Attribution struct {
	Version  int64      `json:"version"`
	Type     string     `json:"type"`
	PersonID *uuid.UUID `json:"personId"`
	Source   string     `json:"source"`
	Income   bool       `json:"income"`
}

type Household struct {
	People      []Person           `json:"people"`
	Accounts    []HouseholdAccount `json:"accounts"`
	Attribution *Attribution       `json:"attribution,omitempty"`
	CanManage   bool               `json:"canManage"`
	CanEdit     bool               `json:"canEdit"`
}
