package githook

func (p *strictPass) replaceKeyBlocks(data []byte) []byte {
	var out []byte

	copied, next := 0, 0
	ends := keyEndRegexp.FindAllIndex(data, -1)

	for _, header := range keyBeginRegexp.FindAllIndex(data, -1) {
		if header[0] < copied {
			continue
		}

		for next < len(ends) && ends[next][0] < header[1] {
			next++
		}

		end := header[1]

		if next < len(ends) {
			end = ends[next][1]
		} else if lines := keyLinesRegexp.FindIndex(data[header[1]:]); lines != nil {
			end += lines[1]
		}

		p.keep(data[header[0]:end])
		out = append(append(out, data[copied:header[0]]...), RedactedMarker...)
		copied = end
	}

	return append(out, data[copied:]...)
}
