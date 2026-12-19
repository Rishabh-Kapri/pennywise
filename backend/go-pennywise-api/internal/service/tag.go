package service

import (
	"context"
	"errors"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

type TagService interface {
	GetAll(ctx context.Context) ([]model.Tag, error)
	Search(ctx context.Context, query string) ([]model.Tag, error)
	GetById(ctx context.Context, id uuid.UUID) (*model.Tag, error)
	Create(ctx context.Context, tag model.Tag) (*model.Tag, error)
	Update(ctx context.Context, id uuid.UUID, tag model.Tag) error
	DeleteById(ctx context.Context, id uuid.UUID) error
}

type tagService struct {
	repo repository.TagRepository
}

func NewTagService(repo repository.TagRepository) TagService {
	return &tagService{repo}
}

func (s *tagService) GetAll(ctx context.Context) ([]model.Tag, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetAll(ctx, budgetId)
}

func (s *tagService) Search(ctx context.Context, query string) ([]model.Tag, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.Search(ctx, budgetId, query)
}

func (s *tagService) GetById(ctx context.Context, id uuid.UUID) (*model.Tag, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetById(ctx, budgetId, id)
}

var (
	// ErrTagNameRequired: a tag needs a name.
	ErrTagNameRequired = errors.New("tag name is required")
	// ErrTagNameTaken: another live tag already has this name, ignoring case.
	ErrTagNameTaken = errors.New("a tag with this name already exists")
)

// Tag names are trimmed; the database keeps them unique ignoring case.
func (s *tagService) Create(ctx context.Context, tag model.Tag) (*model.Tag, error) {
	budgetId := utils.MustBudgetID(ctx)
	tag.BudgetID = budgetId
	tag.Name = strings.TrimSpace(tag.Name)
	if tag.Name == "" {
		return nil, ErrTagNameRequired
	}
	created, err := s.repo.Create(ctx, tag)
	if isUniqueViolation(err) {
		return nil, ErrTagNameTaken
	}
	return created, err
}

func (s *tagService) DeleteById(ctx context.Context, id uuid.UUID) error {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.DeleteById(ctx, budgetId, id)
}

func (s *tagService) Update(ctx context.Context, id uuid.UUID, tag model.Tag) error {
	budgetId := utils.MustBudgetID(ctx)
	tag.Name = strings.TrimSpace(tag.Name)
	if tag.Name == "" {
		return ErrTagNameRequired
	}
	err := s.repo.Update(ctx, budgetId, id, tag)
	if isUniqueViolation(err) {
		return ErrTagNameTaken
	}
	return err
}
