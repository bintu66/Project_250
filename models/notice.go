package models

// Notice is an announcement, optionally for one class only.
type Notice struct {
	ID         int
	Title      string
	Content    string
	Class      string // "All" or a class name
	ShareToken string
	CreatedAt  string
}
