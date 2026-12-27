package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type googleUser struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Picture       string `json:"picture"`
}

const googleUserInfoURL = "https://www.googleapis.com/oauth2/v2/userinfo"

// googleOAuthScopes are the scopes the Android app asks for. Login only signs
// in on either client: mailboxes connect through mail_connections.
var googleOAuthScopes = []string{"https://mail.google.com/", "https://www.googleapis.com/auth/userinfo.email"}

var googleWebLoginScopes = []string{"openid", "profile", "email"}

// googleOAuth trades a Google sign-in code for the person's profile.
type googleOAuth struct {
	clientID        string
	clientSecret    string
	androidClientID string
}

func (g googleOAuth) webConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     g.clientID,
		ClientSecret: g.clientSecret,
		RedirectURL:  "postmessage",
		Endpoint:     google.Endpoint,
		Scopes:       googleWebLoginScopes,
	}
}

func (g googleOAuth) androidConfig(req model.GoogleLoginRequest) (*oauth2.Config, []oauth2.AuthCodeOption, error) {
	if req.RedirectURI == "" || req.CodeVerifier == "" {
		return nil, nil, errs.New(
			errs.CodeInvalidArgument,
			"redirectUri and codeVerifier are required for mobile Google login",
		)
	}
	if g.androidClientID == "" {
		return nil, nil, errs.New(
			errs.CodeInvalidArgument,
			"GOOGLE_ANDROID_CLIENT_ID is required for mobile Google login",
		)
	}
	return &oauth2.Config{
		ClientID:    g.androidClientID,
		RedirectURL: req.RedirectURI,
		Endpoint:    google.Endpoint,
		Scopes:      googleOAuthScopes,
	}, []oauth2.AuthCodeOption{oauth2.SetAuthURLParam("code_verifier", req.CodeVerifier)}, nil
}

func clientType(req model.GoogleLoginRequest) model.GoogleOAuthClientType {
	if req.RedirectURI != "" || req.CodeVerifier != "" {
		return model.GoogleOAuthClientTypeAndroid
	}
	return model.GoogleOAuthClientTypeWeb
}

func (g googleOAuth) loginConfig(req model.GoogleLoginRequest) (*oauth2.Config, []oauth2.AuthCodeOption, error) {
	if clientType(req) == model.GoogleOAuthClientTypeAndroid {
		return g.androidConfig(req)
	}
	return g.webConfig(), nil, nil
}

func (g googleOAuth) fetchUser(
	ctx context.Context,
	oauthConfig *oauth2.Config,
	token *oauth2.Token,
) (*googleUser, error) {
	oauthClient := oauthConfig.Client(ctx, token)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserInfoURL, nil)
	if err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to create user info request", err)
	}

	resp, err := oauthClient.Do(request)
	if err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to get user info", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to read google user info error response", readErr)
		}

		return nil, errs.New(
			errs.CodeAuthLookupFailed,
			"google user info request failed with status %s: %s",
			resp.Status,
			string(body),
		)
	}

	var profile googleUser
	if err := json.NewDecoder(resp.Body).Decode(&profile); err != nil {
		return nil, errs.Wrap(errs.CodeAuthLookupFailed, "failed to decode user info", err)
	}

	if profile.ID == "" {
		return nil, errs.New(errs.CodeAuthLookupFailed, "google user info missing id")
	}
	// Invites match on this email, so keep it only when Google vouches for
	// it: an unverified address could claim someone else's inviteg.
	if !profile.VerifiedEmail {
		profile.Email = ""
	}

	return &profile, nil
}
