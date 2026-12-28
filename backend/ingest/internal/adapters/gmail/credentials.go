package gmail

import (
	"encoding/json"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

var scopes = []string{"https://mail.google.com/", "https://www.googleapis.com/auth/userinfo.email"}

// Credentials is what Connection.Credentials holds for Gmail, as sealed
// JSON. Google refresh tokens don't change when an access token is
// refreshed, so the adapter never has to write them back.
type Credentials struct {
	RefreshToken    string                      `json:"refreshToken"`
	OAuthClientType model.GoogleOAuthClientType `json:"oauthClientType"`
}

// SealCredentials produces Connection.Credentials for a newly connected
// mailbox.
func SealCredentials(box *utils.SecretBox, c Credentials) ([]byte, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return box.Seal(string(raw))
}

func (a *adapter) openCredentials(conn model.MailConnection) (Credentials, error) {
	raw, err := a.cfg.Box.Open(conn.Credentials)
	if err != nil {
		return Credentials{}, errs.Wrap(errs.CodeMailInvalidConnection, "open credentials", err, connDetails(conn))
	}
	var creds Credentials
	if err := json.Unmarshal([]byte(raw), &creds); err != nil || creds.RefreshToken == "" {
		return Credentials{}, errs.NewWith(errs.CodeMailInvalidConnection,
			"credentials are not gmail credentials", connDetails(conn))
	}
	return creds, nil
}

// oauthConfig is go-gmail's per-client-type OAuth setup. Android tokens were
// issued to a public client, so they refresh without a secret.
func (a *adapter) oauthConfig(clientType model.GoogleOAuthClientType) (*oauth2.Config, error) {
	if model.NormalizeGoogleOAuthClientType(clientType) == model.GoogleOAuthClientTypeAndroid {
		if a.cfg.AndroidClientID == "" {
			return nil, errs.New(errs.CodeMailNotConfigured, "GOOGLE_ANDROID_CLIENT_ID not set")
		}
		return &oauth2.Config{ClientID: a.cfg.AndroidClientID, Endpoint: google.Endpoint, Scopes: scopes}, nil
	}
	if a.cfg.WebClientID == "" || a.cfg.WebClientSecret == "" {
		return nil, errs.New(errs.CodeMailNotConfigured, "GOOGLE_CLIENT_ID / GOOGLE_CLIENT_SECRET not set")
	}
	return &oauth2.Config{
		ClientID:     a.cfg.WebClientID,
		ClientSecret: a.cfg.WebClientSecret,
		Endpoint:     google.Endpoint,
		Scopes:       scopes,
	}, nil
}
