package postgres

// UserRepository is the PostgreSQL port.UserRepository.
type UserRepository struct{ db querier }

// NewUserRepository creates the repository.
func NewUserRepository(db querier) *UserRepository { return &UserRepository{db: db} }
