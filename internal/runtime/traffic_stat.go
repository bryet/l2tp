package runtime

// TrafficStat is one in-memory counter sample, independent of panel storage.
type TrafficStat struct {
	DateTime  int64
	Resource  string
	Tag       string
	Direction bool
	Traffic   int64
}
