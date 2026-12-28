package service

import (
	"cmp"
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

// Logins signs people in with Google and describes who is signed in.
type Logins struct {
	google    googleOAuth
	users     repository.AuthRepository
	providers repository.GoogleProviderRepository
	sessions  *AuthSessions
	dbTxn     repository.DBTxn
}

func NewLogins(
	config config.Config,
	users repository.AuthRepository,
	providers repository.GoogleProviderRepository,
	sessions *AuthSessions,
	dbTxn repository.DBTxn,
) *Logins {
	return &Logins{
		google: googleOAuth{
			clientID:        config.GoogleClientID,
			clientSecret:    config.GoogleClientSecret,
			androidClientID: config.GoogleAndroidClientID,
		},
		users:     users,
		providers: providers,
		sessions:  sessions,
		dbTxn:     dbTxn,
	}
}

func (s *Logins) LoginWithGoogle(
	ctx context.Context,
	req model.GoogleLoginRequest,
) (*model.AuthUserResponse, string, string, error) {
	logger := logger.Logger(ctx)
	oauthClientType := clientType(req)
	oauthConfig, authCodeOptions, err := s.google.loginConfig(req)
	if err != nil {
		return nil, "", "", err
	}
	oauthToken, err := oauthConfig.Exchange(ctx, req.Code, authCodeOptions...)
	if err != nil {
		return nil, "", "", errs.Wrap(errs.CodeInvalidArgument, "token exchange failed", err)
	}

	googleProfile, err := s.google.fetchUser(ctx, oauthConfig, oauthToken)
	if err != nil {
		return nil, "", "", err
	}

	userWithCreds, err := s.providers.GetUserByGoogleIDAndClientType(ctx, googleProfile.ID, oauthClientType)
	if err != nil {
		if !errors.Is(err, repository.ErrUserNotFound) {
			return nil, "", "", errs.Wrap(errs.CodeAuthLookupFailed, "failed to find user", err)
		}

		existingUser, existingErr := s.providers.GetUserByGoogleID(ctx, googleProfile.ID)
		if existingErr != nil && !errors.Is(existingErr, repository.ErrUserNotFound) {
			return nil, "", "", errs.Wrap(errs.CodeAuthLookupFailed, "failed to find existing google user", existingErr)
		}

		var authUser *model.AuthUser
		if existingUser != nil {
			authUser = existingUser.AuthUser
		}
		userWithCreds, err = s.createGoogleUser(ctx, authUser, googleProfile, oauthClientType)
		if err != nil {
			return nil, "", "", err
		}
	} else {
		data := model.GoogleProviderUser{
			OAuthClientType: oauthClientType,
			Name:            googleProfile.Name,
			Picture:         googleProfile.Picture,
		}
		err = s.providers.UpdateUserByGoogleIDAndClientType(ctx, googleProfile.ID, oauthClientType, &data)
		if err != nil {
			return nil, "", "", err
		}
		if userWithCreds.GoogleProvider != nil {
			userWithCreds.GoogleProvider.OAuthClientType = oauthClientType
			userWithCreds.GoogleProvider.Name = googleProfile.Name
			userWithCreds.GoogleProvider.Picture = googleProfile.Picture
		}
	}
	logger.Info("user found", "authUserId", userWithCreds.AuthUser.ID)

	accessToken, refreshToken, err := s.sessions.IssueTokens(ctx, userWithCreds.AuthUser)
	if err != nil {
		return nil, "", "", err
	}

	resUser := model.AuthUserResponse{
		ID:      userWithCreds.AuthUser.ID,
		Email:   userWithCreds.GoogleProvider.Email,
		Name:    userWithCreds.GoogleProvider.Name,
		Picture: userWithCreds.GoogleProvider.Picture,
	}
	return &resUser, accessToken, refreshToken, nil
}

// createGoogleUser saves a Google login. authUser is the user another client's
// login already made, or nil to create one.
func (s *Logins) createGoogleUser(
	ctx context.Context,
	authUser *model.AuthUser,
	profile *googleUser,
	oauthClientType model.GoogleOAuthClientType,
) (*model.UserWithCredentials, error) {
	log := logger.Logger(ctx)
	oauthClientType = model.NormalizeGoogleOAuthClientType(oauthClientType)
	log.Info("creating google login",
		"googleId", profile.ID, "oauthClientType", oauthClientType, "existingUser", authUser != nil)

	var result *model.UserWithCredentials
	err := s.dbTxn.Do(ctx, func(ctx context.Context) error {
		user := authUser
		if user == nil {
			var err error
			if user, err = s.users.CreateUser(ctx); err != nil {
				return errs.Wrap(errs.CodeAuthCreateFailed, "failed to create auth user", err)
			}
		}
		userWithCreds, err := s.providers.Create(
			ctx, user.ID,
			profile.ID, oauthClientType, profile.Name, profile.Picture, profile.Email,
		)
		if err != nil {
			return errs.Wrap(errs.CodeAuthCreateFailed, "failed to create google provider user", err)
		}
		userWithCreds.AuthUser = user
		result = userWithCreds
		return nil
	})
	if err != nil {
		return nil, err
	}
	log.Info("google login created", "authUserId", result.AuthUser.ID)
	return result, nil
}

func (s *Logins) GetCurrentUser(ctx context.Context, userID uuid.UUID) (*model.CurrentAuthUserResponse, error) {
	user, err := s.users.GetUserWithProviders(ctx, userID)
	if err != nil {
		return nil, err
	}

	for i := range user.Providers {
		provider := &user.Providers[i]
		switch provider.ProviderType {
		case model.GoogleAuthProviderType:
			provider.OAuthClientType = model.NormalizeGoogleOAuthClientType(provider.OAuthClientType)
			googleUser, err := s.providers.GetUserByGoogleIDAndClientType(ctx, provider.ProviderID, provider.OAuthClientType)
			if err != nil {
				return nil, err
			}
			if googleUser.GoogleProvider == nil {
				continue
			}

			googleProvider := googleUser.GoogleProvider
			provider.Name = googleProvider.Name
			provider.Email = googleProvider.Email
			provider.Picture = googleProvider.Picture

			user.Picture = cmp.Or(user.Picture, googleProvider.Picture)
			user.Email = cmp.Or(user.Email, googleProvider.Email)
			user.Name = cmp.Or(user.Name, googleProvider.Name)
		}
	}

	return user, nil
}
