package model

// HeroItem represents a featured item in the homepage hero spotlight slider.
type HeroItem struct {
	Title     string
	URL       string
	BannerURL string
	Year      string
	Rating    string
}

// MediaCard represents a movie or series card in homepage sections or grids.
type MediaCard struct {
	Title     string
	Subtitle  string
	URL       string
	PosterURL string
	Rating    string
	Year      string
	Type      string // "movie" or "series"
	IsDubbed  bool
	IsHardsub bool
	Genres    []string
}

// Section represents a horizontal showcase row on the homepage.
type Section struct {
	ID      string
	Title   string
	MoreURL string
	Items   []MediaCard
}

// HomePage holds the parsed homepage spotlight and media sections.
type HomePage struct {
	Hero     []HeroItem
	Sections []Section
}

// SearchItem represents a single result returned by /quick-search.
type SearchItem struct {
	ID        string
	Title     string
	TitleFA   string
	URL       string
	PosterURL string
	Rating    string
	Year      string
	Type      string // "movie" or "series"
	MetaData  string
	IsDubbed  bool
	IsHardsub bool
}

// DownloadItem represents a playable media file or an expandable directory link.
type DownloadItem struct {
	Label     string
	Quality   string
	Encoder   string
	Size      string
	URL       string
	IsFolder  bool
	AudioKind string
}

// QualityTier represents one selectable quality/codec/encoder variant containing
// at most one ordered item per episode.
type QualityTier struct {
	Key        string
	Label      string
	ShortLabel string
	Quality    string
	Encoder    string
	AudioKind  string
	Resolution int
	Items      []DownloadItem
}

// DownloadGroup represents a quality/audio group inside #downloads.
type DownloadGroup struct {
	Title string
	Kind  string // "dubbed", "hardsub", "original", "other"
	Items []DownloadItem
}

// SeasonBlock represents a series season section inside #downloads.
type SeasonBlock struct {
	Title       string
	Badge       string
	Groups      []DownloadGroup
	FolderLinks []DownloadItem
	Expanded    bool
}

// Person represents an actor or director extracted from the detail page.
type Person struct {
	Name     string
	Role     string
	PhotoURL string
	URL      string
}

// MediaDetail holds the extracted banner, plot, cast, metadata, #downloads, and suggested items.
type MediaDetail struct {
	URL          string
	Title        string
	BannerURL    string
	PosterURL    string
	Rating       string
	IMDbID       string
	Satisfaction string
	Year         string
	Runtime      string
	AgeRating    string
	Country      string
	Genres       []string
	Plot         string
	Cast         []Person
	Directors    []Person
	IsSeries     bool
	IsDubbed     bool
	IsHardsub    bool
	MovieGroups  []DownloadGroup
	Seasons      []SeasonBlock
	RelatedTitle string
	Related      []MediaCard
}
