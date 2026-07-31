package apiModels

// --- Auth ---

type RegisterRequest struct {
	Username string `json:"username" validate:"required,min=3,max=50"`
	Email    string `json:"email"    validate:"required,email"`
	Password string `json:"password" validate:"required,min=8"`
}

type LoginRequest struct {
	Email    string `json:"email"    validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// --- Communities ---

type CreateCommunityRequest struct {
	Name        string `json:"name"        validate:"required,min=2,max=100"`
	Description string `json:"description" validate:"max=1000"`
}

type CreateTagRequest struct {
	Name        string `json:"name"        validate:"required,min=1,max=50"`
	Description string `json:"description" validate:"required,min=5"`
}

// --- Posts ---

type CreatePostRequest struct {
	CommunityID string `json:"community_id" validate:"required,uuid"`
	Title       string `json:"title"        validate:"required,min=5,max=300"`
	Body        string `json:"body"         validate:"required,min=10"`
}

// --- Search ---

type SearchRequest struct {
	Q     string `form:"q"     validate:"required,min=2"`
	Limit int    `form:"limit"`
}
