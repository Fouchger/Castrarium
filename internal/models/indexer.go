package models

// Indexer protocol values, mirroring Prowlarr's Torrent/Usenet distinction.
const (
	IndexerProtocolTorrent = "torrent"
	IndexerProtocolUsenet  = "usenet"
)

// IndexerImplementationTorznab is the only implementation this first slice
// of the Indexers module supports: a generic Torznab/Newznab-protocol
// client, which covers any indexer (private tracker, Usenet indexer, or an
// upstream Prowlarr/Jackett instance) that speaks that standard API.
const IndexerImplementationTorznab = "torznab"

// IndexerHistoryEvent values, mirroring Prowlarr's History event types this
// module records.
const (
	IndexerHistoryEventTest   = "indexerQuery"
	IndexerHistoryEventSearch = "releaseGrabbed"
)
