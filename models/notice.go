package models

// Notice for everyone or one class
type Notice struct {
	ID         int
	Title      string
	Content    string
	Class      string // "All" or a class name
	ShareToken string
	CreatedAt  string
}
