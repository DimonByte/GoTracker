package igdb

import (
	"context"
	"fmt"
	"strings"

	"gotracker/internal/core"
)

// CompanyLogo looks up a game company's logo by its exact name ("" when IGDB
// has no such company, or no logo for it).
func CompanyLogo(ctx context.Context, name string) (string, error) {
	var out []struct {
		Name string `json:"name"`
		Logo *struct {
			ImageID string `json:"image_id"`
		} `json:"logo"`
	}
	q := strings.NewReplacer(`\`, "", `"`, "", "*", "", ";", "").Replace(name)
	if err := igdbQuery(ctx, "companies", fmt.Sprintf(`fields name,logo.image_id; where name ~ "%s"; limit 10;`, q), &out); err != nil {
		return "", err
	}
	want := core.NormTitle(name)
	for _, c := range out {
		if c.Logo != nil && c.Logo.ImageID != "" && core.NormTitle(c.Name) == want {
			return "https://images.igdb.com/igdb/image/upload/t_logo_med/" + c.Logo.ImageID + ".png", nil
		}
	}
	return "", nil
}
