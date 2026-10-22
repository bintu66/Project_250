package models

// Notice represents a campus circular or announcement.
type Notice struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	Class      string `json:"class"` // empty string or "All" for campus-wide
	ShareToken string `json:"share_token"`
	CreatedAt  string `json:"created_at"`
}
