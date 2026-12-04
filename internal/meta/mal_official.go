package meta

// MALInfo is what rating enrichment takes from MyAnimeList.
type MALInfo struct {
	Score           float64
	Count           int
	Age, Page       string
	Opening, Ending string
}
