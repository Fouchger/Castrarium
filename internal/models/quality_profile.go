package models

// QualityProfile is Castrarium's own Radarr-equivalent Quality Profile: a
// name plus a cutoff quality from QualityLadder. A movie whose file quality
// ranks below its profile's cutoff shows up under Wanted > Cutoff Unmet.
type QualityProfile struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Cutoff    string `json:"cutoff"`
	IsDefault bool   `json:"isDefault"`
}
