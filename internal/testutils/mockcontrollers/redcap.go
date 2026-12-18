package mockcontrollers

import (
	"context"

	"github.com/stretchr/testify/mock"
	"github.com/ucl-arc-tre/portal/internal/controller/redcap"
)

type MockRedcap struct {
	mock.Mock
}

func (m *MockRedcap) CreateProject(ctx context.Context, spec redcap.ProjectSpec) (int, error) {
	args := m.Called(ctx, spec)
	return args.Int(0), args.Error(1)
}
