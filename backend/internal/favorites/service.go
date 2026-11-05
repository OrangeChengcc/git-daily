package favorites

import "context"

type Service struct {
	store Store
	sync  *SyncService
}

func NewService(store Store, sync *SyncService) *Service { return &Service{store: store, sync: sync} }
func (s *Service) List(ctx context.Context, userID string) (ListResponse, error) {
	ids, err := s.store.List(ctx, userID)
	return ListResponse{ProjectIDs: ids}, err
}

func (s *Service) Add(ctx context.Context, userID, projectID string) error {
	if s.sync != nil {
		return s.sync.Add(ctx, userID, projectID)
	}
	return s.store.Add(ctx, userID, projectID)
}

func (s *Service) Remove(ctx context.Context, userID, projectID string) error {
	if s.sync != nil {
		return s.sync.Remove(ctx, userID, projectID)
	}
	return s.store.Remove(ctx, userID, projectID)
}

func (s *Service) Sync(ctx context.Context, userID string) error {
	if s.sync == nil {
		return ErrSyncNotConfigured
	}
	return s.sync.SyncUser(ctx, userID)
}
