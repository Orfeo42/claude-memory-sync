package dream

func ArchiveCap(entries, percent int) int {
	return max(1, entries*percent/100)
}
