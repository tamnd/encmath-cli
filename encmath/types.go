package encmath

// Article is an article from the Encyclopedia of Mathematics.
type Article struct {
	Rank    int    `json:"rank"`
	ID      int    `json:"id"`
	Title   string `json:"title"`
	Snippet string `json:"snippet,omitempty"`
	URL     string `json:"url"`
}
