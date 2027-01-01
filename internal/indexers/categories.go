package indexers

import (
	"strconv"
	"strings"
)

// StandardCategory is one entry of the Newznab/Torznab standard category list, a public list that every Newznab and
// Torznab indexer uses. A sub-category has its parent's id in Parent, and a name like "Movies/HD".
type StandardCategory struct {
	ID     int
	Name   string
	Parent int
}

// standardList is the list as published in the Newznab documentation: top-level ids end in 000.
const standardList = `
1000 Console; 1010 NDS; 1020 PSP; 1030 Wii; 1040 Xbox; 1050 Xbox 360; 1060 Wiiware; 1070 Xbox 360 DLC; 1080 PS3; 1090 Other; 1110 3DS; 1120 PS Vita; 1130 WiiU; 1140 Xbox One; 1180 PS4;
2000 Movies; 2010 Foreign; 2020 Other; 2030 SD; 2040 HD; 2045 UHD; 2050 BluRay; 2060 3D; 2070 DVD; 2080 WEB-DL;
3000 Audio; 3010 MP3; 3020 Video; 3030 Audiobook; 3040 Lossless; 3050 Other; 3060 Foreign;
4000 PC; 4010 0day; 4020 ISO; 4030 Mac; 4040 Mobile-Other; 4050 Games; 4060 Mobile-iOS; 4070 Mobile-Android;
5000 TV; 5010 WEB-DL; 5020 Foreign; 5030 SD; 5040 HD; 5045 UHD; 5050 Other; 5060 Sport; 5070 Anime; 5080 Documentary;
6000 XXX; 6010 DVD; 6020 WMV; 6030 XviD; 6040 x264; 6045 UHD; 6050 Pack; 6060 ImageSet; 6070 Packs; 6080 SD; 6090 WEB-DL; 6099 Other;
7000 Books; 7010 Mags; 7020 EBook; 7030 Comics; 7040 Technical; 7050 Other; 7060 Foreign;
8000 Other; 8010 Misc; 8020 Hashed`

// StandardCategories lists every standard category, each top-level one followed by its sub-categories.
var StandardCategories = func() []StandardCategory {
	var out []StandardCategory
	top := StandardCategory{}
	for _, item := range strings.Split(standardList, ";") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		id, name, _ := strings.Cut(item, " ")
		n, _ := strconv.Atoi(id)
		if n%1000 == 0 {
			top = StandardCategory{ID: n, Name: name}
			out = append(out, top)
			continue
		}
		out = append(out, StandardCategory{ID: n, Name: top.Name + "/" + name, Parent: top.ID})
	}
	return out
}()

// StandardByName finds a category by its name, ignoring case and spaces around the slash ("Movies/HD").
func StandardByName(name string) (StandardCategory, bool) {
	want := normName(name)
	for _, c := range StandardCategories {
		if normName(c.Name) == want {
			return c, true
		}
	}
	return StandardCategory{}, false
}

// StandardByID finds a category by its id.
func StandardByID(id int) (StandardCategory, bool) {
	for _, c := range StandardCategories {
		if c.ID == id {
			return c, true
		}
	}
	return StandardCategory{}, false
}

func normName(s string) string {
	parts := strings.Split(s, "/")
	for i, p := range parts {
		parts[i] = strings.ToLower(strings.TrimSpace(p))
	}
	return strings.Join(parts, "/")
}
